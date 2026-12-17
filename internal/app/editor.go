package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/Mark7888/open-app-localizer/internal/config"
	"github.com/Mark7888/open-app-localizer/internal/editor"
	"github.com/Mark7888/open-app-localizer/internal/fsx"
	"github.com/Mark7888/open-app-localizer/internal/i18n"
	"github.com/Mark7888/open-app-localizer/internal/project"
	"github.com/Mark7888/open-app-localizer/internal/resolve"
	"github.com/Mark7888/open-app-localizer/internal/snapshot"
	"github.com/Mark7888/open-app-localizer/internal/undo"
	"github.com/Mark7888/open-app-localizer/internal/validate"
	"github.com/Mark7888/open-app-localizer/internal/watch"
)

// Errors of the editor.
var (
	// ErrNoProjectSelected is an editor call while the repository has no
	// project.
	ErrNoProjectSelected = errors.New("no project is selected")
	// ErrProjectBroken is an editor call on a project whose folder is gone
	// (SPEC §8.6).
	ErrProjectBroken = errors.New("the project folder is missing; relocate or remove the project")
)

// EditorChange is sent with EventEditorChanged.
type EditorChange struct {
	// Files are the changed paths, relative to the repository root and
	// '/'-separated; empty when the whole project should be re-read.
	Files []string `json:"files"`
	// Outside is a change made outside OAL (another editor, git).
	Outside bool `json:"outside"`
}

// editorState is the open repository's editor: the selected project's
// model, cached until something changes on disk, and the file watcher.
type editorState struct {
	own     *watch.Own
	watcher *watch.Watcher
	// changes wakes the editor loop; pending holds the changed paths.
	changes   chan struct{}
	pendingMu sync.Mutex
	pending   []string
	// done is closed when the editor loop has stopped.
	done chan struct{}

	// The fields below are guarded by repoSession.op.
	projectID string
	model     *snapshot.Model
	problems  []validate.Problem
	// history is the undo and redo history of the files OAL wrote (SPEC
	// §15); in memory only.
	history *undo.History
}

func newEditorState() editorState {
	return editorState{own: watch.NewOwn(), changes: make(chan struct{}, 1), done: make(chan struct{}), history: undo.New()}
}

// undoKey is the history a written file belongs to: the language file
// itself, or the language file a snapshot belongs to, relative to the
// repository root (SPEC §15.2).
func undoKey(repoDir, path string) string {
	r, err := filepath.Rel(repoDir, path)
	if err != nil {
		return filepath.ToSlash(path)
	}
	parts := strings.Split(filepath.ToSlash(r), "/")
	parts = slices.DeleteFunc(parts, func(p string) bool { return p == project.SnapshotDir })
	return strings.Join(parts, "/")
}

// ownWriter writes the project's files and records each write so the
// watcher does not report it as an outside change (SPEC §10.7).
type ownWriter struct{ own *watch.Own }

func (w ownWriter) WriteFile(path string, data []byte) error {
	w.own.Wrote(path, data)
	return fsx.WriteFileAtomic(path, data, 0o644) //nolint:wrapcheck // fsx names the path.
}

func (w ownWriter) Remove(path string) error {
	w.own.Removed(path)
	return snapshot.DiskWriter{}.Remove(path) //nolint:wrapcheck // DiskWriter names the path.
}

// startEditor starts the file watcher and the loop that handles its
// changes. Called once the repository is ready.
func (s *Session) startEditor(rs *repoSession) {
	w, err := watch.New(watch.Options{
		Own:    rs.ed.own,
		Logger: s.d.Logger,
		After:  s.d.WatchAfter,
		OnChange: func(paths []string) {
			rs.ed.pendingMu.Lock()
			rs.ed.pending = append(rs.ed.pending, paths...)
			rs.ed.pendingMu.Unlock()
			select {
			case rs.ed.changes <- struct{}{}:
			default:
			}
		},
	})
	if err != nil {
		s.d.Logger.Warn("files will not be watched", "error", err)
		close(rs.ed.done)
		return
	}
	rs.ed.watcher = w
	rs.op.Lock()
	s.watchProjects(rs)
	rs.op.Unlock()
	go s.editorLoop(rs)
}

