package resolve

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/Mark7888/open-app-localizer/internal/config"
	"github.com/Mark7888/open-app-localizer/internal/i18n"
	"github.com/Mark7888/open-app-localizer/internal/project"
	"github.com/Mark7888/open-app-localizer/internal/snapshot"
	"github.com/Mark7888/open-app-localizer/internal/validate"
)

func load(t *testing.T, layout project.Layout, files map[string]string) *snapshot.Model {
	t.Helper()
	dir := t.TempDir()
	for p, content := range files {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m, err := snapshot.Load(snapshot.Project{Dir: dir, Layout: layout, Primary: "en"})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func compute(m *snapshot.Model, s config.SessionState) State {
	return Compute(m, validate.Check(m), s)
}

func TestSimilarity(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		a, b string
		want float64
	}{
		{"", "", 1},
		{"abc", "abc", 1},
		{"abc", "", 0},
		{"kitten", "sitting", 1 - 3.0/7},
		{"Save changes", "Save changes!", 1 - 1.0/13},
		{"Grüße", "Grüsse", 1 - 2.0/6},
	} {
		if got := Similarity(tc.a, tc.b); math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("Similarity(%q, %q) = %v, want %v", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestStepperOrder(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		files map[string]string
		want  Step
	}{
		{"clean", map[string]string{
			"en.json": `{"a":"A"}`, ".openapplocalizer/en.json": `{"a":"A"}`,
			"de.json": `{"a":"a"}`, ".openapplocalizer/de.json": `{"a":"a"}`,
		}, StepApply},
		{"translation fixed", map[string]string{
			"en.json": `{"a":"A","b":"B2"}`, ".openapplocalizer/en.json": `{"a":"A","b":"B"}`,
			"de.json": `{"a":"fixed","b":"b"}`, ".openapplocalizer/de.json": `{"a":"a","b":"b"}`,
		}, StepChanges},
		{"rename", map[string]string{
			"en.json": `{"new":"A"}`, ".openapplocalizer/en.json": `{"old":"A"}`,
			"de.json": `{"old":"a"}`, ".openapplocalizer/de.json": `{"old":"a"}`,
		}, StepRenames},
		{"deletion", map[string]string{
			"en.json": `{}`, ".openapplocalizer/en.json": `{"old":"A"}`,
			"de.json": `{"old":"a"}`, ".openapplocalizer/de.json": `{"old":"a"}`,
		}, StepDeletions},
		{"addition", map[string]string{
			"en.json": `{"a":"A","b":"B"}`, ".openapplocalizer/en.json": `{"a":"A"}`,
			"de.json": `{"a":"a"}`, ".openapplocalizer/de.json": `{"a":"a"}`,
		}, StepTranslations},
		{"invalid value", map[string]string{
			"en.json": `{"a":5}`, ".openapplocalizer/en.json": `{}`,
		}, StepTranslations},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			st := compute(load(t, project.LayoutFlat, tc.files), config.SessionState{})
			if st.Current != tc.want {
				t.Errorf("Current = %d, want %d (%+v)", st.Current, tc.want, st)
			}
			if (st.Current == StepApply) != st.CanApply {
				t.Errorf("CanApply = %v at step %d", st.CanApply, st.Current)
			}
			for _, s := range st.Steps {
				if s.Step == st.Current && s.Status != Current {
					t.Errorf("step %d status = %s, want current", s.Step, s.Status)
				}
			}
		})
	}
}

func TestFilledTranslationsAreStep4(t *testing.T) {
	t.Parallel()
	m := load(t, project.LayoutFlat, map[string]string{
		"en.json": `{"a":"A","b":"B"}`, ".openapplocalizer/en.json": `{"a":"A","b":"B"}`,
		"de.json": `{"a":"neu","b":null}`, ".openapplocalizer/de.json": `{"a":"alt","b":"b"}`,
	})
	s := config.SessionState{Filled: []config.TokenRef{{Lang: "de", Path: i18n.Path{"a"}.ID()}}}
	st := compute(m, s)
	if st.Current != StepTranslations || st.ToApprove != 1 || st.Missing != 1 || len(st.Changes) != 0 {
		t.Errorf("state = %+v, want step 4 with one to approve and one missing", st)
	}
	st = compute(m, config.SessionState{})
	if st.Current != StepChanges || len(st.Changes) != 1 || st.Changes[0].Count != 1 {
		t.Errorf("without the session: %+v, want step 1", st)
	}
}

func TestRenameCandidates(t *testing.T) {
	t.Parallel()
	m := load(t, project.LayoutNamespaced, map[string]string{
		"en/common.json":                     `{"pages":{"home":{"title":"Home"}},"x":"Same","y":"Same","save":"Save all changes!"}`,
		"en/settings.json":                   `{"moved":"Settings page"}`,
		".openapplocalizer/en/common.json":   `{"home":{"title":"Home"},"a":"Same","b":"Same","store":"Save all changes","unrelated":"Something else","page":"Settings page"}`,
		".openapplocalizer/en/settings.json": `{}`,
	})
	st := compute(m, config.SessionState{})
	byKey := map[string]Rename{}
	for _, r := range st.Renames {
		byKey[r.Key] = r
	}
	if r := byKey["home.title"]; len(r.Candidates) != 1 || r.Candidates[0].Key != "pages.home.title" || !r.Candidates[0].Exact || r.Suggested != 0 {
		t.Errorf("restructure row = %+v", r)
	}
	if r := byKey["store"]; len(r.Candidates) != 1 || r.Candidates[0].Exact || r.Candidates[0].Key != "save" {
		t.Errorf("rename + change row = %+v", r)
	}
	if r := byKey["page"]; len(r.Candidates) != 1 || !r.Candidates[0].Moved {
		t.Errorf("moved row = %+v", r)
	}
	// Two removed and two added keys with one value: each row gets its own
	// preselection, the closer path first.
	a, b := byKey["a"], byKey["b"]
	if len(a.Candidates) != 2 || len(b.Candidates) != 2 || a.Suggested < 0 || b.Suggested < 0 ||
		a.Candidates[a.Suggested].Key == b.Candidates[b.Suggested].Key {
		t.Errorf("multi-match rows a = %+v, b = %+v", a, b)
	}
	if len(st.Deletions) != 1 || st.Deletions[0].Key != "unrelated" {
		t.Errorf("deletions = %+v, want only unrelated", st.Deletions)
	}
	if st.Current != StepRenames {
		t.Errorf("Current = %d", st.Current)
	}

	// A declined pair is not suggested again; the removed key goes to step 3.
	s := config.SessionState{Declined: []config.RenamePair{{
		From: config.TokenRef{NS: "common", Path: i18n.Path{"store"}.ID()},
		To:   config.TokenRef{NS: "common", Path: i18n.Path{"save"}.ID()},
	}}}
	st = compute(m, s)
	for _, r := range st.Renames {
		if r.Key == "store" {
			t.Errorf("declined row still listed: %+v", r)
		}
	}
	if len(st.Deletions) != 2 {
		t.Errorf("deletions after declining = %+v", st.Deletions)
	}
}

func TestSummarizeAndMessage(t *testing.T) {
	t.Parallel()
	before := map[string]string{Key("", "a"): "A", Key("", "old"): "O", Key("", "gone"): "G", Key("", "c"): "C"}
	after := map[string]string{Key("", "a"): "A", Key("", "new"): "O", Key("", "c"): "C2", Key("", "x"): "X", Key("", "y"): "Y"}
	renames := []config.RenamePair{{From: config.TokenRef{Path: "old"}, To: config.TokenRef{Path: "new"}}}
	s := Summarize(before, after, renames, []string{"fr", "de", "ja", "de"})
	if s.Added != 2 || s.Changed != 1 || s.Renamed != 1 || s.Deleted != 1 {
		t.Errorf("summary = %+v", s)
	}
	for _, tc := range []struct {
		project string
		scoped  bool
		s       Summary
		want    string
	}{
		{"web", true, s, "i18n(web): add 2 keys, change 1, rename 1, delete 1; update de, fr, ja"},
		{"web", false, Summary{Added: 1}, "i18n: add 1 key"},
		{"web", false, Summary{Deleted: 3}, "i18n: delete 3 keys"},
		{"app", true, Summary{Languages: []string{"de"}}, "i18n(app): update de"},
		{"", false, Summary{}, "i18n: update snapshots"},
	} {
		if got := CommitMessage(tc.project, tc.scoped, tc.s); got != tc.want {
			t.Errorf("CommitMessage(%+v) = %q, want %q", tc.s, got, tc.want)
		}
	}
}
