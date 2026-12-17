package validate

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Mark7888/open-app-localizer/internal/project"
	"github.com/Mark7888/open-app-localizer/internal/snapshot"
)

func setup(t *testing.T, layout project.Layout, literal bool, files map[string]string) *snapshot.Model {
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
	m, err := snapshot.Load(snapshot.Project{Dir: dir, Layout: layout, Primary: "en", LiteralDots: literal})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// summary is "kind lang key" per problem, for comparing.
func summary(ps []Problem) []string {
	var out []string
	for _, p := range ps {
		out = append(out, string(p.Kind)+" "+p.Lang+" "+p.Key)
	}
	slices.Sort(out)
	return out
}

func TestCheckFlat(t *testing.T) {
	t.Parallel()
	m := setup(t, project.LayoutFlat, false, map[string]string{
		"en.json":    `{"hi":"Hi {{name}}","see":"$t(hi) $t(nope)","n_one":"1","n_other":"{{count}}","list":["a","b"],"num":1,"home.title":"x","home":{"title":"y"}}`,
		"de.json":    `{"hi":"Hallo {{nom}}","see":"$t(hi) $t(nope)","n_one":"1","n_other":"{{count}} n","list":["a","b","c"],"num":"1","home.title":"x","home":{"title":"y"},"extra":"e"}`,
		"ja.json":    `{"hi":null,"see":"$t(hi) $t(nope)","n_one":"x","n_other":"{{count}} y","list":["a","b"],"num":"1","home.title":"x","home":{"title":"y"}}`,
		"pt_BR.json": `{}`, "fr.json": `{`, "notes.md": "",
	})
	got := summary(Check(m))
	want := []string{
		"array_length de list",
		"broken_ref de see",
		"broken_ref en see",
		"broken_ref ja see",
		"extra_plural_form ja n_one",
		"extra_token de extra",
		"invalid_json fr ",
		"invalid_value en num",
		"key_collision de home.title",
		"key_collision en home.title",
		"key_collision ja home.title",
		"layout_mismatch  ",
		"missing_token ja hi",
		"placeholder_mismatch de hi",
		"unknown_language  ",
	}
	if !slices.Equal(got, want) {
		t.Errorf("problems =\n%v\nwant\n%v", got, want)
	}
	for _, p := range Check(m) {
		if (p.Kind == UnknownLanguage || p.Kind == LayoutMismatch) == p.Blocks {
			t.Errorf("%s blocks = %v", p.Kind, p.Blocks)
		}
		if p.Kind == InvalidJSON && (p.Line != 1 || p.Level != Error) {
			t.Errorf("invalid JSON at line %d, level %s", p.Line, p.Level)
		}
	}
	if !Unfinished(m, Check(m)) {
		t.Error("project with blocking problems is not unfinished")
	}
}

func TestCheckLiteralDotsAndIDs(t *testing.T) {
	t.Parallel()
	m := setup(t, project.LayoutFlat, true, map[string]string{
		"en.json": `{"home.title":"x","home":{"title":"y"},"r":"$t(home.title) $t(home.title) $t(gone) $t(gone)"}`,
	})
	ps := Check(m)
	if got, want := summary(ps), []string{"broken_ref en r", "broken_ref en r"}; !slices.Equal(got, want) {
		t.Errorf("problems = %v, want %v", got, want)
	}
	if len(ps) == 2 && ps[0].ID == ps[1].ID {
		t.Errorf("two problems share the ID %q", ps[0].ID)
	}
}

func TestCheckNamespaced(t *testing.T) {
	t.Parallel()
	m := setup(t, project.LayoutNamespaced, false, map[string]string{
		"en/common.json": `{"a":"$t(home:b)","c":"C"}`, "en/home.json": `{"b":"B"}`,
		"de/common.json": `{"a":"$t(home:b)","c":"C"}`, "de/other.json": `{"x":"y"}`,
		".openapplocalizer/en/common.json": `{"a":"$t(home:b)","c":"C"}`, ".openapplocalizer/en/home.json": `{"b":"B"}`,
		".openapplocalizer/de/common.json": `{"a":"$t(home:b)","c":"C"}`,
	})
	got := summary(Check(m))
	want := []string{"broken_ref de a", "extra_namespace de ", "missing_token de b"}
	if !slices.Equal(got, want) {
		t.Errorf("problems = %v, want %v", got, want)
	}
}

func TestUnfinished(t *testing.T) {
	t.Parallel()
	clean := setup(t, project.LayoutFlat, false, map[string]string{
		"en.json": `{"a":"A"}`, ".openapplocalizer/en.json": `{"a":"A"}`,
		"de.json": `{"a":"B"}`, ".openapplocalizer/de.json": `{"a":"B"}`,
	})
	if Unfinished(clean, Check(clean)) {
		t.Error("a clean project is unfinished")
	}
	changed := setup(t, project.LayoutFlat, false, map[string]string{
		"en.json": `{"a":"A2"}`, ".openapplocalizer/en.json": `{"a":"A"}`,
	})
	if !Unfinished(changed, Check(changed)) {
		t.Error("a changed primary is not unfinished")
	}
	if p := Missing("x/y"); p.Kind != ProjectMissing || !p.Blocks || p.Level != Error {
		t.Errorf("Missing = %+v", p)
	}
}

func TestPluralFormsMayDifferInCount(t *testing.T) {
	t.Parallel()
	m := setup(t, project.LayoutFlat, false, map[string]string{
		"en.json": `{"n_one":"One file","n_other":"{{count}} files <b>!</b>"}`,
		"ru.json": `{"n_one":"{{count}} файл","n_few":"{{count}} файла","n_many":"{{count}} файлов","n_other":"{{count}} файла"}`,
	})
	got := summary(Check(m))
	want := []string{"placeholder_mismatch ru n_few", "placeholder_mismatch ru n_many", "placeholder_mismatch ru n_other"}
	if !slices.Equal(got, want) {
		t.Errorf("problems = %v, want %v (only the missing <b> tags)", got, want)
	}
}