// stopEditor stops the watcher after the editor loop has stopped. The
// repository's context must be cancelled first.
func (rs *repoSession) stopEditor() {
	<-rs.ed.done
	if rs.ed.watcher != nil {
		rs.ed.watcher.Close()
	}
}

// editorLoop handles outside changes until the repository closes: it
// drops the cached model, re-reads the config when it changed, and tells
// the frontend.
func (s *Session) editorLoop(rs *repoSession) {
	defer close(rs.ed.done)
	for {
		select {
		case <-rs.ctx.Done():
			return
		case <-rs.ed.changes:
		}
		rs.ed.pendingMu.Lock()
		paths := rs.ed.pending
		rs.ed.pending = nil
		rs.ed.pendingMu.Unlock()

		rs.op.Lock()
		if rs.ctx.Err() == nil {
			s.outsideChange(rs, paths)
		}
		rs.op.Unlock()
	}
}

// outsideChange reacts to files changed outside OAL. Called with rs.op
// held.
func (s *Session) outsideChange(rs *repoSession, paths []string) {
	var rel []string
	configChanged := false
	for _, p := range paths {
		r, err := filepath.Rel(rs.dir, p)
		if err != nil || strings.HasPrefix(r, "..") {
			continue
		}
		r = filepath.ToSlash(r)
		if r == project.FileName {
			configChanged = true
		}
		// An outside change clears that file's undo history (SPEC §15.4).
		rs.ed.history.Clear(undoKey(rs.dir, p))
		rel = append(rel, r)
	}
	s.d.Logger.Debug("files changed outside", "repo", rs.owner+"/"+rs.name, "files", len(rel))
	if configChanged {
		s.refresh(rs, "")
	} else {
		rs.ed.model = nil
	}
	s.emitEditor(rs, EditorChange{Files: rel, Outside: true})
}

func (s *Session) emitEditor(rs *repoSession, c EditorChange) {
	if c.Files == nil {
		c.Files = []string{}
	}
	if rs.ctx.Err() == nil {
		s.d.Runtime.Emit(EventEditorChanged, c)
	}
}

// watchProjects watches the repository root (for .openapplocalizer.json)
// and every project folder. Folders that do not exist (broken projects)
// are skipped. Called with rs.op held.
func (s *Session) watchProjects(rs *repoSession) {
	w := rs.ed.watcher
	if w == nil {
		return
	}
	if err := w.Watch(rs.dir, false); err != nil {
		s.d.Logger.Warn("the repository folder cannot be watched", "error", err)
	}
	for _, p := range rs.snapshot().Config.Projects {
		if err := w.Watch(filepath.Join(rs.dir, filepath.FromSlash(p.Path)), true); err != nil {
			s.d.Logger.Debug("a project folder cannot be watched", "project", p.ID, "error", err)
		}
	}
}

// unwatchProjects stops watching the project folders, so that folders in
// them can be renamed and deleted on Windows (see watch.Watcher.Unwatch).
// Called with rs.op held.
func (s *Session) unwatchProjects(rs *repoSession) {
	w := rs.ed.watcher
	if w == nil {
		return
	}
	for _, p := range rs.snapshot().Config.Projects {
		w.Unwatch(filepath.Join(rs.dir, filepath.FromSlash(p.Path)))
	}
}

// withTree is withRepo for operations that may move or delete folders in
// the working tree (git checkout and pull, relocating a project, removing
// a language). The project folders are not watched while fn runs; outside
// edits in that time are picked up because these operations re-read the
// project afterwards.
func (s *Session) withTree(fn func(rs *repoSession) error) error {
	return s.withRepo(func(rs *repoSession) error {
		s.unwatchProjects(rs)
		defer s.watchProjects(rs)
		return fn(rs)
	})
}

// invalidateEditor drops the cached model after the config, the branch or
// the working tree changed, and tells the frontend. Called with rs.op
// held.
func (s *Session) invalidateEditor(rs *repoSession) {
	rs.ed.model = nil
	s.watchProjects(rs)
	s.emitEditor(rs, EditorChange{})
}

