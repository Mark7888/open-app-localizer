package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/Mark7888/open-app-localizer/internal/config"
	"github.com/Mark7888/open-app-localizer/internal/gitx"
	"github.com/Mark7888/open-app-localizer/internal/i18n"
	"github.com/Mark7888/open-app-localizer/internal/project"
	"github.com/Mark7888/open-app-localizer/internal/tools"
)

// FetchInterval is how often the open repository is fetched (SPEC §7.1).
const FetchInterval = 5 * time.Minute

// ErrNoRepoOpen is a call that needs an open repository when none is.
var ErrNoRepoOpen = errors.New("no repository is open")

// Phase is where opening a repository stands (SPEC §6.3).
type Phase string

// The phases of an open repository.
const (
	PhaseCloning     Phase = "cloning"
	PhaseOpening     Phase = "opening"
	PhaseReady       Phase = "ready"
	PhaseCloneFailed Phase = "clone_failed"
	// PhaseFailed is a clone that exists but cannot be used (for example
	// the folder is there but is not a git clone).
	PhaseFailed Phase = "failed"
)

// ConfigStatus is the state of .openapplocalizer.json on the checked-out
// branch (SPEC §8.2).
type ConfigStatus string

// The config states.
const (
	ConfigOK ConfigStatus = "ok"
	// ConfigMissing runs project setup (SPEC §8.3).
	ConfigMissing ConfigStatus = "missing"
	// ConfigUnreadable is shown with the parse error; OAL does not touch it.
	ConfigUnreadable ConfigStatus = "unreadable"
)

// ProjectInfo is a project as the frontend shows it.
type ProjectInfo struct {
	ID      string         `json:"id"`
	Name    string         `json:"name"`
	Path    string         `json:"path"`
	Layout  project.Layout `json:"layout"`
	Primary string         `json:"primary"`
	// PrimaryName is the primary language's English name.
	PrimaryName string `json:"primaryName"`
	LiteralDots bool   `json:"literalDots"`
	// Broken is a project whose folder is gone or holds no language files
	// (SPEC §8.6).
	Broken bool `json:"broken"`
}

// ConfigState is the repository's project settings on the current branch.
type ConfigState struct {
	Status   ConfigStatus      `json:"status"`
	Error    string            `json:"error,omitempty"`
	Projects []ProjectInfo     `json:"projects"`
	Problems []project.Problem `json:"problems"`
}

// RepoState is everything the repository screen's top bar shows; it is sent
// with EventRepoChanged whenever it changes.
type RepoState struct {
	Owner     string `json:"owner"`
	Name      string `json:"name"`
	ClonePath string `json:"clonePath"`
	Phase     Phase  `json:"phase"`
	// Error is why cloning or opening failed.
	Error string             `json:"error,omitempty"`
	Clone gitx.CloneProgress `json:"clone"`

	// Branch is the checked-out branch; "" when HEAD is detached.
	Branch string            `json:"branch"`
	Remote gitx.RemoteStatus `json:"remote"`
	// Fetching is true while a fetch runs.
	Fetching bool `json:"fetching"`
	// LastFetch is when the last successful fetch finished, in Unix
	// milliseconds; 0 before the first one.
	LastFetch int64 `json:"lastFetch"`
	// FetchError is why the last fetch failed; a warning, not a block.
	FetchError string `json:"fetchError,omitempty"`
	// StatusError is why the branch or remote status could not be read.
	StatusError string `json:"statusError,omitempty"`

	Config ConfigState `json:"config"`
	// ProjectID is the selected project; "" when there is none.
	ProjectID string `json:"projectId"`
}

// Session is the open repository (SPEC §6.3, §7, §8). One repository is
// open at a time; opening another closes the first.
type Session struct {
	app *App
	d   Deps
	// reposMu is shared with Repos: both write repos.json.
	reposMu *sync.Mutex

	mu  sync.Mutex
	cur *repoSession
}

// repoSession is one open repository and its lifetime.
type repoSession struct {
	owner, name string
	dir         string
	repo        *gitx.Repo

	// ctx lives as long as the repository is open; closing it cancels a
	// clone, a fetch, and the fetch loop. Stored because the session's
	// methods are called by the frontend without a context of their own.
	ctx    context.Context //nolint:containedctx // See above.
	cancel context.CancelFunc
	// loopDone is closed when the fetch loop has stopped.
	loopDone chan struct{}

	// op serialises git commands and config writes on this clone.
	op sync.Mutex

	stateMu sync.Mutex
	state   RepoState
	emit    func(RepoState)

	// ed is the editor: the selected project's model and the watcher.
	ed editorState

	// ai is the current or last AI run; aiWG waits for a running one
	// when the repository closes.
	aiMu sync.Mutex
	ai   *aiRun
	aiWG sync.WaitGroup
}

