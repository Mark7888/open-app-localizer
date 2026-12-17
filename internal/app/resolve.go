package app

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Mark7888/open-app-localizer/internal/config"
	"github.com/Mark7888/open-app-localizer/internal/gitx"
	"github.com/Mark7888/open-app-localizer/internal/i18n"
	"github.com/Mark7888/open-app-localizer/internal/project"
	"github.com/Mark7888/open-app-localizer/internal/resolve"
	"github.com/Mark7888/open-app-localizer/internal/snapshot"
	"github.com/Mark7888/open-app-localizer/internal/undo"
	"github.com/Mark7888/open-app-localizer/internal/validate"
)

// Errors of the resolve flow and Apply.
var (
	// ErrUnfinished is Apply while the project has unfinished work (SPEC
	// §10.6): nothing unfinished is committed.
	ErrUnfinished = errors.New("the project has unfinished work; finish every step first")
	// ErrNoAuthor is Apply without user.name or user.email in git's
	// config (SPEC §17.2).
	ErrNoAuthor = errors.New(`git does not know who you are. Set your name and email, for example:
  git config --global user.name "Your Name"
  git config --global user.email "you@example.com"`)
	// ErrNothingToCommit is Apply when the project's files match HEAD.
	ErrNothingToCommit = errors.New("there is nothing to commit")
	// ErrEmptyMessage is Apply with an empty commit message.
	ErrEmptyMessage = errors.New("the commit message is empty")
)

// UndoResult is the outcome of Undo and Redo.
type UndoResult struct {
	// Done is false when there was nothing to undo or redo.
	Done bool `json:"done"`
	// Label says what was undone or redone.
	Label    string         `json:"label"`
	Overview EditorOverview `json:"overview"`
}

// fileKeys are the undo histories of a language's file for ns, or of all
// its files when ns is "" (SPEC §15.2).
func fileKeys(rs *repoSession, m *snapshot.Model, lang, ns string) []string {
	l := m.Language(lang)
	if l == nil {
		return nil
	}
	var out []string
	for _, f := range l.Files {
		if ns == "" || f.NS == ns {
			out = append(out, undoKey(rs.dir, m.FilePath(f.Lang, f.NS)))
		}
	}
	return out
}

func (e *Editor) undoRedo(lang, ns string, redo bool) (UndoResult, error) {
	var res UndoResult
	err := e.withProject(func(rs *repoSession, m *snapshot.Model) error {
		fsys := undo.DiskFS{Writer: ownWriter{rs.ed.own}}
		keys := fileKeys(rs, m, lang, ns)
		var entry *undo.Entry
		var err error
		if redo {
			entry, err = rs.ed.history.Redo(fsys, keys...)
		} else {
			entry, err = rs.ed.history.Undo(fsys, keys...)
		}
		if errors.Is(err, undo.ErrNothing) || errors.Is(err, undo.ErrNothingToRedo) {
			res.Overview = e.overview(rs, m)
			return nil
		}
		rs.ed.model = nil
		if err != nil {
			if redo {
				return wrap("redo", err)
			}
			return wrap("undo", err)
		}
		m, err = e.s.loadedProject(rs, false)
		if err != nil {
			return err
		}
		res.Done, res.Label, res.Overview = true, entry.Label, e.overview(rs, m)
		return nil
	})
	return res, err
}

// Undo undoes the newest change of the language's file for ns (all its
// files when ns is ""), in every file that change touched (SPEC §15).
func (e *Editor) Undo(lang, ns string) (UndoResult, error) { return e.undoRedo(lang, ns, false) }

// Redo redoes the newest undone change of the language's file for ns.
func (e *Editor) Redo(lang, ns string) (UndoResult, error) { return e.undoRedo(lang, ns, true) }

// ApproveAll approves every change of a language except keys the primary
// does not have (SPEC §12.2: those can only be deleted).
func (e *Editor) ApproveAll(lang string) (EditorOverview, error) {
	return e.change("approve all of "+lang, func(m *snapshot.Model, w snapshot.Writer) error {
		return m.ApproveKnown(w, lang)
	})
}