// loadedProject returns the selected project's model, loading it (and
// creating missing snapshots, SPEC §10.5) when it is not cached. Called
// with rs.op held.
func (s *Session) loadedProject(rs *repoSession, baseline bool) (*snapshot.Model, error) {
	id := rs.snapshot().ProjectID
	if id == "" {
		return nil, ErrNoProjectSelected
	}
	if rs.ed.model != nil && rs.ed.projectID == id {
		return rs.ed.model, nil
	}
	c, err := project.Load(rs.dir)
	if err != nil {
		return nil, wrap("read the project settings", err)
	}
	p, ok := c.Find(id)
	if !ok {
		return nil, fmt.Errorf("%w: %s", project.ErrNoProject, id)
	}
	if project.Broken(rs.dir, p) {
		return nil, ErrProjectBroken
	}
	m, err := snapshot.Load(snapshot.Project{
		Dir: filepath.Join(rs.dir, filepath.FromSlash(p.Path)), Layout: p.Layout,
		Primary: p.Primary, LiteralDots: p.KeySeparator.Literal,
	})
	if err != nil {
		return nil, wrap("read the project", err)
	}
	if baseline {
		wrote, err := m.Baseline(ownWriter{rs.ed.own})
		if err != nil {
			s.d.Logger.Warn("some snapshots could not be created", "project", id, "error", err)
		}
		if wrote {
			s.d.Logger.Info("baseline created", "repo", rs.owner+"/"+rs.name, "project", id)
		}
	}
	rs.ed.projectID, rs.ed.model, rs.ed.problems = id, m, validate.Check(m)
	return m, nil
}

// EditorOverview is the selected project as the file list, the problems
// panel and the step bar show it.
// The fields of editor.Overview are repeated rather than embedded: the
// Wails binding generator does not follow embedded structs.
type EditorOverview struct {
	ProjectID  string                 `json:"projectId"`
	Languages  []editor.LanguageEntry `json:"languages"`
	Strays     []editor.Stray         `json:"strays"`
	Problems   []validate.Problem     `json:"problems"`
	Unfinished bool                   `json:"unfinished"`
	Collision  bool                   `json:"collision"`
	Namespaced bool                   `json:"namespaced"`
	// UI is the remembered view state (SPEC §10.9).
	UI config.UIState `json:"ui"`
	// Resolve is the stepper (SPEC §12).
	Resolve resolve.State `json:"resolve"`
	// AI are the AI statuses of tokens since the last Apply (SPEC §14.4).
	AI []Badge `json:"ai"`
}

// Editor is the service behind the two-pane editor (SPEC §11): the file
// list, the aligned rows, edits, approve and revert, and languages.
type Editor struct {
	s *Session
}

// withProject runs fn with the selected project's model loaded and the
// repository's lock held.
func (e *Editor) withProject(fn func(rs *repoSession, m *snapshot.Model) error) error {
	return e.withProjectIn(e.s.withRepo, fn)
}

// withProjectIn is withProject under the given lock helper: withRepo, or
// withTree for an operation that deletes folders.
func (e *Editor) withProjectIn(with func(func(rs *repoSession) error) error, fn func(rs *repoSession, m *snapshot.Model) error) error {
	return with(func(rs *repoSession) error {
		m, err := e.s.loadedProject(rs, true)
		if err != nil {
			return err
		}
		return fn(rs, m)
	})
}

// change runs one operation that writes files, then re-checks the project
// and returns the new overview. A failed operation drops the cached model,
// so the next call reads what actually reached the disk.
func (e *Editor) change(what string, fn func(m *snapshot.Model, w snapshot.Writer) error) (EditorOverview, error) {
	return e.record(what, func(_ *repoSession, m *snapshot.Model, w snapshot.Writer) error { return fn(m, w) })
}

// changeIn is change under the given lock helper (see withProjectIn),
// for operations that are not undone (adding and removing a language):
// the files they touch lose their undo history.
func (e *Editor) changeIn(with func(func(rs *repoSession) error) error, what string, fn func(m *snapshot.Model, w snapshot.Writer) error) (EditorOverview, error) {
	return e.changeWith(with, what, undoNone, func(_ *repoSession, m *snapshot.Model, w snapshot.Writer) error { return fn(m, w) })
}

