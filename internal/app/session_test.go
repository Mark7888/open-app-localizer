package app

// These tests drive the session against real git on temporary local
// repositories: the clone comes from a bare repository in t.TempDir()
// instead of GitHub (Deps.CloneURL). They are skipped where git is not
// installed. gitx's unit tests cover command construction and parsing with
// a fake runner; these check that the pieces work together.

import (
	"errors"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Mark7888/open-app-localizer/internal/config"
	"github.com/Mark7888/open-app-localizer/internal/gitx"
	"github.com/Mark7888/open-app-localizer/internal/project"
	"github.com/Mark7888/open-app-localizer/internal/tools"
)

// TestMain keeps the machine's git config away from every git process in
// these tests, the app's own included (they inherit the environment). The
// Windows CI runners set core.autocrlf=true system-wide, which would turn
// checked-out files into CRLF and make the helper commands, which saw a
// different config, commit them as changed.
func TestMain(m *testing.M) {
	for k, v := range map[string]string{
		"GIT_CONFIG_NOSYSTEM": "1",
		"GIT_CONFIG_GLOBAL":   os.DevNull,
		"GIT_CONFIG_COUNT":    "1",
		"GIT_CONFIG_KEY_0":    "core.autocrlf",
		"GIT_CONFIG_VALUE_0":  "false",
	} {
		if err := os.Setenv(k, v); err != nil {
			panic(err)
		}
	}
	os.Exit(m.Run())
}

// gitEnv gives the helper commands an identity.
var gitEnv = []string{
	"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com",
	"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com",
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	c := exec.Command("git", append([]string{"-c", "commit.gpgsign=false", "-c", "init.defaultBranch=main"}, args...)...)
	c.Dir = dir
	c.Env = append(os.Environ(), gitEnv...)
	out, err := c.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// remote is a bare "GitHub" repository and a working copy of it that plays
// another contributor.
type remote struct {
	bare, other string
}

func newRemote(t *testing.T) remote {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	root := t.TempDir()
	r := remote{bare: filepath.Join(root, "remote.git"), other: filepath.Join(root, "other")}
	git(t, root, "init", "--bare", r.bare)
	git(t, root, "clone", r.bare, r.other)
	git(t, r.other, "checkout", "-b", "main")
	writeFile(t, filepath.Join(r.other, "web", "locales", "en", "common.json"), `{"title":"Hi"}`+"\n")
	writeFile(t, filepath.Join(r.other, "web", "locales", "de", "common.json"), `{"title":"Hallo"}`+"\n")
	writeFile(t, filepath.Join(r.other, "README.md"), "readme\n")
	git(t, r.other, "add", ".")
	git(t, r.other, "commit", "-m", "first")
	git(t, r.other, "push", "-u", "origin", "main")
	git(t, r.other, "push", "origin", "main:feature")
	git(t, r.bare, "symbolic-ref", "HEAD", "refs/heads/main")
	return r
}

// commit makes a commit in the other working copy and pushes it.
func (r remote) commit(t *testing.T, file, content string) {
	t.Helper()
	writeFile(t, filepath.Join(r.other, file), content)
	git(t, r.other, "add", ".")
	git(t, r.other, "commit", "-m", "change "+file)
	git(t, r.other, "push")
}

// gitApp is an App on real git whose fetch loop ticks only when told to.
func gitApp(t *testing.T, r remote) (*App, *fakeRuntime, config.Paths, chan time.Time) {
	t.Helper()
	paths := config.Paths{Root: t.TempDir()}
	rt := &fakeRuntime{}
	tick := make(chan time.Time)
	a, err := New(Deps{
		Paths:   paths,
		Runner:  tools.ExecRunner{},
		Runtime: rt,
		Logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
		Now:     func() time.Time { return time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC) },
		After:   func(time.Duration) <-chan time.Time { return tick },
		WatchAfter: func(time.Duration) <-chan time.Time {
			c := make(chan time.Time, 1)
			c <- time.Time{}
			return c
		},
		CloneURL: func(string, string) string { return r.bare },
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Shutdown)
	l := config.RepoList{Repos: []config.Repo{{Owner: "o", Name: "r"}}}
	if err := config.SaveRepos(paths.Repos(), l); err != nil {
		t.Fatal(err)
	}
	return a, rt, paths, tick
}

func openRepo(t *testing.T, a *App) RepoState {
	t.Helper()
	st, err := a.Session.Open("o", "r")
	if err != nil {
		t.Fatal(err)
	}
	if st.Phase != PhaseReady {
		t.Fatalf("phase = %s (%s), want ready", st.Phase, st.Error)
	}
	// Committing in the clone needs an identity of its own.
	git(t, st.ClonePath, "config", "user.name", "Me")
	git(t, st.ClonePath, "config", "user.email", "me@example.com")
	git(t, st.ClonePath, "config", "commit.gpgsign", "false")
	return st
}

func TestOpenClonesFetchesAndFindsNoConfig(t *testing.T) {
	t.Parallel()
	r := newRemote(t)
	a, rt, paths, _ := gitApp(t, r)
	st := openRepo(t, a)
	clone, _ := paths.Clone("o", "r")
	if st.ClonePath != clone || st.Branch != "main" || !st.Remote.HasUpstream || st.LastFetch == 0 {
		t.Errorf("state = %+v", st)
	}
	if st.Config.Status != ConfigMissing || st.ProjectID != "" {
		t.Errorf("config = %+v, want missing", st.Config)
	}
	if !slices.Contains(rt.Events(), EventRepoChanged) {
		t.Errorf("no %s event", EventRepoChanged)
	}
	l, _ := config.LoadRepos(paths.Repos())
	if l.Repos[0].LastBranch != "main" {
		t.Errorf("remembered branch = %q, want main", l.Repos[0].LastBranch)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(clone), ".r.cloning")); !os.IsNotExist(err) {
		t.Error("the temporary clone folder is left behind")
	}
}