// RevertAll reverts every change of a language.
func (e *Editor) RevertAll(lang string) (EditorOverview, error) {
	return e.change("revert all of "+lang, func(m *snapshot.Model, w snapshot.Writer) error {
		return m.RevertLanguage(w, lang)
	})
}

// DeleteKey removes a key the primary does not have from a language's file
// and snapshot (SPEC §12.2).
func (e *Editor) DeleteKey(lang, ns, path string) (EditorOverview, error) {
	p := i18n.ParseID(path)
	return e.change("delete "+p.Dotted(), func(m *snapshot.Model, w snapshot.Writer) error {
		return m.DeleteKey(w, lang, ns, p)
	})
}

func ref(t config.TokenRef) snapshot.Ref { return snapshot.Ref{NS: t.NS, Path: i18n.ParseID(t.Path)} }

// ConfirmRenames renames each pair's key in every language file and
// snapshot (SPEC §12.3). Confirm and "Confirm all suggestions" both come
// here; several pairs are one undo entry.
func (e *Editor) ConfirmRenames(pairs []config.RenamePair) (EditorOverview, error) {
	what := "rename"
	if len(pairs) == 1 {
		what = fmt.Sprintf("rename %s to %s", i18n.ParseID(pairs[0].From.Path).Dotted(), i18n.ParseID(pairs[0].To.Path).Dotted())
	}
	return e.record(what, func(rs *repoSession, m *snapshot.Model, w snapshot.Writer) error {
		var errs []error
		for _, p := range pairs {
			errs = append(errs, m.Rename(w, ref(p.From), ref(p.To)))
		}
		e.editSession(rs, func(s *config.SessionState) {
			for _, p := range pairs {
				if !slices.Contains(s.Renamed, p) {
					s.Renamed = append(s.Renamed, p)
				}
			}
		})
		return errors.Join(errs...)
	})
}

// DeclineRenames remembers pairs as not renames (SPEC §12.3): the removed
// key goes to step 3, the added key to step 4.
func (e *Editor) DeclineRenames(pairs []config.RenamePair) (EditorOverview, error) {
	var o EditorOverview
	err := e.withProject(func(rs *repoSession, m *snapshot.Model) error {
		e.editSession(rs, func(s *config.SessionState) {
			for _, p := range pairs {
				if !s.IsDeclined(p) {
					s.Declined = append(s.Declined, p)
				}
			}
		})
		o = e.overview(rs, m)
		return nil
	})
	return o, err
}

// AcceptDeletions removes tokens the primary deleted from every language
// file and snapshot (SPEC §12.4).
func (e *Editor) AcceptDeletions(refs []config.TokenRef) (EditorOverview, error) {
	return e.change("accept deletions", func(m *snapshot.Model, w snapshot.Writer) error {
		var errs []error
		for _, r := range refs {
			errs = append(errs, m.AcceptDeletion(w, ref(r)))
		}
		return errors.Join(errs...)
	})
}

// RestoreDeletion puts a deleted key back into the primary at its
// position with the snapshot value, with the rest of its plural group
// (SPEC §12.4).
func (e *Editor) RestoreDeletion(ns, path string) (EditorOverview, error) {
	p := i18n.ParseID(path)
	return e.change("restore "+p.Dotted(), func(m *snapshot.Model, w snapshot.Writer) error {
		return m.RestoreDeletion(w, snapshot.Ref{NS: ns, Path: p})
	})
}

// Mode is how a token is translated in step 4 (SPEC §12.5).
type Mode string

// The modes.
const (
	ModeManual    Mode = "manual"
	ModeAutomatic Mode = "automatic"
)

// ModeChoice is the mode chosen for one primary token in one language.
type ModeChoice struct {
	NS   string `json:"ns"`
	Path string `json:"path"`
	Lang string `json:"lang"`
	Mode Mode   `json:"mode"`
}