// undoMode is how an operation's writes enter the undo history (SPEC
// §15).
type undoMode int

const (
	// undoNone records nothing and clears the histories of the files
	// written: the operation cannot be undone.
	undoNone undoMode = iota
	// undoEntry records one entry, undone as a whole in every file.
	undoEntry
	// undoPerFile records one entry per file, so undo in one file leaves
	// the others alone (an AI chunk, SPEC §15.2).
	undoPerFile
)

// changeWith runs one operation that writes files and records them in the
// undo history as mode says. An entry is recorded even when the operation
// failed half way, so what did reach the disk can be undone.
func (e *Editor) changeWith(with func(func(rs *repoSession) error) error, what string, mode undoMode, fn func(rs *repoSession, m *snapshot.Model, w snapshot.Writer) error) (EditorOverview, error) {
	var o EditorOverview
	err := e.withProjectIn(with, func(rs *repoSession, m *snapshot.Model) error {
		rec := undo.NewRecorder(ownWriter{rs.ed.own})
		err := fn(rs, m, rec)
		changes := rec.Changes()
		keys := make([]string, 0, len(changes))
		for _, c := range changes {
			keys = append(keys, undoKey(rs.dir, c.Path))
		}
		switch mode {
		case undoEntry:
			rs.ed.history.Record(what, keys, changes)
		case undoPerFile:
			byKey := map[string][]undo.Change{}
			var order []string
			for i, c := range changes {
				if _, ok := byKey[keys[i]]; !ok {
					order = append(order, keys[i])
				}
				byKey[keys[i]] = append(byKey[keys[i]], c)
			}
			for _, k := range order {
				rs.ed.history.Record(what, []string{k}, byKey[k])
			}
		default:
			for _, k := range keys {
				rs.ed.history.Clear(k)
			}
		}
		if err != nil {
			rs.ed.model = nil
			return fmt.Errorf("%s: %w", what, err)
		}
		rs.ed.problems = validate.Check(m)
		o = e.overview(rs, m)
		return nil
	})
	return o, err
}

// record is change for an operation that can be undone, with access to
// the repository (for the session file).
func (e *Editor) record(what string, fn func(rs *repoSession, m *snapshot.Model, w snapshot.Writer) error) (EditorOverview, error) {
	return e.changeWith(e.s.withRepo, what, undoEntry, fn)
}

func (e *Editor) overview(rs *repoSession, m *snapshot.Model) EditorOverview {
	sess := e.loadUI(rs)
	problems := e.problems(rs, m, sess)
	o := editor.BuildOverview(m, problems)
	return EditorOverview{
		ProjectID: rs.ed.projectID, Languages: o.Languages, Strays: o.Strays, Problems: o.Problems,
		Unfinished: o.Unfinished, Collision: o.Collision, Namespaced: o.Namespaced, UI: sess.UI,
		Resolve: resolve.Compute(m, problems, sess), AI: badges(sess),
	}
}

// problems are the project's problems with the AI reviewer's rejections
// added (SPEC §13).
func (e *Editor) problems(rs *repoSession, m *snapshot.Model, sess config.SessionState) []validate.Problem {
	rejected := rejectedProblems(m, sess)
	if len(rejected) == 0 {
		return rs.ed.problems
	}
	return append(slices.Clone(rs.ed.problems), rejected...)
}

// sessionPath is the session file of the selected project on the current
// branch; "" when HEAD is detached.
func (e *Editor) sessionPath(rs *repoSession) string {
	st := rs.snapshot()
	if st.Branch == "" || st.ProjectID == "" {
		return ""
	}
	p, err := e.s.d.Paths.Session(rs.owner, rs.name, st.Branch, st.ProjectID)
	if err != nil {
		return ""
	}
	return p
}