func TestOpenRestoresTheRememberedBranch(t *testing.T) {
	t.Parallel()
	r := newRemote(t)
	a, _, paths, _ := gitApp(t, r)
	l := config.RepoList{Repos: []config.Repo{{Owner: "o", Name: "r", LastBranch: "feature"}}}
	if err := config.SaveRepos(paths.Repos(), l); err != nil {
		t.Fatal(err)
	}
	if st := openRepo(t, a); st.Branch != "feature" || st.Remote.Upstream != "origin/feature" {
		t.Errorf("branch = %q, upstream %q; want feature tracking origin/feature", st.Branch, st.Remote.Upstream)
	}
}

func TestOpenWithChangesStaysOnTheCurrentBranch(t *testing.T) {
	t.Parallel()
	r := newRemote(t)
	a, _, paths, _ := gitApp(t, r)
	st := openRepo(t, a)
	writeFile(t, filepath.Join(st.ClonePath, "README.md"), "edited\n")
	a.Session.Close()
	l := config.RepoList{Repos: []config.Repo{{Owner: "o", Name: "r", LastBranch: "feature"}}}
	if err := config.SaveRepos(paths.Repos(), l); err != nil {
		t.Fatal(err)
	}

	if st := openRepo(t, a); st.Branch != "main" {
		t.Errorf("branch = %q, want main: the changes keep the checkout from running", st.Branch)
	}
	if b, _ := os.ReadFile(filepath.Join(st.ClonePath, "README.md")); string(b) != "edited\n" {
		t.Errorf("README = %q, want the local change kept", b)
	}
	l, _ = config.LoadRepos(paths.Repos())
	if l.Repos[0].LastBranch != "main" {
		t.Errorf("remembered branch = %q, want main", l.Repos[0].LastBranch)
	}
}

func TestCloneFailureAndRetry(t *testing.T) {
	t.Parallel()
	r := newRemote(t)
	a, _, paths, _ := gitApp(t, r)
	a.Session.d.CloneURL = func(string, string) string { return filepath.Join(t.TempDir(), "missing.git") }
	st, err := a.Session.Open("o", "r")
	if err != nil {
		t.Fatal(err)
	}
	if st.Phase != PhaseCloneFailed || st.Error == "" {
		t.Fatalf("state = %+v, want clone_failed with a message", st)
	}
	clone, _ := paths.Clone("o", "r")
	if _, err := os.Stat(clone); !os.IsNotExist(err) {
		t.Error("a failed clone left a folder behind")
	}
	if _, err := a.Session.FetchNow(); err == nil {
		t.Error("FetchNow on a repository that failed to clone did not fail")
	}
	a.Session.d.CloneURL = func(string, string) string { return r.bare }
	if st, err := a.Session.Retry(); err != nil || st.Phase != PhaseReady {
		t.Errorf("Retry = %s (%s), %v; want ready", st.Phase, st.Error, err)
	}
}