// StartTranslations takes the step 4 mode choices (SPEC §12.5): it
// approves the chosen primary tokens and sets them to null in every other
// language, to fill in by hand (Manual) or by AI (Automatic: AI.Start
// with the automatic choices does this and then translates).
func (e *Editor) StartTranslations(choices []ModeChoice) (EditorOverview, error) {
	return e.startTranslations(choices)
}

func (e *Editor) startTranslations(choices []ModeChoice) (EditorOverview, error) {
	var refs []snapshot.Ref
	seen := map[string]bool{}
	for _, c := range choices {
		if c.Mode != ModeManual && c.Mode != ModeAutomatic {
			return EditorOverview{}, fmt.Errorf("unknown translation mode %q", c.Mode)
		}
		if k := c.NS + "\x00" + c.Path; !seen[k] {
			seen[k] = true
			refs = append(refs, snapshot.Ref{NS: c.NS, Path: i18n.ParseID(c.Path)})
		}
	}
	return e.change("choose translation modes", func(m *snapshot.Model, w snapshot.Writer) error {
		return m.StartTranslations(w, refs)
	})
}

// AddMissingKeys writes null for every token the translations lack, so
// they can be filled in (SPEC §10.4).
func (e *Editor) AddMissingKeys() (EditorOverview, error) {
	return e.change("add missing keys", func(m *snapshot.Model, w snapshot.Writer) error {
		return m.AddMissingKeys(w)
	})
}

// ApplyInfo is what the commit dialog shows (SPEC §17.2).
type ApplyInfo struct {
	// Message is the pre-filled commit message.
	Message string          `json:"message"`
	Summary resolve.Summary `json:"summary"`
	// Files are the files the commit will contain.
	Files  []gitx.Change `json:"files"`
	Author gitx.Author   `json:"author"`
	// AuthorError explains a missing author; "" when it is set.
	AuthorError string `json:"authorError"`
	// Unfinished is unfinished work: Apply is not possible.
	Unfinished bool `json:"unfinished"`
}

// ApplyResult is the outcome of Apply.
type ApplyResult struct {
	State    RepoState      `json:"state"`
	Overview EditorOverview `json:"overview"`
}

// projectOf returns the selected project's settings.
func projectOf(rs *repoSession, id string) (project.Project, bool, error) {
	c, err := project.Load(rs.dir)
	if err != nil {
		return project.Project{}, false, wrap("read the project settings", err)
	}
	p, ok := c.Find(id)
	if !ok {
		return p, false, fmt.Errorf("%w: %s", project.ErrNoProject, id)
	}
	return p, len(c.Projects) > 1, nil
}

func repoRel(rs *repoSession, path string) string {
	r, err := filepath.Rel(rs.dir, path)
	if err != nil {
		return path
	}
	return filepath.ToSlash(r)
}

// commitPaths are the paths Apply commits (SPEC §17.3).
func commitPaths(p project.Project) []string { return []string{p.Path, project.FileName} }

func (e *Editor) applyInfo(rs *repoSession, m *snapshot.Model) (ApplyInfo, error) {
	info := ApplyInfo{Files: []gitx.Change{}, Unfinished: validate.Unfinished(m, rs.ed.problems)}
	p, multi, err := projectOf(rs, rs.ed.projectID)
	if err != nil {
		return info, err
	}
	if info.Files, err = rs.repo.ChangesIn(rs.ctx, commitPaths(p)...); err != nil {
		return info, wrap("list the files to commit", err)
	}
	before, after := map[string]string{}, map[string]string{}
	for _, ns := range m.Namespaces {
		b, ok, err := rs.repo.ShowFile(rs.ctx, "HEAD", repoRel(rs, m.SnapshotPath(m.Project.Primary, ns)))
		if err != nil {
			return info, wrap("read the committed snapshot", err)
		}
		if ok {
			if tree, err := i18n.Parse(b); err == nil {
				leaves(before, ns, tree)
			}
		}
		if f := m.Primary().File(ns); f != nil {
			leaves(after, ns, f.Snap)
		}
	}
	var langs []string
	owner := map[string]string{}
	for _, l := range m.Languages[1:] {
		for _, f := range l.Files {
			owner[repoRel(rs, m.FilePath(f.Lang, f.NS))] = l.Code
			owner[repoRel(rs, m.SnapshotPath(f.Lang, f.NS))] = l.Code
		}
	}
	for _, c := range info.Files {
		if code, ok := owner[c.Path]; ok {
			langs = append(langs, code)
		}
	}
	info.Summary = resolve.Summarize(before, after, e.loadUI(rs).Renamed, langs)
	info.Message = resolve.CommitMessage(p.Name, multi, info.Summary)
	info.Author, err = rs.repo.Author(rs.ctx)
	if err != nil {
		return info, wrap("read the commit author", err)
	}
	if !info.Author.Complete() {
		info.AuthorError = ErrNoAuthor.Error()
	}
	return info, nil
}

