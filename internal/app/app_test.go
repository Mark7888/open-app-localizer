package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Mark7888/open-app-localizer/internal/config"
	"github.com/Mark7888/open-app-localizer/internal/tools"
)

// fakeRuntime records what the services ask of Wails.
type fakeRuntime struct {
	mu     sync.Mutex
	events []string
	opened []string
	// editor, when set, receives every EditorChange sent.
	editor chan EditorChange
}

func (f *fakeRuntime) Emit(name string, data ...any) {
	f.mu.Lock()
	f.events = append(f.events, name)
	ch := f.editor
	f.mu.Unlock()
	if c, ok := firstArg(data).(EditorChange); ok && ch != nil {
		select {
		case ch <- c:
		default: // A test that stopped listening must not block the app.
		}
	}
}

// Events returns the names of the events sent so far. Events also come
// from the watcher's goroutine, so tests read them through the lock.
func (f *fakeRuntime) Events() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.events)
}

func firstArg(data []any) any {
	if len(data) == 0 {
		return nil
	}
	return data[0]
}

func (f *fakeRuntime) OpenURL(url string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.opened = append(f.opened, url)
}

func (f *fakeRuntime) Quit() {}

// fakeRunner answers gh and git from a table keyed by the command line.
type fakeRunner map[string]string

func (f fakeRunner) Run(_ context.Context, cmd tools.Cmd) (tools.Result, error) {
	out, ok := f[cmd.String()]
	if !ok {
		return tools.Result{}, &tools.ExitError{Cmd: cmd.String(), Code: 1, Stderr: "gh: Not Found (HTTP 404)"}
	}
	return tools.Result{Stdout: []byte(out)}, nil
}

func newTestApp(t *testing.T, runner fakeRunner) (*App, *fakeRuntime, config.Paths) {
	t.Helper()
	paths := config.Paths{Root: t.TempDir()}
	rt := &fakeRuntime{}
	a, err := New(Deps{
		Paths:   paths,
		Runner:  runner,
		Runtime: rt,
		Logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
		Now:     func() time.Time { return time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC) },
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Shutdown)
	return a, rt, paths
}

func TestAddAndRemoveRepo(t *testing.T) {
	t.Parallel()
	a, _, paths := newTestApp(t, fakeRunner{
		"gh api /repos/mark7888/APP": `{"name":"app","full_name":"Mark7888/app","owner":{"login":"Mark7888","type":"User"}}`,
	})
	r, err := a.Repos.Add("https://github.com/mark7888/APP.git")
	if err != nil {
		t.Fatal(err)
	}
	if r.FullName() != "Mark7888/app" {
		t.Errorf("added %s, want GitHub's spelling Mark7888/app", r.FullName())
	}
	if _, err := a.Repos.Add("mark7888/APP"); !errors.Is(err, config.ErrRepoExists) {
		t.Errorf("adding twice: err = %v, want ErrRepoExists", err)
	}
	if _, err := a.Repos.Add("o/missing"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("missing repository: err = %v", err)
	}
	if _, err := a.Repos.Add("not a repo"); err == nil {
		t.Error("garbage input was accepted")
	}
	list, err := a.Repos.ListAdded()
	if err != nil || len(list) != 1 {
		t.Fatalf("ListAdded = %+v, %v", list, err)
	}

	state, _ := paths.State("Mark7888", "app")
	if err := os.MkdirAll(state, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := a.Repos.Remove("Mark7888", "app"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(state); !os.IsNotExist(err) {
		t.Errorf("the state folder survived removal: %v", err)
	}
	if list, _ := a.Repos.ListAdded(); len(list) != 0 {
		t.Errorf("after removal: %+v", list)
	}
}

func TestRemoveDeletesTheClone(t *testing.T) {
	t.Parallel()
	a, _, paths := newTestApp(t, fakeRunner{
		"gh api /repos/o/r": `{"name":"r","full_name":"o/r","owner":{"login":"o","type":"User"}}`,
	})
	if _, err := a.Repos.Add("o/r"); err != nil {
		t.Fatal(err)
	}
	clone, _ := paths.Clone("o", "r")
	// A folder that is not a git clone: nothing to list, but it is deleted.
	if err := os.MkdirAll(filepath.Join(clone, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	info, err := a.Repos.RemovalInfo("o", "r")
	if err != nil || !info.HasClone || info.ClonePath != clone || !info.Loss.Empty() {
		t.Fatalf("RemovalInfo = %+v, %v", info, err)
	}
	if err := a.Repos.Remove("o", "r"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(clone); !os.IsNotExist(err) {
		t.Errorf("the clone survived removal: %v", err)
	}
}

func TestSettingsSave(t *testing.T) {
	t.Parallel()
	a, rt, _ := newTestApp(t, fakeRunner{})
	st := a.Settings.Get()
	if st.Problem != "" || !reflect.DeepEqual(st.Settings, config.DefaultSettings()) {
		t.Fatalf("fresh settings: %+v", st)
	}
	next := st.Settings
	next.Theme, next.UpdateChannel, next.FirstRunDone = config.ThemeDark, config.ChannelBeta, true
	saved, err := a.Settings.Save(next)
	if err != nil {
		t.Fatal(err)
	}
	if got := a.Settings.Get().Settings; !reflect.DeepEqual(got, saved) {
		t.Errorf("read back %+v, want %+v", got, saved)
	}
	if v := a.Updates.Status(); v.Channel != config.ChannelBeta {
		t.Errorf("the updater's channel is %q, want beta", v.Channel)
	}
	if ev := rt.Events(); len(ev) == 0 || ev[len(ev)-1] != EventUpdateChanged {
		t.Errorf("events = %v, want an %s after the channel changed", ev, EventUpdateChanged)
	}
}

func TestSettingsResolvesTheNightlyCommitThroughGh(t *testing.T) {
	t.Parallel()
	// gh auth token fails, so the commit cannot be looked up and nothing is
	// saved.
	a, _, paths := newTestApp(t, fakeRunner{})
	_, err := a.Settings.Save(config.Settings{UpdateChannel: config.ChannelNightly, NightlyCommit: "0123456"})
	if err == nil {
		t.Fatal("an unresolvable Nightly commit was saved")
	}
	if _, statErr := os.Stat(paths.Settings()); !os.IsNotExist(statErr) {
		t.Error("settings.json was written although the save failed")
	}
}

func TestOpenURLOnlyOpensHTTPS(t *testing.T) {
	t.Parallel()
	a, rt, _ := newTestApp(t, fakeRunner{})
	if err := a.System.OpenURL(DocsURL); err != nil {
		t.Error(err)
	}
	for _, bad := range []string{"file:///etc/passwd", "javascript:alert(1)", "http://example.com"} {
		if err := a.System.OpenURL(bad); err == nil {
			t.Errorf("OpenURL(%q) succeeded", bad)
		}
	}
	if fmt.Sprint(rt.opened) != fmt.Sprint([]string{DocsURL}) {
		t.Errorf("opened %v", rt.opened)
	}
}

func TestCheckDependencies(t *testing.T) {
	t.Parallel()
	a, _, _ := newTestApp(t, fakeRunner{
		"git --version":                        "git version 2.43.0",
		"gh --version":                         "gh version 2.89.0 (2026-03-26)",
		"gh auth status --hostname github.com": "",
	})
	if rep := a.System.CheckDependencies(); !rep.OK {
		t.Errorf("report = %+v, want OK", rep)
	}
}