func TestFetchLoopAndPull(t *testing.T) {
	t.Parallel()
	r := newRemote(t)
	a, _, _, tick := gitApp(t, r)
	openRepo(t, a)
	r.commit(t, "README.md", "changed upstream\n")

	tick <- time.Time{} // the fetch loop runs one fetch
	tick <- time.Time{} // and is waiting again, so the first one finished
	st, _ := a.Session.State()
	if st.Remote.Behind != 1 {
		t.Fatalf("behind = %d after the periodic fetch, want 1", st.Remote.Behind)
	}
	res, err := a.Session.Pull()
	if err != nil || res.Conflict || res.State.Remote.Behind != 0 {
		t.Errorf("Pull = %+v, %v", res, err)
	}
}

func TestPullConflictThenForcePull(t *testing.T) {
	t.Parallel()
	r := newRemote(t)
	a, _, _, _ := gitApp(t, r)
	st := openRepo(t, a)
	r.commit(t, "README.md", "theirs\n")
	writeFile(t, filepath.Join(st.ClonePath, "README.md"), "mine\n")
	git(t, st.ClonePath, "commit", "-am", "my readme")
	writeFile(t, filepath.Join(st.ClonePath, "notes.txt"), "untracked\n")
	if _, err := a.Session.FetchNow(); err != nil {
		t.Fatal(err)
	}

	res, err := a.Session.Pull()
	if err != nil || !res.Conflict || res.Message == "" {
		t.Fatalf("Pull = %+v, %v; want a conflict", res, err)
	}
	if res.State.Remote.Ahead != 1 || res.State.Remote.Behind != 1 {
		t.Errorf("after the undone pull: ahead %d behind %d, want 1 and 1", res.State.Remote.Ahead, res.State.Remote.Behind)
	}
	loss, err := a.Session.ForcePullLoss()
	if err != nil || len(loss.Commits) != 1 || loss.Commits[0].Subject != "my readme" || len(loss.Changes) != 1 || loss.Changes[0].Path != "notes.txt" {
		t.Fatalf("ForcePullLoss = %+v, %v", loss, err)
	}
	st, err = a.Session.ForcePull()
	if err != nil || st.Remote.Ahead != 0 || st.Remote.Behind != 0 {
		t.Errorf("ForcePull = %+v, %v", st.Remote, err)
	}
	if b, _ := os.ReadFile(filepath.Join(st.ClonePath, "README.md")); string(b) != "theirs\n" {
		t.Errorf("README after force pull = %q", b)
	}
}

func TestSwitchBranchWithChanges(t *testing.T) {
	t.Parallel()
	r := newRemote(t)
	a, _, paths, _ := gitApp(t, r)
	st := openRepo(t, a)
	writeFile(t, filepath.Join(st.ClonePath, "README.md"), "edited\n")

	res, err := a.Session.SwitchBranch("feature", false)
	if err != nil || res.Switched || len(res.Changes) != 1 || res.Changes[0].Path != "README.md" {
		t.Fatalf("unconfirmed switch = %+v, %v; want the change listed", res, err)
	}
	res, err = a.Session.SwitchBranch("feature", true)
	if err != nil || !res.Switched || res.State.Branch != "feature" {
		t.Fatalf("confirmed switch = %+v, %v", res, err)
	}
	if b, _ := os.ReadFile(filepath.Join(st.ClonePath, "README.md")); string(b) != "readme\n" {
		t.Errorf("README after the switch = %q, want the committed one", b)
	}
	l, _ := config.LoadRepos(paths.Repos())
	if l.Repos[0].LastBranch != "feature" {
		t.Errorf("remembered branch = %q, want feature", l.Repos[0].LastBranch)
	}
}

