package tools

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestParseVersions(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		parse func(string) (Version, error)
		out   string
		want  Version
		fails bool
	}{
		{"git linux", ParseGitVersion, "git version 2.43.0\n", Version{2, 43, 0}, false},
		{"git apple", ParseGitVersion, "git version 2.39.3 (Apple Git-146)\n", Version{2, 39, 3}, false},
		{"git windows", ParseGitVersion, "git version 2.45.1.windows.1\n", Version{2, 45, 1}, false},
		{"git two parts", ParseGitVersion, "git version 2.20\n", Version{2, 20, 0}, false},
		{"git garbage", ParseGitVersion, "hello", Version{}, true},
		{"gh", ParseGhVersion, "gh version 2.89.0 (2026-03-26)\nhttps://github.com/cli/cli/releases/tag/v2.89.0\n", Version{2, 89, 0}, false},
		{"gh garbage", ParseGhVersion, "", Version{}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := tc.parse(tc.out)
			if (err != nil) != tc.fails {
				t.Fatalf("err = %v, want failure %v", err, tc.fails)
			}
			if got != tc.want {
				t.Errorf("got = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestVersionAtLeast(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		v, minimum Version
		want       bool
	}{
		{Version{2, 48, 0}, MinGh, true},
		{Version{2, 47, 9}, MinGh, false},
		{Version{3, 0, 0}, MinGh, true},
		{Version{1, 99, 99}, MinGit, false},
		{Version{2, 20, 0}, MinGit, true},
		{Version{2, 19, 5}, MinGit, false},
		{Version{2, 48, 1}, MinGh, true},
	} {
		if got := tc.v.AtLeast(tc.minimum); got != tc.want {
			t.Errorf("%v.AtLeast(%v) = %v, want %v", tc.v, tc.minimum, got, tc.want)
		}
	}
}

func TestCheckDependencies(t *testing.T) {
	t.Parallel()
	notLoggedIn := &ExitError{Cmd: "gh auth status", Code: 1, Stderr: "You are not logged into any GitHub hosts."}
	for _, tc := range []struct {
		name    string
		answers map[string]fakeAnswer
		want    []DepStatus
		ok      bool
	}{
		{
			name: "all good",
			answers: map[string]fakeAnswer{
				"git --version":                        {stdout: "git version 2.43.0"},
				"gh --version":                         {stdout: "gh version 2.89.0 (2026-03-26)"},
				"gh auth status --hostname github.com": {},
			},
			want: []DepStatus{DepOK, DepOK, DepOK},
			ok:   true,
		},
		{
			name: "missing gh blocks the login check",
			answers: map[string]fakeAnswer{
				"git --version": {stdout: "git version 2.43.0"},
				"gh --version":  {err: ErrNotFound},
			},
			want: []DepStatus{DepOK, DepMissing, DepBlocked},
		},
		{
			name: "old versions",
			answers: map[string]fakeAnswer{
				"git --version": {stdout: "git version 2.19.0"},
				"gh --version":  {stdout: "gh version 2.30.0 (2023-05-01)"},
			},
			want: []DepStatus{DepTooOld, DepTooOld, DepBlocked},
		},
		{
			name: "not logged in",
			answers: map[string]fakeAnswer{
				"git --version":                        {stdout: "git version 2.43.0"},
				"gh --version":                         {stdout: "gh version 2.48.0 (2024-04-17)"},
				"gh auth status --hostname github.com": {err: notLoggedIn},
			},
			want: []DepStatus{DepOK, DepOK, DepNotLoggedIn},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rep := CheckDependencies(context.Background(), &fakeRunner{answers: tc.answers})
			if rep.OK != tc.ok {
				t.Errorf("OK = %v, want %v", rep.OK, tc.ok)
			}
			if len(rep.Items) != len(tc.want) {
				t.Fatalf("got %d items, want %d", len(rep.Items), len(tc.want))
			}
			for i, d := range rep.Items {
				if d.Status != tc.want[i] {
					t.Errorf("item %s: status = %v, want %v", d.ID, d.Status, tc.want[i])
				}
			}
		})
	}
}

func TestDependencyDetails(t *testing.T) {
	t.Parallel()
	rep := CheckDependencies(context.Background(), &fakeRunner{answers: map[string]fakeAnswer{
		"git --version":                        {stdout: "git version 2.19.0"},
		"gh --version":                         {stdout: "gh version 2.50.1 (2024-05-01)"},
		"gh auth status --hostname github.com": {err: &ExitError{Code: 1, Stderr: "token expired"}},
	}})
	if got, want := rep.Items[0].Version, "2.19.0"; got != want {
		t.Errorf("git version = %q, want %q", got, want)
	}
	if got, want := rep.Items[0].Minimum, "2.20.0"; got != want {
		t.Errorf("git minimum = %q, want %q", got, want)
	}
	if got, want := rep.Items[2].Detail, "token expired"; got != want {
		t.Errorf("auth detail = %q, want %q", got, want)
	}
}

func TestIsAuthError(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		stderr string
		want   bool
	}{
		{"fatal: Authentication failed for 'https://github.com/o/r.git/'", true},
		{"fatal: could not read Username for 'https://github.com': terminal prompts disabled", true},
		{"git@github.com: Permission denied (publickey).", true},
		{"remote: Repository not found.\nfatal: repository 'https://github.com/o/r.git/' not found", true},
		{"fatal: unable to access 'https://github.com/o/r.git/': Could not resolve host: github.com", false},
		{"error: failed to push some refs", false},
	} {
		if got := IsAuthError(tc.stderr); got != tc.want {
			t.Errorf("IsAuthError(%q) = %v, want %v", tc.stderr, got, tc.want)
		}
	}
}