// update changes the state and sends it to the frontend.
func (rs *repoSession) update(fn func(*RepoState)) RepoState {
	rs.stateMu.Lock()
	fn(&rs.state)
	st := rs.state
	rs.stateMu.Unlock()
	if rs.ctx.Err() == nil {
		rs.emit(st)
	}
	return st
}

func (rs *repoSession) snapshot() RepoState {
	rs.stateMu.Lock()
	defer rs.stateMu.Unlock()
	return rs.state
}

// current returns the open repository.
func (s *Session) current() (*repoSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cur == nil {
		return nil, ErrNoRepoOpen
	}
	return s.cur, nil
}

// cloneURL is the HTTPS URL a repository is cloned from (SPEC §3.4).
func (s *Session) cloneURL(owner, name string) string {
	if s.d.CloneURL != nil {
		return s.d.CloneURL(owner, name)
	}
	return fmt.Sprintf("https://github.com/%s/%s.git", owner, name)
}

// Open opens an added repository (SPEC §6.3): clones it if its clone is
// missing, fetches, checks out the remembered branch and loads its project
// settings. Progress arrives as EventRepoChanged. A failed clone is not an
// error: the returned state says so, and Retry tries again.
func (s *Session) Open(owner, name string) (RepoState, error) {
	l, err := config.LoadRepos(s.d.Paths.Repos())
	if err != nil {
		return RepoState{}, fmt.Errorf("read the repository list: %w", err)
	}
	entry, ok := l.Find(owner, name)
	if !ok {
		return RepoState{}, fmt.Errorf("open %s/%s: %w", owner, name, config.ErrRepoNotAdded)
	}
	dir, err := s.d.Paths.Clone(entry.Owner, entry.Name)
	if err != nil {
		return RepoState{}, fmt.Errorf("open %s: %w", entry.FullName(), err)
	}
	s.Close()

	ctx, cancel := context.WithCancel(s.app.base)
	rs := &repoSession{
		owner: entry.Owner, name: entry.Name, dir: dir,
		repo:     gitx.Open(tools.NewGit(s.d.Runner), dir),
		ctx:      ctx,
		cancel:   cancel,
		loopDone: make(chan struct{}),
		ed:       newEditorState(),
		emit:     func(st RepoState) { s.d.Runtime.Emit(EventRepoChanged, st) },
		state: RepoState{
			Owner: entry.Owner, Name: entry.Name, ClonePath: dir, Phase: PhaseOpening,
			Config: ConfigState{Projects: []ProjectInfo{}, Problems: []project.Problem{}},
		},
	}
	s.mu.Lock()
	s.cur = rs
	s.mu.Unlock()

	st := s.open(rs, entry)
	if st.Phase == PhaseReady {
		go s.fetchLoop(rs)
		s.startEditor(rs)
	} else {
		close(rs.loopDone)
		close(rs.ed.done)
	}
	return st, nil
}

// open runs the steps of SPEC §6.3 up to the session restore, which needs
// the editor.
func (s *Session) open(rs *repoSession, entry config.Repo) RepoState {
	rs.op.Lock()
	defer rs.op.Unlock()
	log := s.d.Logger.With("repo", entry.FullName())

	if !gitx.IsClone(rs.dir) {
		if _, err := os.Stat(rs.dir); err == nil {
			return rs.update(func(st *RepoState) {
				st.Phase, st.Error = PhaseFailed, fmt.Sprintf("%s exists but is not a git clone. Move it away or delete it, then try again.", rs.dir)
			})
		}
		rs.update(func(st *RepoState) { st.Phase, st.Error = PhaseCloning, "" })
		log.Info("cloning")
		err := gitx.Clone(rs.ctx, tools.NewGit(s.d.Runner), s.cloneURL(entry.Owner, entry.Name), rs.dir, func(p gitx.CloneProgress) {
			rs.update(func(st *RepoState) { st.Clone = p })
		})
		if err != nil {
			msg := err.Error()
			if errors.Is(rs.ctx.Err(), context.Canceled) {
				msg = "Cloning was cancelled."
			}
			log.Warn("clone failed", "error", err)
			rs.stateMu.Lock()
			rs.state.Phase, rs.state.Error = PhaseCloneFailed, msg
			st := rs.state
			rs.stateMu.Unlock()
			// Sent even after a cancel: the screen is waiting for it.
			rs.emit(st)
			return st
		}
		log.Info("cloned")
	}
	rs.update(func(st *RepoState) { st.Phase = PhaseOpening })

	s.fetch(rs)
	if err := s.checkoutRemembered(rs, entry); err != nil {
		log.Warn("the remembered branch could not be checked out", "branch", entry.LastBranch, "error", err)
	}
	s.refresh(rs, entry.LastProject)
	return rs.update(func(st *RepoState) { st.Phase = PhaseReady })
}

