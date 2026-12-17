// Package snapshot is the state model of a project (SPEC §10): it loads a
// project's language files and their snapshot files, classifies every
// token as unchanged, added, changed, deleted or missing, and carries out
// the operations that change them on disk (approve, revert, edit, the
// baseline, adding and removing languages).
//
// Everything is written to disk at once (SPEC §10.3): a Model is a cache of
// what the files say, never the only copy of anything.
package snapshot

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Mark7888/open-app-localizer/internal/fsx"
	"github.com/Mark7888/open-app-localizer/internal/i18n"
	"github.com/Mark7888/open-app-localizer/internal/project"
)

// Errors of the operations.
var (
	// ErrReadOnly is a write to a file that is not valid JSON: it stays
	// read-only until fixed (SPEC §10.7).
	ErrReadOnly = errors.New("the file is not valid JSON; fix it in an editor first")
	// ErrNoLanguage is a language the project does not have.
	ErrNoLanguage = errors.New("no such language in the project")
	// ErrLanguageExists is adding a language the project has.
	ErrLanguageExists = errors.New("the project already has this language")
	// ErrPrimary is removing the primary language.
	ErrPrimary = errors.New("the primary language cannot be removed")
	// ErrInvalidValue is approving a number or boolean.
	ErrInvalidValue = errors.New("numbers and booleans are not translations; change the value to a string first")
)

// Project is what the model needs to know about a project (SPEC §8.2).
type Project struct {
	// Dir is the project folder on disk.
	Dir         string
	Layout      project.Layout
	Primary     string
	LiteralDots bool
}

// Writer writes and deletes the files of a project. The app's writer
// also tells the file watcher to ignore OAL's own writes (SPEC §10.7).
type Writer interface {
	WriteFile(path string, data []byte) error
	Remove(path string) error
}

// DiskWriter writes straight to disk, atomically.
type DiskWriter struct{}

// WriteFile writes data to path atomically.
func (DiskWriter) WriteFile(path string, data []byte) error {
	return fsx.WriteFileAtomic(path, data, 0o644) //nolint:wrapcheck // fsx names the path.
}

// Remove deletes path; a missing file is not an error.
func (DiskWriter) Remove(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("delete %s: %w", path, err)
	}
	return nil
}

// File is one language file and its snapshot.
type File struct {
	Lang string
	// NS is the namespace; "" in a flat project.
	NS string
	// Rel is the file's path inside the project folder, '/'-separated
	// ("de.json", "de/common.json").
	Rel string
	// Exists is false for a namespace the primary has and this language
	// lacks.
	Exists bool
	// Tree is the file's content; nil when the file is missing or invalid.
	Tree *i18n.Node
	// Err is why the file could not be read (a *i18n.SyntaxError for
	// invalid JSON).
	Err error
	// Snap is the snapshot; nil when there is none.
	Snap *i18n.Node
	// SnapErr is why the snapshot could not be read.
	SnapErr error
}

// Language is one language of the project and its files, one per
// namespace (one with NS "" in a flat project).
type Language struct {
	Code  string
	Files []*File
}

// File returns the language's file for ns, or nil.
func (l *Language) File(ns string) *File {
	for _, f := range l.Files {
		if f.NS == ns {
			return f
		}
	}
	return nil
}

// HasSnapshot reports whether any of the language's files has a snapshot
// file (an empty one counts).
func (l *Language) HasSnapshot() bool {
	return slices.ContainsFunc(l.Files, func(f *File) bool { return f.Snap != nil || f.SnapErr != nil })
}

// Stray is a file or folder in the project folder that is not part of the
// layout (SPEC §9.1, §9.2). It is listed and ignored.
type Stray struct {
	// Rel is the path inside the project folder; folders end in "/".
	Rel string
	// UnknownLanguage is a name that looks like a language file or folder
	// but is not a valid code (pt_BR.json); otherwise the entry does not
	// match the layout at all.
	UnknownLanguage bool
}

// Model is a project as it is on disk.
type Model struct {
	Project Project
	// Format is the primary file's formatting, used for every write.
	Format i18n.Format
	// Namespaces are the primary's namespaces, sorted; [""] in a flat
	// project.
	Namespaces []string
	// Languages has the primary first, then the others by code.
	Languages []*Language
	Strays    []Stray

	expected map[string]*i18n.Node
}

// Language returns the language with code, or nil.
func (m *Model) Language(code string) *Language {
	for _, l := range m.Languages {
		if l.Code == code {
			return l
		}
	}
	return nil
}

// Primary is the primary language.
func (m *Model) Primary() *Language { return m.Language(m.Project.Primary) }

// File returns the file of lang and ns, or nil.
func (m *Model) File(lang, ns string) *File {
	if l := m.Language(lang); l != nil {
		return l.File(ns)
	}
	return nil
}

// PrimaryTree is the primary file of ns, or an empty object when it is
// missing or invalid.
func (m *Model) PrimaryTree(ns string) *i18n.Node {
	if f := m.File(m.Project.Primary, ns); f != nil && f.Tree != nil {
		return f.Tree
	}
	return i18n.NewObject()
}