func TestCreateBranchAndPush(t *testing.T) {
	t.Parallel()
	r := newRemote(t)
	a, _, _, _ := gitApp(t, r)
	openRepo(t, a)
	st, err := a.Session.CreateBranch("i18n/update")
	if err != nil || st.Branch != "i18n/update" || st.Remote.HasUpstream {
		t.Fatalf("CreateBranch = %+v, %v; want a new unpublished branch", st.Remote, err)
	}
	if _, err := a.Session.CreateBranch("main"); err == nil {
		t.Error("creating an existing branch did not fail")
	}
	writeFile(t, filepath.Join(st.ClonePath, "x.txt"), "x\n")
	git(t, st.ClonePath, "add", ".")
	git(t, st.ClonePath, "commit", "-m", "add x")
	commits, err := a.Session.Unpushed()
	if err != nil || len(commits) != 1 || commits[0].Subject != "add x" || !slices.Equal(commits[0].Files, []string{"x.txt"}) {
		t.Fatalf("Unpushed = %+v, %v", commits, err)
	}
	res, err := a.Session.Push()
	if err != nil || res.Rejected || !res.State.Remote.HasUpstream || res.State.Remote.Ahead != 0 {
		t.Fatalf("Push = %+v, %v", res, err)
	}
	if got := git(t, r.bare, "branch", "--list", "i18n/update"); !strings.Contains(got, "i18n/update") {
		t.Errorf("the branch did not reach the remote: %q", got)
	}
	branches, err := a.Session.Branches()
	if err != nil {
		t.Fatal(err)
	}
	if i := slices.IndexFunc(branches, func(b gitx.Branch) bool { return b.Name == "i18n/update" }); i < 0 || !branches[i].Current || !branches[i].Remote {
		t.Errorf("branches = %+v", branches)
	}
}

func TestPushRejectedFetches(t *testing.T) {
	t.Parallel()
	r := newRemote(t)
	a, _, _, _ := gitApp(t, r)
	st := openRepo(t, a)
	r.commit(t, "README.md", "theirs\n")
	writeFile(t, filepath.Join(st.ClonePath, "mine.txt"), "mine\n")
	git(t, st.ClonePath, "add", ".")
	git(t, st.ClonePath, "commit", "-m", "mine")
	res, err := a.Session.Push()
	if err != nil || !res.Rejected || res.State.Remote.Behind != 1 {
		t.Errorf("Push = %+v, %v; want rejected and behind by 1 after the automatic fetch", res, err)
	}
}

func TestProjectsSetup(t *testing.T) {
	t.Parallel()
	r := newRemote(t)
	a, _, paths, _ := gitApp(t, r)
	st := openRepo(t, a)

	sugg, err := a.Session.Suggestions()
	if err != nil || len(sugg) != 1 || sugg[0].Path != "web/locales" || sugg[0].Layout != project.LayoutNamespaced || sugg[0].SuggestedName != "web" {
		t.Fatalf("Suggestions = %+v, %v", sugg, err)
	}
	dirs, err := a.Session.FolderChildren("")
	if err != nil || len(dirs) != 1 || dirs[0].Path != "web" {
		t.Fatalf("FolderChildren = %+v, %v", dirs, err)
	}
	st, err = a.Session.AddProjects([]project.Input{{Path: "web/locales", Layout: project.LayoutNamespaced, Primary: "en"}})
	if err != nil {
		t.Fatal(err)
	}
	if st.Config.Status != ConfigOK || len(st.Config.Projects) != 1 || st.ProjectID != st.Config.Projects[0].ID {
		t.Fatalf("after adding: %+v, selected %q", st.Config, st.ProjectID)
	}
	p := st.Config.Projects[0]
	if p.Name != "web" || p.PrimaryName != "English" || p.Broken {
		t.Errorf("project = %+v", p)
	}
	if _, err := os.Stat(filepath.Join(st.ClonePath, project.FileName)); err != nil {
		t.Errorf("the config file is not in the working tree: %v", err)
	}
	l, _ := config.LoadRepos(paths.Repos())
	if l.Repos[0].LastProject != p.ID {
		t.Errorf("remembered project = %q, want %q", l.Repos[0].LastProject, p.ID)
	}
	if _, err := a.Session.AddProjects([]project.Input{{Path: "web/locales/de", Layout: project.LayoutFlat, Primary: "en"}}); !errors.Is(err, project.ErrInvalid) {
		t.Errorf("adding a nested project: err = %v, want ErrInvalid", err)
	}
	langs, err := a.Session.ProjectLanguages(p.ID)
	if err != nil || len(langs) != 2 {
		t.Errorf("ProjectLanguages = %+v, %v", langs, err)
	}

	// The language folders move in a commit, leaving only the snapshots
	// behind: the project is broken until relocated, and the snapshots
	// move along.
	writeFile(t, filepath.Join(st.ClonePath, "web", "locales", project.SnapshotDir, "en", "common.json"), "{}\n")
	for _, lang := range []string{"en", "de"} {
		dst := filepath.Join(st.ClonePath, "web", "i18n", lang)
		if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(filepath.Join(st.ClonePath, "web", "locales", lang), dst); err != nil {
			t.Fatal(err)
		}
	}
	st, _ = refreshForTest(a)
	if !st.Config.Projects[0].Broken {
		t.Fatalf("project = %+v, want broken", st.Config.Projects[0])
	}
	st, err = a.Session.RelocateProject(p.ID, "web/i18n")
	if err != nil {
		t.Fatal(err)
	}
	if got := st.Config.Projects[0]; got.Path != "web/i18n" || got.Broken || got.ID != p.ID {
		t.Errorf("relocated = %+v", got)
	}
	if _, err := os.Stat(filepath.Join(st.ClonePath, "web", "i18n", project.SnapshotDir, "en", "common.json")); err != nil {
		t.Errorf("the snapshots did not move: %v", err)
	}

	st, err = a.Session.UpdateProject(p.ID, project.Input{Name: "Website", Path: "web/i18n", Layout: project.LayoutNamespaced, Primary: "de", LiteralDots: true})
	if err != nil || st.Config.Projects[0].Name != "Website" || st.Config.Projects[0].Primary != "de" || !st.Config.Projects[0].LiteralDots {
		t.Fatalf("UpdateProject = %+v, %v", st.Config.Projects, err)
	}
	st, err = a.Session.RemoveProject(p.ID, true)
	if err != nil || len(st.Config.Projects) != 0 || st.ProjectID != "" {
		t.Fatalf("RemoveProject = %+v, %v", st.Config, err)
	}
	if _, err := os.Stat(filepath.Join(st.ClonePath, "web", "i18n", project.SnapshotDir)); !os.IsNotExist(err) {
		t.Error("the snapshot folder was not deleted")
	}
	if _, err := os.Stat(filepath.Join(st.ClonePath, "web", "i18n", "de", "common.json")); err != nil {
		t.Errorf("a language file was deleted with the project: %v", err)
	}
}