func (e *Editor) loadUI(rs *repoSession) config.SessionState {
	path := e.sessionPath(rs)
	if path == "" {
		s, _ := config.LoadSession("")
		return s
	}
	s, err := config.LoadSession(path)
	if err != nil {
		e.s.d.Logger.Warn("the session file could not be read; starting fresh", "error", err)
	}
	return s
}

// Overview returns the selected project's file list, counts and problems.
// It creates missing snapshots first (SPEC §10.5).
func (e *Editor) Overview() (EditorOverview, error) {
	var o EditorOverview
	err := e.withProject(func(rs *repoSession, m *snapshot.Model) error {
		o = e.overview(rs, m)
		return nil
	})
	return o, err
}

// View returns the rows of the editor with lang in the right pane (SPEC
// §11.3).
func (e *Editor) View(lang string) (editor.View, error) {
	var v editor.View
	err := e.withProject(func(rs *repoSession, m *snapshot.Model) error {
		var err error
		v, err = editor.BuildView(m, lang, e.problems(rs, m, e.loadUI(rs)))
		return wrap("show "+lang, err)
	})
	return v, err
}

// SetValue writes a token's value (SPEC §11.6). path is the row's path.
// A translation typed into a missing token is remembered as filled in, so
// it is reviewed in step 4 rather than step 1 (SPEC §12.2).
func (e *Editor) SetValue(lang, ns, path, value string) (EditorOverview, error) {
	p := i18n.ParseID(path)
	return e.record("save "+p.Dotted(), func(rs *repoSession, m *snapshot.Model, w snapshot.Writer) error {
		f := m.File(lang, ns)
		wasNull := false
		if f != nil && lang != m.Project.Primary {
			cur := snapshot.LeafAt(f.Tree, p)
			wasNull = cur != nil && cur.Kind == i18n.KindNull
		}
		if err := m.SetValue(w, lang, ns, p, &value); err != nil {
			return wrap("save "+p.Dotted(), err)
		}
		if wasNull {
			e.editSession(rs, func(s *config.SessionState) { s.AddFilled(config.TokenRef{Lang: lang, NS: ns, Path: path}) })
		}
		return nil
	})
}

// SetMissing writes a token as null: missing, to translate (SPEC §10.4).
func (e *Editor) SetMissing(lang, ns, path string) (EditorOverview, error) {
	return e.change("clear "+i18n.ParseID(path).Dotted(), func(m *snapshot.Model, w snapshot.Writer) error {
		return m.SetValue(w, lang, ns, i18n.ParseID(path), nil)
	})
}

// Approve copies a token's current value into its snapshot (SPEC §10.3).
func (e *Editor) Approve(lang, ns, path string) (EditorOverview, error) {
	return e.change("approve "+i18n.ParseID(path).Dotted(), func(m *snapshot.Model, w snapshot.Writer) error {
		return m.Approve(w, lang, ns, i18n.ParseID(path))
	})
}

// Revert copies a token's snapshot value back into the file (SPEC §10.3).
func (e *Editor) Revert(lang, ns, path string) (EditorOverview, error) {
	return e.change("revert "+i18n.ParseID(path).Dotted(), func(m *snapshot.Model, w snapshot.Writer) error {
		return m.Revert(w, lang, ns, i18n.ParseID(path))
	})
}

// KnownLanguages lists the languages that can be added (SPEC §10.8):
// every known code the project does not have yet.
func (e *Editor) KnownLanguages() ([]i18n.KnownLanguage, error) {
	var out []i18n.KnownLanguage
	err := e.withProject(func(_ *repoSession, m *snapshot.Model) error {
		out = slices.DeleteFunc(i18n.KnownLanguages(), func(k i18n.KnownLanguage) bool {
			return slices.ContainsFunc(m.Languages, func(l *snapshot.Language) bool { return strings.EqualFold(l.Code, k.Code) })
		})
		return nil
	})
	return out, err
}

// AddLanguage creates a language with every token missing (SPEC §10.8).
// Like removing one, it is not an undo entry (SPEC §15.1).
func (e *Editor) AddLanguage(code string) (EditorOverview, error) {
	code = strings.TrimSpace(code)
	o, err := e.changeIn(e.s.withRepo, "add "+code, func(m *snapshot.Model, w snapshot.Writer) error {
		return m.AddLanguage(w, code)
	})
	if err == nil {
		e.s.d.Logger.Info("language added", "project", o.ProjectID, "language", code)
	}
	return o, err
}

