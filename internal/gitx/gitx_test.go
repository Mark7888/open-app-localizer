package gitx

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Mark7888/open-app-localizer/internal/tools"
)

// fakeRunner answers git from a table keyed by the command line (without
// "git"). An unknown command fails, so every test lists exactly the commands
// it expects.
type fakeRunner struct {
	mu      sync.Mutex
	answers map[string]answer
	calls   []string
}

type answer struct {
	out    string
	stderr string
	code   int
	// do runs before answering, for commands with side effects on disk.
	do func(cmd tools.Cmd)
}

func (f *fakeRunner) Run(_ context.Context, cmd tools.Cmd) (tools.Result, error) {
	line := strings.Join(cmd.Args, " ")
	f.mu.Lock()
	f.calls = append(f.calls, line)
	a, ok := f.answers[line]
	f.mu.Unlock()
	if !ok {
		return tools.Result{}, &tools.ExitError{Cmd: "git " + line, Code: 129, Stderr: "unexpected command"}
	}
	if a.do != nil {
		a.do(cmd)
	}
	res := tools.Result{Stdout: []byte(a.out), Stderr: []byte(a.stderr)}
	if a.code != 0 {
		return res, &tools.ExitError{Cmd: "git " + line, Code: a.code, Stderr: a.stderr}
	}
	return res, nil
}

func (f *fakeRunner) called() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string{}, f.calls...)
}

func newRepo(t *testing.T, answers map[string]answer) (*Repo, *fakeRunner) {
	t.Helper()
	f := &fakeRunner{answers: answers}
	return Open(tools.NewGit(f), t.TempDir()), f
}

const ghRetry = "-c credential.helper= -c credential.helper=!gh auth git-credential "

func TestParseProgress(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		line string
		want CloneProgress
		ok   bool
	}{
		{"Receiving objects:  45% (450/1000), 1.20 MiB | 2.00 MiB/s", CloneProgress{"Receiving objects", 45}, true},
		{"remote: Counting objects: 100% (12/12), done.", CloneProgress{"Counting objects", 100}, true},
		{"Resolving deltas:   3% (1/30)", CloneProgress{"Resolving deltas", 3}, true},
		{"Cloning into '/x/.r.cloning'...", CloneProgress{}, false},
		{"fatal: repository not found", CloneProgress{}, false},
	} {
		got, ok := ParseProgress(tc.line)
		if ok != tc.ok || got != tc.want {
			t.Errorf("ParseProgress(%q) = %v, %v; want %v, %v", tc.line, got, ok, tc.want, tc.ok)
		}
	}
}

func TestClone(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		code     int
		authFail bool
		wantErr  bool
	}{
		{name: "success"},
		{name: "auth retry", authFail: true},
		{name: "failure cleans up", code: 128, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			dir := filepath.Join(root, "repos", "o", "r")
			tmp := filepath.Join(root, "repos", "o", ".r.cloning")
			line := "clone --progress -- https://github.com/o/r.git " + tmp
			makeClone := func(cmd tools.Cmd) {
				_ = os.MkdirAll(filepath.Join(tmp, ".git"), 0o700)
				if cmd.Progress != nil {
					cmd.Progress("Receiving objects:  50% (1/2)")
					cmd.Progress("Cloning into 'x'...")
				}
			}
			answers := map[string]answer{line: {do: makeClone}}
			switch {
			case tc.authFail:
				answers[line] = answer{code: 128, stderr: "fatal: could not read Username for 'https://github.com': terminal prompts disabled"}
				answers[ghRetry+line] = answer{do: makeClone}
			case tc.code != 0:
				answers[line] = answer{code: tc.code, stderr: "Receiving objects:  10% (1/10)\nfatal: the remote end hung up", do: makeClone}
			}
			f := &fakeRunner{answers: answers}
			var progress []CloneProgress
			err := Clone(context.Background(), tools.NewGit(f), "https://github.com/o/r.git", dir, func(p CloneProgress) { progress = append(progress, p) })
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, want error %v", err, tc.wantErr)
			}
			if _, serr := os.Stat(tmp); !os.IsNotExist(serr) {
				t.Errorf("the temporary clone folder is left behind")
			}
			if tc.wantErr {
				if IsClone(dir) {
					t.Errorf("a failed clone left %s", dir)
				}
				if strings.Contains(err.Error(), "Receiving objects") || !strings.Contains(err.Error(), "hung up") {
					t.Errorf("err = %q, want git's message without the progress meter", err)
				}
				return
			}
			if !IsClone(dir) {
				t.Errorf("%s is not a clone after Clone", dir)
			}
			if want := []CloneProgress{{"Receiving objects", 50}}; !reflect.DeepEqual(progress, want) {
				t.Errorf("progress = %v, want %v", progress, want)
			}
		})
	}
}