// checkoutRemembered checks out the branch last used in this repository,
// unless the working tree has changes that would be in the way. A first
// open stays on the default branch the clone checked out.
func (s *Session) checkoutRemembered(rs *repoSession, entry config.Repo) error {
	current, err := rs.repo.CurrentBranch(rs.ctx)
	if err != nil && !errors.Is(err, gitx.ErrDetached) {
		return wrap("read the current branch", err)
	}
	want := entry.LastBranch
	if want == "" || want == current {
		return s.rememberBranch(rs, current)
	}
	changes, err := rs.repo.LocalChanges(rs.ctx)
	if err != nil {
		return wrap("list the local changes", err)
	}
	if len(changes) > 0 {
		// Nothing is discarded: OAL stays on the current branch and
		// remembers it, so the next open does not try again (SPEC §6.3).
		if err := s.rememberBranch(rs, current); err != nil {
			s.d.Logger.Warn("could not remember the branch", "error", err)
		}
		return fmt.Errorf("the working tree of %s has changes; staying on %s", current, current)
	}
	if err := rs.repo.Checkout(rs.ctx, want); err != nil {
		return wrap("check out the remembered branch", err)
	}
	return s.rememberBranch(rs, want)
}

// rememberBranch stores the checked-out branch in repos.json (SPEC §7.2).
func (s *Session) rememberBranch(rs *repoSession, branch string) error {
	if branch == "" {
		return nil
	}
	return s.updateEntry(rs, func(r *config.Repo) { r.LastBranch = branch })
}

func (s *Session) updateEntry(rs *repoSession, fn func(*config.Repo)) error {
	s.reposMu.Lock()
	defer s.reposMu.Unlock()
	l, err := config.LoadRepos(s.d.Paths.Repos())
	if err != nil {
		return fmt.Errorf("read the repository list: %w", err)
	}
	l, err = l.Update(rs.owner, rs.name, fn)
	if err != nil {
		return fmt.Errorf("remember the state of %s/%s: %w", rs.owner, rs.name, err)
	}
	if err := config.SaveRepos(s.d.Paths.Repos(), l); err != nil {
		return fmt.Errorf("remember the state of %s/%s: %w", rs.owner, rs.name, err)
	}
	return nil
}

// fetch runs one fetch and recomputes the remote status. A failure is a
// warning on the top bar (SPEC §7.1). Called with rs.op held.
func (s *Session) fetch(rs *repoSession) {
	rs.update(func(st *RepoState) { st.Fetching = true })
	err := rs.repo.Fetch(rs.ctx)
	if rs.ctx.Err() != nil {
		return
	}
	remote, rerr := rs.repo.RemoteStatus(rs.ctx)
	now := s.d.Now().UnixMilli()
	rs.update(func(st *RepoState) {
		st.Fetching = false
		if err != nil {
			st.FetchError = err.Error()
		} else {
			st.FetchError, st.LastFetch = "", now
		}
		setRemote(st, remote, rerr)
	})
	if err != nil {
		s.d.Logger.Warn("fetch failed", "repo", rs.owner+"/"+rs.name, "error", err)
	}
}

func setRemote(st *RepoState, remote gitx.RemoteStatus, err error) {
	st.Remote, st.Branch, st.StatusError = remote, remote.Branch, ""
	if err != nil {
		st.StatusError = err.Error()
		if errors.Is(err, gitx.ErrDetached) {
			st.StatusError = "The clone is not on a branch (detached HEAD). Choose a branch."
		}
	}
}

// refresh re-reads the branch, the remote status and the project settings,
// and selects preferProject if it exists (else keeps the selection, else
// the first project). Called with rs.op held.
func (s *Session) refresh(rs *repoSession, preferProject string) RepoState {
	remote, rerr := rs.repo.RemoteStatus(rs.ctx)
	cfg := loadConfigState(rs.dir)
	st := rs.update(func(st *RepoState) {
		setRemote(st, remote, rerr)
		st.Config = cfg
		st.ProjectID = pickProject(cfg, preferProject, st.ProjectID)
	})
	// The branch, the working tree or the config may have changed: the
	// editor reads the project again.
	s.invalidateEditor(rs)
	return st
}