// Expected is the tree lang's file for ns should have: the primary's, with
// lang's plural forms (SPEC §9.6). For the primary it is the primary file.
// Nil for a namespace the primary does not have.
func (m *Model) Expected(lang, ns string) *i18n.Node {
	if !slices.Contains(m.Namespaces, ns) {
		return nil
	}
	if lang == m.Project.Primary {
		return m.PrimaryTree(ns)
	}
	k := lang + "\x00" + ns
	if e, ok := m.expected[k]; ok {
		return e
	}
	e := i18n.Expected(m.PrimaryTree(ns), lang)
	m.expected[k] = e
	return e
}

// FilePath is a language file on disk.
func (m *Model) FilePath(lang, ns string) string {
	return filepath.Join(m.Project.Dir, filepath.FromSlash(relPath(m.Project.Layout, lang, ns)))
}

// SnapshotPath is a language file's snapshot on disk (SPEC §10.1).
func (m *Model) SnapshotPath(lang, ns string) string {
	return filepath.Join(m.Project.Dir, project.SnapshotDir, filepath.FromSlash(relPath(m.Project.Layout, lang, ns)))
}

func relPath(layout project.Layout, lang, ns string) string {
	if layout == project.LayoutNamespaced {
		return path.Join(lang, ns+".json")
	}
	return lang + ".json"
}

// Load reads a project folder: every language file of the layout, its
// snapshot, and the entries that do not fit the layout. A file that
// cannot be parsed is loaded with its error, not returned as one; errors
// are for folders that cannot be read.
func Load(p Project) (*Model, error) {
	m := &Model{Project: p, Format: i18n.DefaultFormat, expected: map[string]*i18n.Node{}}
	entries, err := os.ReadDir(p.Dir)
	if err != nil {
		return nil, fmt.Errorf("read the project folder: %w", err)
	}
	files := map[string][]string{} // language → namespaces present
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		if p.Layout == project.LayoutNamespaced {
			m.scanNamespaced(e, files)
		} else {
			m.scanFlat(e, files)
		}
	}
	if _, ok := files[p.Primary]; !ok {
		files[p.Primary] = nil
	}
	if p.Layout == project.LayoutNamespaced {
		m.Namespaces = slices.Clone(files[p.Primary])
		slices.Sort(m.Namespaces)
	} else {
		m.Namespaces = []string{""}
	}

	codes := make([]string, 0, len(files))
	for c := range files {
		if c != p.Primary {
			codes = append(codes, c)
		}
	}
	slices.Sort(codes)
	codes = append([]string{p.Primary}, codes...)
	for _, c := range codes {
		l := &Language{Code: c}
		nss := slices.Clone(m.Namespaces)
		extra := slices.DeleteFunc(slices.Clone(files[c]), func(ns string) bool { return slices.Contains(m.Namespaces, ns) })
		slices.Sort(extra)
		for _, ns := range append(nss, extra...) {
			l.Files = append(l.Files, m.loadFile(c, ns))
		}
		m.Languages = append(m.Languages, l)
	}
	for _, ns := range m.Namespaces {
		if pf := m.Primary().File(ns); pf != nil && pf.Exists {
			if b, err := os.ReadFile(m.FilePath(pf.Lang, pf.NS)); err == nil {
				m.Format = i18n.DetectFormat(b)
			}
			break
		}
	}
	return m, nil
}

func (m *Model) scanFlat(e os.DirEntry, files map[string][]string) {
	name := e.Name()
	switch {
	case e.IsDir():
		m.Strays = append(m.Strays, Stray{Rel: name + "/"})
	case filepath.Ext(name) == ".json":
		code := strings.TrimSuffix(name, ".json")
		if i18n.ValidCode(code) {
			files[code] = []string{""}
		} else {
			m.Strays = append(m.Strays, Stray{Rel: name, UnknownLanguage: true})
		}
	default:
		m.Strays = append(m.Strays, Stray{Rel: name})
	}
}

func (m *Model) scanNamespaced(e os.DirEntry, files map[string][]string) {
	name := e.Name()
	if !e.IsDir() {
		m.Strays = append(m.Strays, Stray{Rel: name})
		return
	}
	if !i18n.ValidCode(name) {
		m.Strays = append(m.Strays, Stray{Rel: name + "/", UnknownLanguage: true})
		return
	}
	inner, err := os.ReadDir(filepath.Join(m.Project.Dir, name))
	if err != nil {
		m.Strays = append(m.Strays, Stray{Rel: name + "/"})
		return
	}
	nss := []string{}
	for _, f := range inner {
		fn := f.Name()
		switch {
		case strings.HasPrefix(fn, "."):
		case !f.IsDir() && filepath.Ext(fn) == ".json":
			nss = append(nss, strings.TrimSuffix(fn, ".json"))
		case f.IsDir():
			m.Strays = append(m.Strays, Stray{Rel: name + "/" + fn + "/"})
		default:
			m.Strays = append(m.Strays, Stray{Rel: name + "/" + fn})
		}
	}
	files[name] = nss
}

func (m *Model) loadFile(lang, ns string) *File {
	f := &File{Lang: lang, NS: ns, Rel: relPath(m.Project.Layout, lang, ns)}
	b, err := os.ReadFile(m.FilePath(lang, ns))
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		f.Exists, f.Err = true, err
	default:
		f.Exists = true
		f.Tree, f.Err = i18n.Parse(b)
	}
	b, err = os.ReadFile(m.SnapshotPath(lang, ns))
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		f.SnapErr = err
	default:
		f.Snap, f.SnapErr = i18n.Parse(b)
	}
	return f
}
