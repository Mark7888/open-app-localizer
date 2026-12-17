package editor

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Mark7888/open-app-localizer/internal/project"
	"github.com/Mark7888/open-app-localizer/internal/snapshot"
	"github.com/Mark7888/open-app-localizer/internal/validate"
)

func setup(t *testing.T, layout project.Layout, files map[string]string) *snapshot.Model {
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

func TestMergeKeys(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		sources [][]string
		want    []string
	}{
		{"one source", [][]string{{"a", "b"}}, []string{"a", "b"}},
		{"extra after its predecessor", [][]string{{"a", "b", "c"}, {"a", "x", "c"}}, []string{"a", "x", "b", "c"}},
		{"extra first", [][]string{{"a", "b"}, {"x", "a"}}, []string{"x", "a", "b"}},
		{"plural forms in order", [][]string{{"n_one", "n_other", "t"}, {}, {"n_one", "n_few", "n_many", "n_other", "t"}}, []string{"n_one", "n_few", "n_many", "n_other", "t"}},
		{"deleted key keeps its place", [][]string{{"a", "c"}, {"a", "b", "c"}}, []string{"a", "b", "c"}},
		{"no duplicates", [][]string{{"a", "a"}, {"a"}, nil}, []string{"a"}},
	} {
		if got := MergeKeys(tc.sources...); !slices.Equal(got, tc.want) {
			t.Errorf("%s: MergeKeys = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// line is a row as "depth key left|right" with each side's kind and
// state, "-" for a placeholder.
func line(r Row) string {
	side := func(c *Cell) string {
		if c == nil {
			return "-"
		}
		s := c.Kind + ":" + string(c.State)
		if c.Kind == "string" || c.Kind == "invalid" {
			s += "=" + c.Value
		}
		if c.Previous != nil {
			s += "(" + *c.Previous + ")"
		}
		return s
	}
	return strings.Repeat(" ", r.Depth) + r.Key + " " + side(r.Left) + " | " + side(r.Right)
}

func TestBuildViewAlignsRows(t *testing.T) {
	t.Parallel()
	m := setup(t, project.LayoutFlat, map[string]string{
		"en.json":                   `{"title":"Hi","n_one":"1","n_other":"n","nav":{"home":"Home"},"new":"New"}`,
		".openapplocalizer/en.json": `{"title":"Hello","n_one":"1","n_other":"n","nav":{"home":"Home","old":"Old"}}`,
		"pl.json":                   `{"title":"Cześć","n_one":"1","n_few":"f","n_many":"m","n_other":null,"nav":{"home":"Dom"},"extra":"E"}`,
		".openapplocalizer/pl.json": `{"title":"Hej","n_one":"1","n_few":"f","n_many":"m","n_other":"o","nav":{"home":"Dom","old":"Stary"}}`,
	})
	v, err := BuildView(m, "pl", validate.Check(m))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range v.Rows {
		got = append(got, line(r))
	}
	want := []string{
		"title string:changed=Hi(Hello) | string:changed=Cześć(Hej)",
		"n_one string:unchanged=1 | string:unchanged=1",
		"n_few - | string:unchanged=f",
		"n_many - | string:unchanged=m",
		"n_other string:unchanged=n | null:missing(o)",
		"nav object:unchanged | object:unchanged",
		" home string:unchanged=Home | string:unchanged=Dom",
		" old string:deleted=Old(Old) | string:deleted=Stary(Stary)",
		// An extra key sits after the key it follows in its own file.
		"extra - | string:added=E",
		"new string:added=New | -",
	}
	if !slices.Equal(got, want) {
		t.Errorf("rows =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	byKey := map[string]Row{}
	for _, r := range v.Rows {
		byKey[r.Dotted] = r
	}
	if r := byKey["nav.home"]; r.Parent != byKey["nav"].ID || r.Kind != RowToken || byKey["nav"].Kind != RowNode {
		t.Errorf("nav.home parent/kind wrong: %+v", r)
	}
	if r := byKey["n_few"]; r.Plural != "few" {
		t.Errorf("n_few plural = %q", r.Plural)
	}
	if r := byKey["new"]; len(r.RightProblems) != 1 || r.RightProblems[0].Level != validate.Warning {
		t.Errorf("new: right problems = %+v, want the missing-token warning", r.RightProblems)
	}
	if r := byKey["new"]; r.Right != nil || r.Left.Present != true {
		t.Errorf("new: %+v", r)
	}
	if r := byKey["nav.old"]; r.Left.Present {
		t.Error("a deleted token is not present")
	}
}

func TestBuildViewPrimarySelected(t *testing.T) {
	t.Parallel()
	m := setup(t, project.LayoutFlat, map[string]string{"en.json": `{"a":"A"}`, "de.json": `{"a":"B","x":"y"}`})
	v, err := BuildView(m, "en", validate.Check(m))
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Rows) != 1 || v.Rows[0].Right != nil || len(v.RightFiles) != 0 {
		t.Errorf("primary view = %+v, want only the primary's rows and no right side", v)
	}
	if _, err := BuildView(m, "xx", nil); err == nil {
		t.Error("BuildView of an unknown language did not fail")
	}
}

func TestBuildViewNamespacedAndInvalid(t *testing.T) {
	t.Parallel()
	m := setup(t, project.LayoutNamespaced, map[string]string{
		"en/common.json": `{"a":"A"}`, "en/home.json": `{"b":"B"}`,
		"de/common.json": `{"a":`, "de/extra.json": `{"x":"X"}`,
	})
	v, err := BuildView(m, "de", validate.Check(m))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range v.Rows {
		got = append(got, string(r.Kind)+" "+line(r))
	}
	want := []string{
		"namespace common object:unchanged | object:unchanged",
		"token  a string:added=A | -",
		"namespace home object:unchanged | -",
		"token  b string:added=B | -",
		"namespace extra - | object:unchanged",
		"token  x - | string:added=X",
	}
	if !slices.Equal(got, want) {
		t.Errorf("rows =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if !v.RightFiles[0].ReadOnly || v.RightFiles[0].Error == "" {
		t.Errorf("de/common.json should be read-only with its error: %+v", v.RightFiles[0])
	}
	if len(v.Rows[0].RightProblems) != 1 {
		t.Errorf("namespace row should carry the invalid-JSON error: %+v", v.Rows[0].RightProblems)
	}
}

func TestBuildOverview(t *testing.T) {
	t.Parallel()
	m := setup(t, project.LayoutFlat, map[string]string{
		"en.json": `{"a.b":"x","a":{"b":"y"}}`, ".openapplocalizer/en.json": `{"a.b":"x","a":{"b":"y"}}`,
		"de.json": `{"a.b":"x"}`, "pt_BR.json": `{}`,
	})
	o := BuildOverview(m, validate.Check(m))
	if len(o.Languages) != 2 || !o.Languages[0].Primary || o.Languages[1].File != "de.json" || o.Languages[1].Name != "German" {
		t.Errorf("languages = %+v", o.Languages)
	}
	if de := o.Languages[1]; de.Counts.Added != 1 || de.Counts.Missing != 1 || de.Warnings != 1 {
		t.Errorf("de entry = %+v", de)
	}
	if !o.Collision || !o.Unfinished || len(o.Strays) != 1 || !o.Strays[0].UnknownLanguage {
		t.Errorf("overview = %+v", o)
	}
}