// RemoveLanguage deletes a language's files and snapshots (SPEC §10.8).
func (e *Editor) RemoveLanguage(code string) (EditorOverview, error) {
	// Removing a namespaced language deletes its folders.
	o, err := e.changeIn(e.s.withTree, "remove "+code, func(m *snapshot.Model, w snapshot.Writer) error {
		return m.RemoveLanguage(w, code)
	})
	if err == nil {
		e.s.d.Logger.Info("language removed", "project", o.ProjectID, "language", code)
	}
	return o, err
}

// LanguageFiles lists the files removing a language deletes, for the
// confirmation, relative to the repository root.
func (e *Editor) LanguageFiles(code string) ([]string, error) {
	var out []string
	err := e.withProject(func(rs *repoSession, m *snapshot.Model) error {
		l := m.Language(code)
		if l == nil {
			return fmt.Errorf("%w: %s", snapshot.ErrNoLanguage, code)
		}
		for _, f := range l.Files {
			for _, p := range []string{m.FilePath(f.Lang, f.NS), m.SnapshotPath(f.Lang, f.NS)} {
				if _, err := os.Stat(p); err != nil {
					continue
				}
				if r, err := filepath.Rel(rs.dir, p); err == nil {
					out = append(out, filepath.ToSlash(r))
				}
			}
		}
		return nil
	})
	return out, err
}

// UseLiteralDots switches the selected project to keySeparator: false
// (SPEC §9.4), the answer to the collision prompt.
func (e *Editor) UseLiteralDots() (RepoState, error) {
	rs, err := e.s.current()
	if err != nil {
		return RepoState{}, err
	}
	id := rs.snapshot().ProjectID
	return e.s.editConfig(func() string { return id }, func(_ *repoSession, c project.Config) (project.Config, error) {
		p, ok := c.Find(id)
		if !ok {
			return c, fmt.Errorf("%w: %s", project.ErrNoProject, id)
		}
		next, _, err := c.Update(id, project.Input{Name: p.Name, Path: p.Path, Layout: p.Layout, Primary: p.Primary, LiteralDots: true})
		return next, wrap("use literal dots", err)
	}, nil)
}

// editSession changes the session file of the selected project on the
// current branch. A session file that cannot be written is logged, not
// returned: it holds hints (declined renames, filled tokens), and the
// files on disk are the truth.
func (e *Editor) editSession(rs *repoSession, fn func(*config.SessionState)) {
	path := e.sessionPath(rs)
	if path == "" {
		return
	}
	s := e.loadUI(rs)
	fn(&s)
	if err := config.SaveSession(path, s); err != nil {
		e.s.d.Logger.Warn("the session file could not be written", "error", err)
	}
}

// SaveUI remembers the editor's view state for the selected project on
// the current branch (SPEC §10.9).
func (e *Editor) SaveUI(ui config.UIState) error {
	return e.s.withRepo(func(rs *repoSession) error {
		path := e.sessionPath(rs)
		if path == "" {
			return nil
		}
		s := e.loadUI(rs)
		s.UI = ui
		return wrap("remember the editor state", config.SaveSession(path, s))
	})
}

// rebuildBaseline rebuilds the selected project's snapshots after its
// primary language changed (SPEC §8.5). Called with rs.op held.
func (s *Session) rebuildBaseline(rs *repoSession) error {
	rs.ed.model = nil
	m, err := s.loadedProject(rs, false)
	if err != nil {
		return err
	}
	if err := m.RebuildBaseline(ownWriter{rs.ed.own}); err != nil {
		rs.ed.model = nil
		return wrap("rebuild the snapshots", err)
	}
	rs.ed.problems = validate.Check(m)
	s.d.Logger.Info("snapshots rebuilt for the new primary language", "repo", rs.owner+"/"+rs.name, "project", rs.ed.projectID)
	s.emitEditor(rs, EditorChange{})
	return nil
}
