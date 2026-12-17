package app

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Mark7888/open-app-localizer/internal/config"
	"github.com/Mark7888/open-app-localizer/internal/editor"
	"github.com/Mark7888/open-app-localizer/internal/i18n"
	"github.com/Mark7888/open-app-localizer/internal/project"
	"github.com/Mark7888/open-app-localizer/internal/snapshot"
)

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func rowByKey(t *testing.T, v editor.View, dotted string) editor.Row {
	t.Helper()
	for _, r := range v.Rows {
		if r.Dotted == dotted && r.Kind != editor.RowNamespace {
			return r
		}
	}
	t.Fatalf("no row %q in %+v", dotted, v.Rows)
	return editor.Row{}
}

func TestEditorEndToEnd(t *testing.T) {
	t.Parallel()
	r := newRemote(t)
	a, rt, _, _ := gitApp(t, r)
	st := openRepo(t, a)
	if _, err := a.Editor.Overview(); !errors.Is(err, ErrNoProjectSelected) {
		t.Errorf("Overview without a project: err = %v", err)
	}
	st, err := a.Session.AddProjects([]project.Input{{Path: "web/locales", Layout: project.LayoutNamespaced, Primary: "en"}})
	if err != nil {
		t.Fatal(err)
	}
	locales := filepath.Join(st.ClonePath, "web", "locales")

	// Opening the project creates the baseline (SPEC §8.3 step 7).
	o, err := a.Editor.Overview()
	if err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(locales, project.SnapshotDir, "de", "common.json")); got != "{\n  \"title\": \"Hallo\"\n}\n" {
		t.Errorf("de snapshot = %q", got)
	}
	if len(o.Languages) != 2 || o.Languages[0].Code != "en" || o.Unfinished || o.ProjectID != st.ProjectID {
		t.Errorf("overview = %+v", o)
	}

	// Edit, then approve.
	if o, err = a.Editor.SetValue("de", "common", i18n.Path{"title"}.ID(), "Servus"); err != nil {
		t.Fatal(err)
	}
	if c := o.Languages[1].Counts; c.Changed != 1 || !o.Unfinished {
		t.Errorf("after editing: %+v unfinished %v", c, o.Unfinished)
	}
	v, err := a.Editor.View("de")
	if err != nil {
		t.Fatal(err)
	}
	if row := rowByKey(t, v, "title"); row.Right.State != snapshot.Changed || row.Right.Previous == nil || *row.Right.Previous != "Hallo" {
		t.Errorf("title row = %+v", row.Right)
	}
	if o, err = a.Editor.Approve("de", "common", i18n.Path{"title"}.ID()); err != nil || o.Unfinished {
		t.Fatalf("Approve = %+v, %v", o, err)
	}

	// Edit, then revert.
	if _, err = a.Editor.SetValue("de", "common", i18n.Path{"title"}.ID(), "Grüß Gott"); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Editor.Revert("de", "common", i18n.Path{"title"}.ID()); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(locales, "de", "common.json")); got != "{\n  \"title\": \"Servus\"\n}\n" {
		t.Errorf("after revert: %q", got)
	}

	// Add and remove a language.
	if o, err = a.Editor.AddLanguage("fr"); err != nil {
		t.Fatal(err)
	}
	if fr := o.Languages[2]; fr.Code != "fr" || fr.Counts.Missing != 1 || fr.Name != "French" {
		t.Errorf("fr entry = %+v", fr)
	}
	files, err := a.Editor.LanguageFiles("fr")
	if err != nil || !slices.Equal(files, []string{"web/locales/fr/common.json", "web/locales/.openapplocalizer/fr/common.json"}) {
		t.Errorf("LanguageFiles = %v, %v", files, err)
	}
	known, err := a.Editor.KnownLanguages()
	if err != nil || slices.ContainsFunc(known, func(k i18n.KnownLanguage) bool { return k.Code == "fr" || k.Code == "de" }) {
		t.Errorf("KnownLanguages offers languages the project has: %v", err)
	}
	if o, err = a.Editor.RemoveLanguage("fr"); err != nil || len(o.Languages) != 2 {
		t.Fatalf("RemoveLanguage = %+v, %v", o.Languages, err)
	}

	// UI state is remembered per branch and project.
	ui := config.UIState{Language: "de", Collapsed: []string{"x"}, Filters: []string{"missing"}, ProblemsOpen: true}
	if err := a.Editor.SaveUI(ui); err != nil {
		t.Fatal(err)
	}
	if o, _ = a.Editor.Overview(); o.UI.Language != "de" || !o.UI.ProblemsOpen || len(o.UI.Filters) != 1 {
		t.Errorf("UI = %+v", o.UI)
	}

	// An outside edit is reported and read again.
	changes := make(chan EditorChange, 64)
	rt.mu.Lock()
	rt.editor = changes
	rt.mu.Unlock()
	writeFile(t, filepath.Join(locales, "de", "common.json"), `{"title":"Moin","x":"y"}`)
	deadline := time.After(10 * time.Second)
	for outside := false; !outside; {
		select {
		case c := <-changes:
			outside = c.Outside && slices.Contains(c.Files, "web/locales/de/common.json")
		case <-deadline:
			t.Fatal("the outside edit was not reported")
		}
	}
	if o, _ = a.Editor.Overview(); o.Languages[1].Counts.Changed != 1 || o.Languages[1].Counts.Added != 1 {
		t.Errorf("after the outside edit: %+v", o.Languages[1].Counts)
	}

	// A new primary language rebuilds the snapshots (SPEC §8.5).
	p := st.Config.Projects[0]
	if _, err = a.Session.UpdateProject(p.ID, project.Input{Name: p.Name, Path: p.Path, Layout: p.Layout, Primary: "de"}); err != nil {
		t.Fatal(err)
	}
	if o, _ = a.Editor.Overview(); o.Languages[0].Code != "de" || o.Unfinished != true {
		t.Errorf("after the primary change: %+v", o)
	}
	if got := readFile(t, filepath.Join(locales, project.SnapshotDir, "de", "common.json")); !strings.Contains(got, `"x": "y"`) {
		t.Errorf("the new primary's snapshot was not rebuilt: %q", got)
	}

	// The literal-dots answer saves keySeparator: false.
	st, err = a.Editor.UseLiteralDots()
	if err != nil || !st.Config.Projects[0].LiteralDots {
		t.Errorf("UseLiteralDots = %+v, %v", st.Config.Projects, err)
	}
}

