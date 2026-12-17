package app

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Mark7888/open-app-localizer/internal/config"
	"github.com/Mark7888/open-app-localizer/internal/fsx"
	"github.com/Mark7888/open-app-localizer/internal/i18n"
	"github.com/Mark7888/open-app-localizer/internal/project"
	"github.com/Mark7888/open-app-localizer/internal/resolve"
)

func id(keys ...string) string { return i18n.Path(keys).ID() }

// editOutside writes files as another editor would and waits until the
// watcher has reported each of them, so a late report cannot clear undo
// history the test relies on. The writes are atomic: with a plain write
// the watcher can report a file between the truncate and the write, and
// the full content is then reported again later, after the test has moved
// on.
func editOutside(t *testing.T, rt *fakeRuntime, clone string, files map[string]string) {
	t.Helper()
	changes := make(chan EditorChange, 64)
	rt.mu.Lock()
	rt.editor = changes
	rt.mu.Unlock()
	defer func() {
		rt.mu.Lock()
		rt.editor = nil
		rt.mu.Unlock()
	}()
	want := map[string]bool{}
	for rel, content := range files {
		want[rel] = true
		if err := fsx.WriteFileAtomic(filepath.Join(clone, filepath.FromSlash(rel)), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	deadline := time.After(10 * time.Second)
	for len(want) > 0 {
		select {
		case c := <-changes:
			for _, f := range c.Files {
				delete(want, f)
			}
		case <-deadline:
			t.Fatalf("outside edits not reported: %v", want)
		}
	}
}

func TestUndoKey(t *testing.T) {
	t.Parallel()
	dir := filepath.FromSlash("/repo")
	for _, tc := range []struct{ path, want string }{
		{"/repo/web/locales/de.json", "web/locales/de.json"},
		{"/repo/web/locales/.openapplocalizer/de.json", "web/locales/de.json"},
		{"/repo/web/.openapplocalizer/de/common.json", "web/de/common.json"},
	} {
		if got := undoKey(dir, filepath.FromSlash(tc.path)); got != tc.want {
			t.Errorf("undoKey(%s) = %s, want %s", tc.path, got, tc.want)
		}
	}
}

// TestManualRound walks a whole round by hand (PLAN phase 4 "done when"):
// set up, apply, change the primary and a translation, walk the four
// steps, undo and redo, apply with the user's own staged change kept out of
// the commit, and push.
func TestManualRound(t *testing.T) {
	t.Parallel()
	r := newRemote(t)
	a, rt, _, _ := gitApp(t, r)
	st := openRepo(t, a)
	clone := st.ClonePath
	if _, err := a.Session.AddProjects([]project.Input{{Path: "web/locales", Layout: project.LayoutNamespaced, Primary: "en", Name: "web"}}); err != nil {
		t.Fatal(err)
	}
	locales := filepath.Join(clone, "web", "locales")
	o, err := a.Editor.Overview()
	if err != nil {
		t.Fatal(err)
	}
	if o.Resolve.Current != resolve.StepApply || !o.Resolve.CanApply {
		t.Fatalf("after setup: %+v", o.Resolve)
	}

	// The user's own staged change stays staged and out of the commit.
	writeFile(t, filepath.Join(clone, "README.md"), "mine\n")
	git(t, clone, "add", "README.md")

	info, err := a.Editor.ApplyInfo()
	if err != nil {
		t.Fatal(err)
	}
	if info.Message != "i18n: add 1 key; update de" || info.AuthorError != "" || info.Unfinished || len(info.Files) == 0 {
		t.Errorf("first ApplyInfo = %+v", info)
	}
	if _, err := a.Editor.Apply(info.Message); err != nil {
		t.Fatal(err)
	}
	if got := git(t, clone, "diff", "--cached", "--name-only"); got != "README.md" {
		t.Errorf("staged after Apply = %q, want README.md", got)
	}
	if got := git(t, clone, "show", "--name-only", "--format=", "HEAD"); strings.Contains(got, "README") || !strings.Contains(got, ".openapplocalizer.json") {
		t.Errorf("commit contains %q", got)
	}

	// A round: rename title → heading, add a key, fix the German.
	editOutside(t, rt, clone, map[string]string{
		"web/locales/en/common.json": "{\n  \"heading\": \"Hi\",\n  \"bye\": \"Bye\"\n}\n",
		"web/locales/de/common.json": "{\n  \"title\": \"Grüß dich\"\n}\n",
	})

	o, _ = a.Editor.Overview()
	if o.Resolve.Current != resolve.StepChanges || len(o.Resolve.Changes) != 1 {
		t.Fatalf("step 1 expected: %+v", o.Resolve)
	}
	names, err := a.Session.UnfinishedProjects()
	if err != nil || !slices.Equal(names, []string{"web"}) {
		t.Errorf("UnfinishedProjects = %v, %v", names, err)
	}
	if o, err = a.Editor.ApproveAll("de"); err != nil {
		t.Fatal(err)
	}
	// Undo and redo the approval.
	u, err := a.Editor.Undo("de", "")
	if err != nil || !u.Done || u.Overview.Resolve.Current != resolve.StepChanges {
		t.Fatalf("Undo = %+v, %v", u, err)
	}
	if u, err = a.Editor.Redo("de", "common"); err != nil || !u.Done {
		t.Fatalf("Redo = %+v, %v", u, err)
	}
	if u, err = a.Editor.Redo("de", "common"); err != nil || u.Done {
		t.Errorf("a second Redo = %+v, %v; want nothing to redo", u, err)
	}
	o = u.Overview
	if o.Resolve.Current != resolve.StepRenames || len(o.Resolve.Renames) != 1 {
		t.Fatalf("step 2 expected: %+v", o.Resolve)
	}
	row := o.Resolve.Renames[0]
	pair := config.RenamePair{From: config.TokenRef{NS: row.NS, Path: row.Path}, To: config.TokenRef{NS: row.Candidates[row.Suggested].NS, Path: row.Candidates[row.Suggested].Path}}
	if o, err = a.Editor.ConfirmRenames([]config.RenamePair{pair}); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(locales, "de", "common.json")); got != "{\n  \"heading\": \"Grüß dich\"\n}\n" {
		t.Errorf("de after the rename = %q", got)
	}
	if o.Resolve.Current != resolve.StepTranslations || len(o.Resolve.Translations) != 1 {
		t.Fatalf("step 4 expected: %+v", o.Resolve)
	}
	if _, err := a.Editor.StartTranslations([]ModeChoice{{NS: "common", Path: id("bye"), Lang: "de", Mode: ModeAutomatic}}); !errors.Is(err, ErrNoAI) {
		t.Errorf("automatic: err = %v, want %v", err, ErrNoAI)
	}
	if o, err = a.Editor.StartTranslations([]ModeChoice{{NS: "common", Path: id("bye"), Lang: "de", Mode: ModeManual}}); err != nil {
		t.Fatal(err)
	}
	if o.Resolve.Missing != 1 || o.Resolve.Current != resolve.StepTranslations {
		t.Fatalf("after choosing manual: %+v", o.Resolve)
	}
	if _, err := a.Editor.Apply("too early"); !errors.Is(err, ErrUnfinished) {
		t.Errorf("Apply with work left: err = %v", err)
	}
	// Filling in the missing value is step 4 work, not a step 1 change.
	if o, err = a.Editor.SetValue("de", "common", id("bye"), "Tschüss"); err != nil {
		t.Fatal(err)
	}
	if o.Resolve.Current != resolve.StepTranslations || o.Resolve.ToApprove != 1 {
		t.Fatalf("after filling in: %+v", o.Resolve)
	}
	if o, err = a.Editor.ApproveAll("de"); err != nil || !o.Resolve.CanApply {
		t.Fatalf("after approving: %+v, %v", o.Resolve, err)
	}

	info, err = a.Editor.ApplyInfo()
	if err != nil {
		t.Fatal(err)
	}
	if info.Message != "i18n: add 1 key, rename 1; update de" {
		t.Errorf("message = %q", info.Message)
	}
	res, err := a.Editor.Apply(info.Message)
	if err != nil {
		t.Fatal(err)
	}
	if res.State.Remote.Ahead != 2 || !res.Overview.Resolve.CanApply {
		t.Errorf("after Apply: ahead %d, resolve %+v", res.State.Remote.Ahead, res.Overview.Resolve)
	}
	if u, err = a.Editor.Undo("de", ""); err != nil || u.Done {
		t.Errorf("Undo after Apply = %+v, %v; want the history cleared", u, err)
	}
	if got := git(t, clone, "diff", "--cached", "--name-only"); got != "README.md" {
		t.Errorf("staged after the second Apply = %q", got)
	}
	pr, err := a.Session.Push()
	if err != nil || pr.Rejected || pr.State.Remote.Ahead != 0 {
		t.Errorf("Push = %+v, %v", pr, err)
	}
}

func TestStepsThreeAndUnknownKeys(t *testing.T) {
	t.Parallel()
	r := newRemote(t)
	a, rt, _, _ := gitApp(t, r)
	st := openRepo(t, a)
	locales := filepath.Join(st.ClonePath, "web", "locales")
	if _, err := a.Session.AddProjects([]project.Input{{Path: "web/locales", Layout: project.LayoutNamespaced, Primary: "en"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Editor.Overview(); err != nil {
		t.Fatal(err)
	}
	editOutside(t, rt, st.ClonePath, map[string]string{
		"web/locales/en/common.json": "{}\n",
		"web/locales/de/common.json": "{\n  \"title\": \"Hallo\",\n  \"extra\": \"x\"\n}\n",
	})

	o, _ := a.Editor.Overview()
	if o.Resolve.Current != resolve.StepChanges {
		t.Fatalf("want step 1 for the unknown key: %+v", o.Resolve)
	}
	o, err := a.Editor.DeleteKey("de", "common", id("extra"))
	if err != nil || o.Resolve.Current != resolve.StepDeletions || len(o.Resolve.Deletions) != 1 {
		t.Fatalf("after deleting the unknown key: %+v, %v", o.Resolve, err)
	}
	// Restore, then delete again and accept.
	if o, err = a.Editor.RestoreDeletion("common", id("title")); err != nil || !o.Resolve.CanApply {
		t.Fatalf("after restoring: %+v, %v", o.Resolve, err)
	}
	editOutside(t, rt, st.ClonePath, map[string]string{"web/locales/en/common.json": "{}\n"})
	if o, err = a.Editor.AcceptDeletions([]config.TokenRef{{NS: "common", Path: id("title")}}); err != nil || !o.Resolve.CanApply {
		t.Fatalf("after accepting: %+v, %v", o.Resolve, err)
	}
	if got := readFile(t, filepath.Join(locales, "de", "common.json")); got != "{}\n" {
		t.Errorf("de after accepting = %q", got)
	}
}