func TestRunNetworkRetriesWithGh(t *testing.T) {
	t.Parallel()
	authFail := &ExitError{Code: 128, Stderr: "fatal: could not read Username for 'https://github.com': terminal prompts disabled"}
	for _, tc := range []struct {
		name      string
		answers   map[string]fakeAnswer
		wantCalls []string
		wantErr   bool
	}{
		{
			name:      "plain success",
			answers:   map[string]fakeAnswer{"git fetch --prune origin": {}},
			wantCalls: []string{"git fetch --prune origin"},
		},
		{
			name: "auth failure then gh",
			answers: map[string]fakeAnswer{
				"git fetch --prune origin": {err: authFail},
				"git -c credential.helper= -c credential.helper=!gh auth git-credential fetch --prune origin": {},
			},
			wantCalls: []string{
				"git fetch --prune origin",
				"git -c credential.helper= -c credential.helper=!gh auth git-credential fetch --prune origin",
			},
		},
		{
			name: "other failure is not retried",
			answers: map[string]fakeAnswer{
				"git fetch --prune origin": {err: &ExitError{Code: 128, Stderr: "Could not resolve host: github.com"}},
			},
			wantCalls: []string{"git fetch --prune origin"},
			wantErr:   true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := &fakeRunner{answers: tc.answers}
			_, err := NewGit(f).RunNetwork(context.Background(), "", 0, "fetch", "--prune", "origin")
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, want error %v", err, tc.wantErr)
			}
			if got, want := joined(f.commandLines()), joined(tc.wantCalls); got != want {
				t.Errorf("calls =\n%s\nwant\n%s", got, want)
			}
		})
	}
}

func TestGHToken(t *testing.T) {
	t.Parallel()
	f := &fakeRunner{answers: map[string]fakeAnswer{"gh auth token --hostname github.com": {stdout: "gho_abc\n"}}}
	got, err := NewGH(f).Token(context.Background())
	if err != nil || got != "gho_abc" {
		t.Errorf("Token() = %q, %v; want gho_abc", got, err)
	}
	// Asked twice, run twice: the token is never cached (SPEC §3.3).
	_, _ = NewGH(f).Token(context.Background())
	if n := len(f.commandLines()); n != 2 {
		t.Errorf("gh auth token ran %d times, want 2", n)
	}
}

func TestGHAPINotFound(t *testing.T) {
	t.Parallel()
	f := &fakeRunner{answers: map[string]fakeAnswer{
		"gh api repos/o/missing": {err: &ExitError{Code: 1, Stderr: "gh: Not Found (HTTP 404)"}},
	}}
	_, err := NewGH(f).API(context.Background(), "repos/o/missing")
	if !errors.Is(err, ErrHTTPNotFound) {
		t.Errorf("err = %v, want ErrHTTPNotFound", err)
	}
}