func leaves(into map[string]string, ns string, tree *i18n.Node) {
	for _, l := range i18n.Leaves(tree) {
		if l.Node.Kind == i18n.KindString {
			into[resolve.Key(ns, l.Path.ID())] = l.Node.Str
		}
	}
}

// ApplyInfo returns the commit dialog's content (SPEC §17.2).
func (e *Editor) ApplyInfo() (ApplyInfo, error) {
	var info ApplyInfo
	err := e.withProject(func(rs *repoSession, m *snapshot.Model) error {
		var err error
		info, err = e.applyInfo(rs, m)
		return err
	})
	return info, err
}

// Apply commits the selected project's folder and .openapplocalizer.json
// with message (SPEC §17.3), leaving anything else the user staged staged.
// It refuses while the project has unfinished work. Afterwards the
// project's session state and the undo history are cleared.
func (e *Editor) Apply(message string) (ApplyResult, error) {
	var res ApplyResult
	message = strings.TrimSpace(message)
	if message == "" {
		return res, ErrEmptyMessage
	}
	err := e.withProject(func(rs *repoSession, m *snapshot.Model) error {
		info, err := e.applyInfo(rs, m)
		switch {
		case err != nil:
			return err
		case info.Unfinished:
			return ErrUnfinished
		case info.AuthorError != "":
			return ErrNoAuthor
		case len(info.Files) == 0:
			return ErrNothingToCommit
		}
		p, _, err := projectOf(rs, rs.ed.projectID)
		if err != nil {
			return err
		}
		if err := rs.repo.CommitOnly(rs.ctx, message, commitPaths(p)...); err != nil {
			return wrap("commit", err)
		}
		e.s.d.Logger.Info("applied", "repo", rs.owner+"/"+rs.name, "project", p.ID, "files", len(info.Files))
		e.editSession(rs, func(s *config.SessionState) { s.ClearResolve() })
		rs.ed.history.ClearAll()
		res.State = e.s.refresh(rs, "")
		m, err = e.s.loadedProject(rs, true)
		if err != nil {
			return err
		}
		res.Overview = e.overview(rs, m)
		return nil
	})
	return res, err
}

// UnfinishedProjects names the projects of the repository with unfinished
// work (SPEC §10.6), for the warning before a pull (SPEC §7.4).
func (s *Session) UnfinishedProjects() ([]string, error) {
	out := []string{}
	err := s.withRepo(func(rs *repoSession) error {
		c, err := project.Load(rs.dir)
		if errors.Is(err, project.ErrNoConfig) {
			return nil
		}
		if err != nil {
			return wrap("read the project settings", err)
		}
		for _, p := range c.Projects {
			if project.Broken(rs.dir, p) {
				continue
			}
			m, err := snapshot.Load(snapshot.Project{
				Dir: filepath.Join(rs.dir, filepath.FromSlash(p.Path)), Layout: p.Layout,
				Primary: p.Primary, LiteralDots: p.KeySeparator.Literal,
			})
			if err != nil {
				continue
			}
			if validate.Unfinished(m, validate.Check(m)) {
				out = append(out, p.Name)
			}
		}
		return nil
	})
	return out, err
}