func pickProject(cfg ConfigState, prefer ...string) string {
	for _, id := range prefer {
		for _, p := range cfg.Projects {
			if id != "" && p.ID == id {
				return id
			}
		}
	}
	if len(cfg.Projects) > 0 {
		return cfg.Projects[0].ID
	}
	return ""
}

// loadConfigState reads .openapplocalizer.json from the working tree.
func loadConfigState(dir string) ConfigState {
	st := ConfigState{Projects: []ProjectInfo{}, Problems: []project.Problem{}}
	c, err := project.Load(dir)
	switch {
	case errors.Is(err, project.ErrNoConfig):
		st.Status = ConfigMissing
		return st
	case err != nil:
		st.Status, st.Error = ConfigUnreadable, err.Error()
		return st
	}
	st.Status = ConfigOK
	for _, p := range c.Projects {
		st.Projects = append(st.Projects, projectInfo(dir, p))
	}
	st.Problems = append(st.Problems, project.Problems(c)...)
	return st
}

func projectInfo(dir string, p project.Project) ProjectInfo {
	return ProjectInfo{
		ID: p.ID, Name: p.Name, Path: p.Path, Layout: p.Layout,
		Primary: p.Primary, PrimaryName: i18n.EnglishName(p.Primary),
		LiteralDots: p.KeySeparator.Literal,
		Broken:      project.Broken(dir, p),
	}
}

// fetchLoop fetches every FetchInterval until the repository closes.
func (s *Session) fetchLoop(rs *repoSession) {
	defer close(rs.loopDone)
	for {
		select {
		case <-rs.ctx.Done():
			return
		case <-s.d.After(FetchInterval):
		}
		rs.op.Lock()
		if rs.ctx.Err() == nil {
			s.fetch(rs)
		}
		rs.op.Unlock()
	}
}

// Retry opens the current repository again, after a failed clone.
func (s *Session) Retry() (RepoState, error) {
	rs, err := s.current()
	if err != nil {
		return RepoState{}, err
	}
	return s.Open(rs.owner, rs.name)
}

// CancelClone stops a clone in progress; nothing of it is left on disk.
func (s *Session) CancelClone() {
	s.mu.Lock()
	rs := s.cur
	s.mu.Unlock()
	if rs != nil && rs.snapshot().Phase == PhaseCloning {
		rs.cancel()
	}
}

// Close closes the open repository, if any, and waits for its fetch loop
// to stop.
func (s *Session) Close() {
	s.mu.Lock()
	rs := s.cur
	s.cur = nil
	s.mu.Unlock()
	if rs == nil {
		return
	}
	rs.cancel()
	<-rs.loopDone
	rs.aiWG.Wait()
	rs.stopEditor()
}

// closeIf closes the open repository when it is owner/name.
func (s *Session) closeIf(owner, name string) {
	s.mu.Lock()
	rs := s.cur
	s.mu.Unlock()
	if rs != nil && config.SameRepo(rs.owner, rs.name, owner, name) {
		s.Close()
	}
}

// State returns the open repository's state.
func (s *Session) State() (RepoState, error) {
	rs, err := s.current()
	if err != nil {
		return RepoState{}, err
	}
	return rs.snapshot(), nil
}

// withRepo runs fn with the open, ready repository's git lock held.
func (s *Session) withRepo(fn func(rs *repoSession) error) error {
	rs, err := s.current()
	if err != nil {
		return err
	}
	if p := rs.snapshot().Phase; p != PhaseReady {
		return fmt.Errorf("%s/%s is not ready (%s)", rs.owner, rs.name, p)
	}
	rs.op.Lock()
	defer rs.op.Unlock()
	return fn(rs)
}

// FetchNow fetches the open repository (SPEC §7.1).
func (s *Session) FetchNow() (RepoState, error) {
	var st RepoState
	err := s.withRepo(func(rs *repoSession) error {
		s.fetch(rs)
		st = rs.snapshot()
		return nil
	})
	return st, err
}

// OpenFolder shows the clone in the file manager (SPEC §6.4).
func (s *Session) OpenFolder() error {
	rs, err := s.current()
	if err != nil {
		return err
	}
	ctx, cancel := s.app.call(10 * time.Second)
	defer cancel()
	return openFolder(ctx, rs.dir)
}
