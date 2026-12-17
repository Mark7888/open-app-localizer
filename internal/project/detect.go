package project

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Mark7888/open-app-localizer/internal/i18n"
)

// ErrMixedLayout is a folder holding both <code>.json files and <code>/
// folders (SPEC §8.3).
var ErrMixedLayout = errors.New("the folder mixes both layouts: it has language files and language folders")

// ErrNoLanguages is a folder with no language files or folders in it.
var ErrNoLanguages = errors.New("the folder has no language files (like en.json) or language folders (like en/)")

// Language is a language found in a project folder.
type Language struct {
	Code string `json:"code"`
	// Name is the English name (SPEC §9.2).
	Name string `json:"name"`
}

// Folder is what a folder holds, as project setup shows it (SPEC §8.3).
type Folder struct {
	// Path is relative to the repository root, '/'-separated.
	Path string `json:"path"`
	// Layout is the detected layout, or "" when Problem is set.
	Layout    Layout     `json:"layout"`
	Languages []Language `json:"languages"`
	// Unknown are JSON files (flat) or folders (namespaced) whose names
	// are not language codes; they would be ignored (SPEC §9.2).
	Unknown []string `json:"unknown"`
	// Problem says why the folder cannot be a project as it is.
	Problem string `json:"problem,omitempty"`
	// SuggestedName is DeriveName of the path.
	SuggestedName string `json:"suggestedName"`
	// SuggestedPrimary is "en" when present, else the first language.
	SuggestedPrimary string `json:"suggestedPrimary"`
}

// Inspect reads the folder rel of the clone at repoDir and detects its
// layout and languages. A folder that cannot be a project is returned with
// Problem set, not as an error; errors are for folders that cannot be read.
func Inspect(repoDir, rel string) (Folder, error) {
	rel, err := CleanPath(rel)
	if err != nil {
		return Folder{}, err
	}
	dir := filepath.Join(repoDir, filepath.FromSlash(rel))
	f, err := inspectDir(dir)
	if err != nil {
		return Folder{}, fmt.Errorf("read %s: %w", rel, err)
	}
	f.Path = rel
	f.SuggestedName = DeriveName(rel)
	return f, nil
}

func inspectDir(dir string) (Folder, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return Folder{}, err //nolint:wrapcheck // Wrapped by the caller.
	}
	f := Folder{Languages: []Language{}, Unknown: []string{}}
	var flat, namespaced []string
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		switch {
		case e.IsDir() && i18n.ValidCode(name):
			if hasJSON(filepath.Join(dir, name)) {
				namespaced = append(namespaced, name)
			}
		case e.IsDir():
			// Other folders are not part of either layout.
		case strings.EqualFold(filepath.Ext(name), ".json"):
			code := strings.TrimSuffix(name, filepath.Ext(name))
			if i18n.ValidCode(code) && filepath.Ext(name) == ".json" {
				flat = append(flat, code)
			} else {
				f.Unknown = append(f.Unknown, name)
			}
		}
	}
	var codes []string
	switch {
	case len(flat) > 0 && len(namespaced) > 0:
		f.Problem = ErrMixedLayout.Error()
		return f, nil
	case len(flat) > 0:
		f.Layout, codes = LayoutFlat, flat
	case len(namespaced) > 0:
		f.Layout, codes = LayoutNamespaced, namespaced
		// In a namespaced folder, stray JSON files at the top are not
		// namespaces; folders that are not codes are listed instead.
		f.Unknown = f.Unknown[:0]
		for _, e := range entries {
			if e.IsDir() && !strings.HasPrefix(e.Name(), ".") && !i18n.ValidCode(e.Name()) {
				f.Unknown = append(f.Unknown, e.Name()+"/")
			}
		}
	default:
		f.Problem = ErrNoLanguages.Error()
		return f, nil
	}
	slices.Sort(codes)
	for _, c := range codes {
		f.Languages = append(f.Languages, Language{Code: c, Name: i18n.EnglishName(c)})
	}
	f.SuggestedPrimary = codes[0]
	if slices.Contains(codes, "en") {
		f.SuggestedPrimary = "en"
	}
	return f, nil
}

func hasJSON(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	return slices.ContainsFunc(entries, func(e os.DirEntry) bool {
		return !e.IsDir() && filepath.Ext(e.Name()) == ".json"
	})
}

// LanguageCodes lists the languages in a project folder with the given
// layout, as the primary-language picker shows them. It is empty when the
// folder is missing or does not match the layout.
func LanguageCodes(repoDir string, p Project) []Language {
	f, err := inspectDir(filepath.Join(repoDir, filepath.FromSlash(p.Path)))
	if err != nil || f.Layout != p.Layout {
		return []Language{}
	}
	return f.Languages
}