func TestParseStatus(t *testing.T) {
	t.Parallel()
	out := strings.Join([]string{
		"1 .M N... 100644 100644 100644 aaa aaa src/a file.json",
		"1 A. N... 000000 100644 100644 000 bbb new.json",
		"1 .D N... 100644 100644 000000 ccc ccc gone.json",
		"2 R. N... 100644 100644 100644 ddd ddd R100 to.json",
		"from.json",
		"u UU N... 100644 100644 100644 100644 e1 e2 e3 both.json",
		"? untracked dir/x.json",
		"! ignored.log",
		"",
	}, "\x00")
	got, err := ParseStatus(out)
	if err != nil {
		t.Fatal(err)
	}
	want := []Change{
		{Path: "src/a file.json", Kind: ChangeModified},
		{Path: "new.json", Kind: ChangeAdded},
		{Path: "gone.json", Kind: ChangeDeleted},
		{Path: "to.json", OrigPath: "from.json", Kind: ChangeRenamed},
		{Path: "both.json", Kind: ChangeConflicted},
		{Path: "untracked dir/x.json", Kind: ChangeUntracked},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got = %+v, want %+v", got, want)
	}
	if _, err := ParseStatus("1 short"); err == nil {
		t.Error("a malformed line parsed without error")
	}
}

func TestBranches(t *testing.T) {
	t.Parallel()
	r, _ := newRepo(t, map[string]answer{
		"for-each-ref --format=%(refname) refs/heads refs/remotes/origin": {out: "refs/heads/main\nrefs/heads/local-only\nrefs/remotes/origin/HEAD\nrefs/remotes/origin/feature/x\nrefs/remotes/origin/main\n"},
		"symbolic-ref --short -q HEAD":                                    {out: "main\n"},
	})
	got, err := r.Branches(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []Branch{
		{Name: "feature/x", Remote: true},
		{Name: "local-only", Local: true},
		{Name: "main", Local: true, Remote: true, Current: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got = %+v, want %+v", got, want)
	}
}

func TestCheckout(t *testing.T) {
	t.Parallel()
	refs := "refs/heads/main\nrefs/remotes/origin/main\nrefs/remotes/origin/feature\n"
	for _, tc := range []struct {
		branch, want string
		err          error
	}{
		{branch: "main", want: "checkout main --"},
		{branch: "feature", want: "checkout -b feature --track origin/feature"},
		{branch: "nope", err: ErrUnknownBranch},
	} {
		r, f := newRepo(t, map[string]answer{
			"for-each-ref --format=%(refname) refs/heads refs/remotes/origin": {out: refs},
			"symbolic-ref --short -q HEAD":                                    {out: "main"},
			"checkout main --":                                                {},
			"checkout -b feature --track origin/feature":                      {},
		})
		err := r.Checkout(context.Background(), tc.branch)
		if !errors.Is(err, tc.err) {
			t.Errorf("Checkout(%s): err = %v, want %v", tc.branch, err, tc.err)
		}
		calls := f.called()
		if tc.want != "" && calls[len(calls)-1] != tc.want {
			t.Errorf("Checkout(%s) ran %q, want %q", tc.branch, calls[len(calls)-1], tc.want)
		}
	}
}

func TestCreateBranch(t *testing.T) {
	t.Parallel()
	answers := map[string]answer{
		"for-each-ref --format=%(refname) refs/heads refs/remotes/origin": {out: "refs/heads/main\nrefs/remotes/origin/taken\n"},
		"symbolic-ref --short -q HEAD":                                    {out: "main"},
		"check-ref-format --branch fresh":                                 {out: "fresh"},
		"check-ref-format --branch taken":                                 {out: "taken"},
		"check-ref-format --branch bad..name":                             {code: 1, stderr: "fatal: 'bad..name' is not a valid branch name"},
		"checkout -b fresh":                                               {},
	}
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"fresh", nil},
		{"taken", ErrBranchExists},
		{"bad..name", ErrInvalidBranch},
		{"-x", ErrInvalidBranch},
		{"", ErrInvalidBranch},
		{"@{-1}", ErrInvalidBranch},
	} {
		r, _ := newRepo(t, answers)
		if err := r.CreateBranch(context.Background(), tc.name); !errors.Is(err, tc.err) {
			t.Errorf("CreateBranch(%q): err = %v, want %v", tc.name, err, tc.err)
		}
	}
}