// An AI chunk is recorded per file: undo in one file leaves the AI's
// writes in the others (SPEC §15.2).
func TestPerFileUndoEntries(t *testing.T) {
	t.Parallel()
	r := newRemote(t)
	a, _, _, _ := gitApp(t, r)
	st := openRepo(t, a)
	locales := filepath.Join(st.ClonePath, "web", "locales")
	writeFile(t, filepath.Join(locales, "en", "nav.json"), `{"home":"Home"}`+"\n")
	writeFile(t, filepath.Join(locales, "de", "nav.json"), `{"home":"Start"}`+"\n")
	if _, err := a.Session.AddProjects([]project.Input{{Path: "web/locales", Layout: project.LayoutNamespaced, Primary: "en"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Editor.Overview(); err != nil {
		t.Fatal(err)
	}
	x, y := "X", "Y"
	_, err := a.Editor.changeWith(a.Session.withRepo, "AI translate of de", undoPerFile, func(_ *repoSession, m *snapshot.Model, w snapshot.Writer) error {
		return m.SetValues(w, "de", []snapshot.Value{{NS: "common", Path: i18n.Path{"title"}, Value: &x}, {NS: "nav", Path: i18n.Path{"home"}, Value: &y}})
	})
	if err != nil {
		t.Fatal(err)
	}
	if res, err := a.Editor.Undo("de", "common"); err != nil || !res.Done {
		t.Fatalf("Undo = %+v, %v", res, err)
	}
	if got := readFile(t, filepath.Join(locales, "de", "common.json")); !strings.Contains(got, `"Hallo"`) {
		t.Errorf("de/common.json after undo = %q, want Hallo back", got)
	}
	if got := readFile(t, filepath.Join(locales, "de", "nav.json")); !strings.Contains(got, `"Y"`) {
		t.Errorf("de/nav.json after undo in common = %q, want the AI's Y kept", got)
	}
}