// refreshForTest re-reads the open repository as a branch switch would.
func refreshForTest(a *App) (RepoState, error) {
	var st RepoState
	err := a.Session.withRepo(func(rs *repoSession) error {
		st = a.Session.refresh(rs, "")
		return nil
	})
	return st, err
}

func TestUnreadableConfigIsNotOverwritten(t *testing.T) {
	t.Parallel()
	r := newRemote(t)
	r.commit(t, project.FileName, `{"version": 9}`)
	a, _, _, _ := gitApp(t, r)
	st := openRepo(t, a)
	if st.Config.Status != ConfigUnreadable || !strings.Contains(st.Config.Error, "version 9") {
		t.Fatalf("config = %+v, want unreadable", st.Config)
	}
	if _, err := a.Session.AddProjects([]project.Input{{Path: "web/locales", Layout: project.LayoutNamespaced, Primary: "en"}}); !errors.Is(err, project.ErrUnreadable) {
		t.Errorf("AddProjects: err = %v, want ErrUnreadable", err)
	}
}

func TestRemoveListsLossAndDeletesTheOpenClone(t *testing.T) {
	t.Parallel()
	r := newRemote(t)
	a, _, paths, _ := gitApp(t, r)
	st := openRepo(t, a)
	git(t, st.ClonePath, "checkout", "-b", "local-work")
	writeFile(t, filepath.Join(st.ClonePath, "y.txt"), "y\n")
	git(t, st.ClonePath, "add", ".")
	git(t, st.ClonePath, "commit", "-m", "unpushed work")
	git(t, st.ClonePath, "checkout", "main")
	writeFile(t, filepath.Join(st.ClonePath, "README.md"), "dirty\n")

	info, err := a.Repos.RemovalInfo("o", "r")
	if err != nil || !info.HasClone || len(info.Loss.Commits) != 1 || info.Loss.Commits[0].Subject != "unpushed work" || len(info.Loss.Changes) != 1 {
		t.Fatalf("RemovalInfo = %+v, %v", info, err)
	}
	if err := a.Repos.Remove("o", "r"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Session.State(); !errors.Is(err, ErrNoRepoOpen) {
		t.Errorf("the session is still open: %v", err)
	}
	if _, err := os.Stat(st.ClonePath); !os.IsNotExist(err) {
		t.Errorf("the clone survived: %v", err)
	}
	if l, _ := config.LoadRepos(paths.Repos()); len(l.Repos) != 0 {
		t.Errorf("repos.json still lists %+v", l.Repos)
	}
}