func TestRemoteStatus(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		answers map[string]answer
		want    RemoteStatus
	}{
		{
			name: "tracking",
			answers: map[string]answer{
				"rev-parse --abbrev-ref --symbolic-full-name @{u}": {out: "origin/main\n"},
				"rev-list --left-right --count HEAD...@{u}":        {out: "2\t5\n"},
			},
			want: RemoteStatus{Branch: "main", Upstream: "origin/main", HasUpstream: true, Ahead: 2, Behind: 5},
		},
		{
			name: "not published",
			answers: map[string]answer{
				"rev-parse --abbrev-ref --symbolic-full-name @{u}": {code: 128, stderr: "fatal: no upstream configured for branch 'main'"},
				"rev-list --count HEAD --not --remotes":            {out: "3\n"},
			},
			want: RemoteStatus{Branch: "main", Ahead: 3},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tc.answers["symbolic-ref --short -q HEAD"] = answer{out: "main\n"}
			r, _ := newRepo(t, tc.answers)
			got, err := r.RemoteStatus(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("got = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestFetchRetriesWithGh(t *testing.T) {
	t.Parallel()
	r, f := newRepo(t, map[string]answer{
		"fetch --prune origin":           {code: 128, stderr: "remote: Repository not found."},
		ghRetry + "fetch --prune origin": {},
	})
	if err := r.Fetch(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := len(f.called()); n != 2 {
		t.Errorf("ran %d commands, want 2 (plain, then with gh)", n)
	}
}

func TestPull(t *testing.T) {
	t.Parallel()
	base := func() map[string]answer {
		return map[string]answer{
			"rev-parse --abbrev-ref --symbolic-full-name @{u}": {out: "origin/main"},
			"rev-parse HEAD": {out: "abc123\n"},
			"status --porcelain=v2 -z --untracked-files=all": {},
		}
	}
	t.Run("clean", func(t *testing.T) {
		t.Parallel()
		a := base()
		a["pull --rebase --autostash"] = answer{}
		r, _ := newRepo(t, a)
		if err := r.Pull(context.Background()); err != nil {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("rebase conflict is aborted", func(t *testing.T) {
		t.Parallel()
		a := base()
		var dir string
		a["pull --rebase --autostash"] = answer{code: 1, stderr: "error: could not apply 5626fc8... local a", do: func(tools.Cmd) {
			_ = os.MkdirAll(filepath.Join(dir, ".git", "rebase-merge"), 0o700)
		}}
		a["rebase --abort"] = answer{do: func(tools.Cmd) { _ = os.RemoveAll(filepath.Join(dir, ".git", "rebase-merge")) }}
		r, f := newRepo(t, a)
		dir = r.Dir()
		if err := r.Pull(context.Background()); !errors.Is(err, ErrConflict) {
			t.Errorf("err = %v, want ErrConflict", err)
		}
		if !strings.Contains(strings.Join(f.called(), "\n"), "rebase --abort") {
			t.Errorf("the rebase was not aborted: %q", f.called())
		}
	})
	t.Run("autostash conflict is restored", func(t *testing.T) {
		t.Parallel()
		a := base()
		a["pull --rebase --autostash"] = answer{out: "Applying autostash resulted in conflicts.\nYour changes are safe in the stash."}
		a["stash list -1 --format=%gs"] = answer{out: "autostash"}
		a["reset --hard abc123"] = answer{}
		a["stash pop"] = answer{}
		r, f := newRepo(t, a)
		if err := r.Pull(context.Background()); !errors.Is(err, ErrConflict) {
			t.Errorf("err = %v, want ErrConflict", err)
		}
		calls := strings.Join(f.called(), "\n")
		if !strings.Contains(calls, "reset --hard abc123\nstash pop") {
			t.Errorf("the clone was not put back: %q", calls)
		}
	})
	t.Run("untracked file in the way", func(t *testing.T) {
		t.Parallel()
		a := base()
		a["pull --rebase --autostash"] = answer{code: 1, stderr: "error: The following untracked working tree files would be overwritten by merge:\n\td.txt"}
		r, _ := newRepo(t, a)
		if err := r.Pull(context.Background()); !errors.Is(err, ErrConflict) {
			t.Errorf("err = %v, want ErrConflict", err)
		}
	})
	t.Run("offline is not a conflict", func(t *testing.T) {
		t.Parallel()
		a := base()
		a["pull --rebase --autostash"] = answer{code: 1, stderr: "fatal: unable to access 'https://github.com/o/r.git/': Could not resolve host: github.com"}
		r, _ := newRepo(t, a)
		err := r.Pull(context.Background())
		if err == nil || errors.Is(err, ErrConflict) {
			t.Errorf("err = %v, want a plain error", err)
		}
	})
	t.Run("no upstream", func(t *testing.T) {
		t.Parallel()
		r, _ := newRepo(t, map[string]answer{
			"rev-parse --abbrev-ref --symbolic-full-name @{u}": {code: 128},
		})
		if err := r.Pull(context.Background()); !errors.Is(err, ErrNoUpstream) {
			t.Errorf("err = %v, want ErrNoUpstream", err)
		}
	})
}

func TestForcePullAndDiscard(t *testing.T) {
	t.Parallel()
	r, f := newRepo(t, map[string]answer{
		"rev-parse --abbrev-ref --symbolic-full-name @{u}": {out: "origin/main"},
		"reset --hard @{u}": {},
		"reset --hard":      {},
		"clean -fd":         {},
	})
	if err := r.ForcePull(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := r.Discard(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := []string{"rev-parse --abbrev-ref --symbolic-full-name @{u}", "reset --hard @{u}", "clean -fd", "reset --hard", "clean -fd"}
	if got := f.called(); !reflect.DeepEqual(got, want) {
		t.Errorf("calls = %q, want %q", got, want)
	}
}

func TestParseLog(t *testing.T) {
	t.Parallel()
	out := "\x1eaaa\x1fAda\x1f2026-12-16T10:00:00+01:00\x1fAdd keys\n\nlocales/en.json\nlocales/de.json\n" +
		"\x1ebbb\x1fBob\x1f2026-12-15T09:00:00Z\x1fEmpty: with \x1f in subject\n"
	got, err := ParseLog(out)
	if err != nil {
		t.Fatal(err)
	}
	want := []Commit{
		{Hash: "aaa", Author: "Ada", Time: time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC), Subject: "Add keys", Files: []string{"locales/en.json", "locales/de.json"}},
		{Hash: "bbb", Author: "Bob", Time: time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC), Subject: "Empty: with \x1f in subject", Files: []string{}},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d commits, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].Hash != want[i].Hash || got[i].Subject != want[i].Subject || !got[i].Time.Equal(want[i].Time) || !reflect.DeepEqual(got[i].Files, want[i].Files) {
			t.Errorf("commit %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestUnpushedRange(t *testing.T) {
	t.Parallel()
	format := "-c core.quotePath=false log --format=\x1e%H\x1f%an\x1f%aI\x1f%s --name-only "
	for _, tc := range []struct {
		name     string
		upstream answer
		want     string
	}{
		{"tracking", answer{out: "origin/main"}, format + "@{u}..HEAD"},
		{"not published", answer{code: 128}, format + "HEAD --not --remotes"},
	} {
		r, f := newRepo(t, map[string]answer{
			"rev-parse --abbrev-ref --symbolic-full-name @{u}": tc.upstream,
			format + "@{u}..HEAD":                              {},
			format + "HEAD --not --remotes":                    {},
		})
		if _, err := r.Unpushed(context.Background()); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if calls := f.called(); calls[len(calls)-1] != tc.want {
			t.Errorf("%s: ran %q, want %q", tc.name, calls[len(calls)-1], tc.want)
		}
	}
}

func TestPush(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		upstream answer
		push     string
		result   answer
		err      error
	}{
		{"tracking", answer{out: "origin/main"}, "push origin refs/heads/main:refs/heads/main", answer{}, nil},
		{"publish", answer{code: 128}, "push -u origin main", answer{}, nil},
		{"rejected", answer{out: "origin/main"}, "push origin refs/heads/main:refs/heads/main",
			answer{code: 1, stderr: " ! [rejected]        main -> main (fetch first)"}, ErrPushRejected},
	} {
		r, _ := newRepo(t, map[string]answer{
			"symbolic-ref --short -q HEAD":                     {out: "main"},
			"rev-parse --abbrev-ref --symbolic-full-name @{u}": tc.upstream,
			tc.push: tc.result,
		})
		err := r.Push(context.Background())
		if (tc.err == nil && err != nil) || !errors.Is(err, tc.err) {
			t.Errorf("%s: err = %v, want %v", tc.name, err, tc.err)
		}
	}
}

func TestAuthorAndCommit(t *testing.T) {
	t.Parallel()
	r, f := newRepo(t, map[string]answer{
		"config --get user.name":                         {out: "Ada\n"},
		"config --get user.email":                        {code: 1},
		"add -- apps/web/locales .openapplocalizer.json": {},
		"commit --only -m i18n(web): add 2 keys -- apps/web/locales .openapplocalizer.json": {},
	})
	a, err := r.Author(context.Background())
	if err != nil || a != (Author{Name: "Ada"}) || a.Complete() {
		t.Errorf("Author() = %+v, %v; want only the name", a, err)
	}
	if err := r.CommitOnly(context.Background(), "i18n(web): add 2 keys", "apps/web/locales", ".openapplocalizer.json"); err != nil {
		t.Fatal(err)
	}
	if n := len(f.called()); n != 4 {
		t.Errorf("ran %d commands, want 4", n)
	}
}

func TestLossEmpty(t *testing.T) {
	t.Parallel()
	if !(Loss{}).Empty() || (Loss{Changes: []Change{{Path: "x"}}}).Empty() {
		t.Error("Loss.Empty is wrong")
	}
}

func TestShowFileAndChangesIn(t *testing.T) {
	t.Parallel()
	r, _ := newRepo(t, map[string]answer{
		"show HEAD:web/en.json":  {out: `{"a":"A"}`},
		"show HEAD:web/new.json": {code: 128, stderr: "fatal: path 'web/new.json' does not exist in 'HEAD'"},
		"show HEAD:web/bad.json": {code: 1, stderr: "boom"},
		"status --porcelain=v2 -z --untracked-files=all -- web .openapplocalizer.json": {out: "? web/fr.json\x00"},
	})
	ctx := context.Background()
	b, ok, err := r.ShowFile(ctx, "HEAD", "web/en.json")
	if err != nil || !ok || string(b) != `{"a":"A"}` {
		t.Errorf("ShowFile(en) = %q, %v, %v", b, ok, err)
	}
	if _, ok, err := r.ShowFile(ctx, "HEAD", "web/new.json"); err != nil || ok {
		t.Errorf("ShowFile(new) = %v, %v; want absent", ok, err)
	}
	if _, _, err := r.ShowFile(ctx, "HEAD", "web/bad.json"); err == nil {
		t.Error("ShowFile(bad) err = nil")
	}
	cs, err := r.ChangesIn(ctx, "web", ".openapplocalizer.json")
	if err != nil || len(cs) != 1 || cs[0].Path != "web/fr.json" || cs[0].Kind != ChangeUntracked {
		t.Errorf("ChangesIn = %+v, %v", cs, err)
	}
}