// Dir is one folder in the setup wizard's folder tree.
type Dir struct {
	Name string `json:"name"`
	// Path is relative to the repository root, '/'-separated.
	Path        string `json:"path"`
	HasChildren bool   `json:"hasChildren"`
	// Suggested marks a folder that looks like an i18n folder.
	Suggested bool `json:"suggested"`
}

// skipInTree are folders never shown or searched: git's own folder,
// snapshot folders, and dependency folders that can hold thousands of
// folders of other people's translations.
func skipInTree(name string) bool {
	switch name {
	case ".git", SnapshotDir, "node_modules", "bower_components", "vendor", "Pods":
		return true
	}
	return false
}

// ListDirs returns the folders directly inside rel ("" for the root) of the
// clone at repoDir, sorted by name, for the setup wizard's folder tree
// (SPEC §8.3). The tree is read one level at a time so a large repository
// does not have to be walked to show it.
func ListDirs(repoDir, rel string) ([]Dir, error) {
	dir := repoDir
	if rel != "" {
		clean, err := CleanPath(rel)
		if err != nil {
			return nil, err
		}
		rel = clean
		dir = filepath.Join(repoDir, filepath.FromSlash(rel))
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("list the folders in %q: %w", rel, err)
	}
	out := []Dir{}
	for _, e := range entries {
		if !e.IsDir() || skipInTree(e.Name()) {
			continue
		}
		p := path.Join(rel, e.Name())
		full := filepath.Join(dir, e.Name())
		f, ferr := inspectDir(full)
		out = append(out, Dir{
			Name:        e.Name(),
			Path:        p,
			HasChildren: hasSubdirs(full),
			Suggested:   ferr == nil && f.Problem == "",
		})
	}
	slices.SortFunc(out, func(a, b Dir) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out, nil
}

func hasSubdirs(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	return slices.ContainsFunc(entries, func(e os.DirEntry) bool { return e.IsDir() && !skipInTree(e.Name()) })
}

// Limits on the search for suggestions, so a huge repository cannot stall
// project setup.
const (
	maxSuggestDepth = 8
	maxSuggestDirs  = 20000
)

// skipInSearch are folders the suggestion search does not enter: build
// output and tool folders on top of skipInTree.
func skipInSearch(name string) bool {
	if skipInTree(name) || strings.HasPrefix(name, ".") {
		return true
	}
	switch name {
	case "dist", "build", "out", "target", "coverage", "DerivedData":
		return true
	}
	return false
}

// Suggest searches the clone at repoDir for folders that look like i18n
// folders (SPEC §8.3): folders with language-code JSON files or
// language-code subfolders holding JSON files. Folders already used by a
// project in exclude, or inside one, are left out. Sorted by path.
func Suggest(repoDir string, exclude []string) ([]Folder, error) {
	out := []Folder{}
	seen := 0
	err := filepath.WalkDir(repoDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == repoDir {
				return err
			}
			return fs.SkipDir
		}
		if !d.IsDir() || p == repoDir {
			return nil
		}
		if skipInSearch(d.Name()) {
			return fs.SkipDir
		}
		seen++
		if seen > maxSuggestDirs {
			return fs.SkipAll
		}
		rel, rerr := filepath.Rel(repoDir, p)
		if rerr != nil {
			return fs.SkipDir
		}
		rel = filepath.ToSlash(rel)
		if strings.Count(rel, "/") >= maxSuggestDepth {
			return fs.SkipDir
		}
		for _, x := range exclude {
			if rel == x || nested(x, rel) {
				return fs.SkipDir
			}
		}
		f, ferr := inspectDir(p)
		if ferr != nil {
			return fs.SkipDir // unreadable: nothing below it can be read either
		}
		if f.Problem != "" {
			return nil
		}
		f.Path, f.SuggestedName = rel, DeriveName(rel)
		out = append(out, f)
		// A project's language folders are not projects of their own.
		return fs.SkipDir
	})
	if err != nil {
		return nil, fmt.Errorf("search the clone for i18n folders: %w", err)
	}
	return out, nil
}

// Broken reports whether a project's folder is gone (SPEC §8.6): it does
// not exist, or nothing but the snapshot folder is left in it (the language
// files moved away in a commit).
func Broken(repoDir string, p Project) bool {
	f, err := inspectDir(filepath.Join(repoDir, filepath.FromSlash(p.Path)))
	return err != nil || f.Problem == ErrNoLanguages.Error()
}