func TestScrub(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		in, want string
	}{
		{"token ghp_0123456789abcdefghijABCDEFGHIJ leaked", "token [REDACTED] leaked"},
		{"gho_0123456789abcdefghij0123", "[REDACTED]"},
		{"github_pat_11ABCDEFG0123456789_abcdefghijklmnopqrstuvwxyz", "[REDACTED]"},
		{"key sk-or-v1-0123456789abcdef", "key [REDACTED]"},
		{"fatal: unable to access 'https://user:s3cret@github.com/o/r.git/'", "fatal: unable to access 'https://[REDACTED]@github.com/o/r.git/'"},
		{"protocol=https\nhost=github.com\npassword=hunter2\n", "protocol=https\nhost=github.com\npassword=[REDACTED]\n"},
		{"Authorization: Bearer abc.def", "Authorization: Bearer [REDACTED]"},
		{"fatal: not a git repository", "fatal: not a git repository"},
	} {
		if got := Scrub(tc.in); got != tc.want {
			t.Errorf("Scrub(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestExtendedPath(t *testing.T) {
	t.Parallel()
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	for _, tc := range []struct {
		goos     string
		env      map[string]string
		contains []string
		first    string
	}{
		{"darwin", map[string]string{"PATH": "/usr/bin:/bin", "HOME": "/Users/a"}, []string{"/opt/homebrew/bin", "/usr/local/bin", "/Users/a/.local/bin"}, "/usr/bin"},
		{"linux", map[string]string{"PATH": "/usr/bin", "HOME": "/home/a"}, []string{"/home/a/.local/bin", "/snap/bin"}, "/usr/bin"},
		{"windows", map[string]string{"PATH": `C:\Windows`, "ProgramFiles": `C:\Program Files`}, []string{`C:\Program Files\GitHub CLI`, `C:\Program Files\Git\cmd`}, `C:\Windows`},
	} {
		got := ExtendedPath(tc.goos, env(tc.env))
		sep := ":"
		if tc.goos == "windows" {
			sep = ";"
		}
		parts := strings.Split(got, sep)
		if parts[0] != tc.first {
			t.Errorf("%s: first entry = %q, want %q (the user's PATH comes first)", tc.goos, parts[0], tc.first)
		}
		for _, c := range tc.contains {
			if !strings.Contains(sep+got+sep, sep+c+sep) {
				t.Errorf("%s: %q lacks %q", tc.goos, got, c)
			}
		}
		// Nothing appears twice.
		seen := map[string]bool{}
		for _, p := range parts {
			if seen[p] {
				t.Errorf("%s: %q appears twice in %q", tc.goos, p, got)
			}
			seen[p] = true
		}
	}
}

func TestExecRunner(t *testing.T) {
	t.Parallel()
	_, err := ExecRunner{}.Run(context.Background(), Cmd{Name: "oal-no-such-program"})
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("missing program: err = %v, want ErrNotFound", err)
	}
	res, err := ExecRunner{}.Run(context.Background(), Cmd{Name: "git", Args: []string{"--version"}})
	if err != nil {
		t.Skipf("git is not available here: %v", err)
	}
	if _, err := ParseGitVersion(string(res.Stdout)); err != nil {
		t.Errorf("parse the real git version: %v", err)
	}
	_, err = ExecRunner{}.Run(context.Background(), Cmd{Name: "git", Args: []string{"no-such-subcommand"}})
	var exit *ExitError
	if !errors.As(err, &exit) || exit.Code == 0 {
		t.Errorf("failing command: err = %v, want an *ExitError", err)
	}
}

func TestLineWriter(t *testing.T) {
	t.Parallel()
	var got []string
	w := &lineWriter{fn: func(s string) { got = append(got, s) }}
	_, _ = w.Write([]byte("Receiving objects:  10% (1/10)\rReceiving objects:  20% (2/10)\r"))
	_, _ = w.Write([]byte("remote: token ghp_0123456789abcdefghijABCDEFGHIJ\n\npartial"))
	w.flush()
	want := []string{"Receiving objects:  10% (1/10)", "Receiving objects:  20% (2/10)", "remote: token [REDACTED]", "partial"}
	if joined(got) != joined(want) {
		t.Errorf("lines = %q, want %q", got, want)
	}
}

func TestExecRunnerProgress(t *testing.T) {
	t.Parallel()
	var lines []string
	// git prints its usage to stderr for an unknown option.
	_, err := ExecRunner{}.Run(context.Background(), Cmd{
		Name: "git", Args: []string{"--no-such-option"},
		Progress: func(s string) { lines = append(lines, s) },
	})
	if errors.Is(err, ErrNotFound) {
		t.Skip("git is not available here")
	}
	if len(lines) == 0 {
		t.Errorf("no stderr line reached Progress (err = %v)", err)
	}
}
