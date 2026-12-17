package config

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/zalando/go-keyring"
)

func TestDirName(t *testing.T) {
	t.Parallel()
	for goos, want := range map[string]string{
		"darwin": "Open App Localizer", "windows": "Open App Localizer", "linux": "open-app-localizer",
	} {
		if got := DirName(goos); got != want {
			t.Errorf("DirName(%s) = %q, want %q", goos, got, want)
		}
	}
}

func TestEscapeBranch(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ in, want string }{
		{"master", "master"},
		{"feature/new-ui", "feature%2Fnew-ui"},
		{"..", "%2E%2E"},
		{"a.b", "a%2Eb"},
		{"fix_x", "fix_x"},
		{`we"ird:name`, "we%22ird%3Aname"},
	} {
		if got := EscapeBranch(tc.in); got != tc.want {
			t.Errorf("EscapeBranch(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	if EscapeBranch("a/b") == EscapeBranch("a%2Fb") {
		t.Error("two different branches escape to one segment")
	}
}

func TestPaths(t *testing.T) {
	t.Parallel()
	p := Paths{Root: filepath.FromSlash("/app")}
	got, err := p.Clone("Mark7888", "open-app-localizer")
	if want := filepath.FromSlash("/app/repos/Mark7888/open-app-localizer"); err != nil || got != want {
		t.Errorf("Clone = %q, %v; want %q", got, err, want)
	}
	got, err = p.Session("o", "r", "feat/x", "7f3c")
	if want := filepath.FromSlash("/app/state/o/r/session/feat%2Fx/7f3c.json"); err != nil || got != want {
		t.Errorf("Session = %q, %v; want %q", got, err, want)
	}
	for _, tc := range []struct{ owner, name string }{
		{"..", "r"}, {"o", ".."}, {"o/x", "r"}, {"o", "r/../../x"}, {"", "r"}, {"-o", "r"},
	} {
		if _, err := p.Clone(tc.owner, tc.name); !errors.Is(err, ErrInvalidRepoName) {
			t.Errorf("Clone(%q, %q): err = %v, want ErrInvalidRepoName", tc.owner, tc.name, err)
		}
	}
	if _, err := p.Session("o", "r", "main", "../x"); err == nil {
		t.Error("Session accepted a project ID with a path in it")
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "settings.json")

	s, err := LoadSettings(path)
	if err != nil || !reflect.DeepEqual(s, DefaultSettings()) {
		t.Fatalf("missing file: got %+v, %v; want defaults", s, err)
	}

	s.Theme, s.UpdateChannel, s.FirstRunDone = ThemeDark, ChannelBeta, true
	if err := SaveSettings(path, s); err != nil {
		t.Fatal(err)
	}
	got, err := LoadSettings(path)
	if err != nil || !reflect.DeepEqual(got, s) {
		t.Errorf("round trip: got %+v, %v; want %+v", got, err, s)
	}
}

func TestSettingsNormalizeAndInvalid(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	odd := filepath.Join(dir, "odd.json")
	if err := os.WriteFile(odd, []byte(`{"theme":"purple","updateChannel":"weekly","firstRunDone":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := LoadSettings(odd)
	if err != nil || s.Theme != ThemeSystem || s.UpdateChannel != ChannelStable || !s.FirstRunDone {
		t.Errorf("unknown values: got %+v, %v; want them reset and the rest kept", s, err)
	}

	broken := filepath.Join(dir, "broken.json")
	if err := os.WriteFile(broken, []byte(`{`), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err = LoadSettings(broken)
	if err == nil || !reflect.DeepEqual(s, DefaultSettings()) {
		t.Errorf("broken file: got %+v, %v; want defaults and an error", s, err)
	}
	if b, _ := os.ReadFile(broken); string(b) != "{" {
		t.Error("a broken settings file was overwritten on load")
	}
}

func TestRepoList(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "repos.json")
	l, err := LoadRepos(path)
	if err != nil || len(l.Repos) != 0 {
		t.Fatalf("missing file: got %+v, %v", l, err)
	}
	added := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	l, err = l.Add(Repo{Owner: "Mark7888", Name: "app", AddedAt: added})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Add(Repo{Owner: "mark7888", Name: "APP"}); !errors.Is(err, ErrRepoExists) {
		t.Errorf("duplicate add (other case): err = %v, want ErrRepoExists", err)
	}
	if _, err := l.Add(Repo{Owner: "o", Name: ".."}); !errors.Is(err, ErrInvalidRepoName) {
		t.Errorf("bad name: err = %v, want ErrInvalidRepoName", err)
	}
	if err := SaveRepos(path, l); err != nil {
		t.Fatal(err)
	}
	l, err = LoadRepos(path)
	if err != nil || len(l.Repos) != 1 || !l.Repos[0].AddedAt.Equal(added) {
		t.Fatalf("round trip: got %+v, %v", l, err)
	}
	if r, ok := l.Find("MARK7888", "app"); !ok || r.FullName() != "Mark7888/app" {
		t.Errorf("Find = %+v, %v", r, ok)
	}
	before := l
	l, err = l.Update("mark7888", "APP", func(r *Repo) { r.LastBranch = "main" })
	if err != nil || l.Repos[0].LastBranch != "main" || before.Repos[0].LastBranch != "" {
		t.Errorf("Update: got %+v, %v (the original list must not change)", l, err)
	}
	if _, err := l.Update("o", "r", func(*Repo) {}); !errors.Is(err, ErrRepoNotAdded) {
		t.Errorf("Update missing: err = %v, want ErrRepoNotAdded", err)
	}
	l, err = l.Remove("mark7888", "app")
	if err != nil || len(l.Repos) != 0 {
		t.Errorf("Remove: got %+v, %v", l, err)
	}
	if _, err := l.Remove("o", "r"); !errors.Is(err, ErrRepoNotAdded) {
		t.Errorf("Remove missing: err = %v, want ErrRepoNotAdded", err)
	}
}

// The keychain tests swap the keyring library's global provider for a mock,
// so they do not run in parallel.
func TestKeychain(t *testing.T) {
	keyring.MockInit()
	k := OSKeychain{}
	if _, err := OpenRouterKey(k); !errors.Is(err, ErrSecretNotFound) {
		t.Errorf("empty: err = %v, want ErrSecretNotFound", err)
	}
	if err := SetOpenRouterKey(k, "sk-or-test"); err != nil {
		t.Fatal(err)
	}
	if got, err := OpenRouterKey(k); err != nil || got != "sk-or-test" {
		t.Errorf("OpenRouterKey = %q, %v", got, err)
	}
	if err := DeleteOpenRouterKey(k); err != nil {
		t.Fatal(err)
	}
	if err := DeleteOpenRouterKey(k); err != nil {
		t.Errorf("deleting twice: %v", err)
	}

	keyring.MockInitWithError(errors.New("no secret service"))
	t.Cleanup(keyring.MockInit)
	if err := SetOpenRouterKey(k, "x"); !errors.Is(err, ErrKeychainUnavailable) {
		t.Errorf("broken keychain: err = %v, want ErrKeychainUnavailable", err)
	}
}
