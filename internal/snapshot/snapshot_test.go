package snapshot

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Mark7888/open-app-localizer/internal/i18n"
	"github.com/Mark7888/open-app-localizer/internal/project"
)

// writeFiles creates files (path → content) under dir.
func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for p, content := range files {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func read(t *testing.T, dir, p string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func load(t *testing.T, dir string, layout project.Layout) *Model {
	t.Helper()
	m, err := Load(Project{Dir: dir, Layout: layout, Primary: "en"})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return m
}

// recorder is a Writer that writes to disk and remembers what it wrote.
type recorder struct {
	wrote, removed []string
}

func (r *recorder) WriteFile(p string, data []byte) error {
	r.wrote = append(r.wrote, p)
	return DiskWriter{}.WriteFile(p, data)
}

func (r *recorder) Remove(p string) error {
	r.removed = append(r.removed, p)
	return DiskWriter{}.Remove(p)
}

func TestLoadFlat(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"en.json": "{\n\t\"a\": \"A\"\n}\n", "de.json": `{"a":"A-de"}`, "pt_BR.json": `{}`,
		"notes.txt": "x", "sub/x.json": "{}", ".hidden": "", "fr.json": `{"a":`,
		".openapplocalizer/en.json": `{"a":"A"}`,
	})
	m := load(t, dir, project.LayoutFlat)
	var codes []string
	for _, l := range m.Languages {
		codes = append(codes, l.Code)
	}
	if want := []string{"en", "de", "fr"}; !slices.Equal(codes, want) {
		t.Errorf("languages = %v, want %v", codes, want)
	}
	if m.Format.Indent != "\t" {
		t.Errorf("format indent = %q, want a tab (from the primary)", m.Format.Indent)
	}
	if f := m.File("fr", ""); !errors.Is(f.Err, i18n.ErrSyntax) || f.Tree != nil {
		t.Errorf("fr.json: err %v, want a syntax error", f.Err)
	}
	if m.File("en", "").Snap == nil || m.File("de", "").Snap != nil {
		t.Error("snapshots not loaded as they are on disk")
	}
	var strays []string
	for _, s := range m.Strays {
		strays = append(strays, s.Rel)
		if s.Rel == "pt_BR.json" && !s.UnknownLanguage {
			t.Error("pt_BR.json should be an unknown language")
		}
	}
	slices.Sort(strays)
	if want := []string{"notes.txt", "pt_BR.json", "sub/"}; !slices.Equal(strays, want) {
		t.Errorf("strays = %v, want %v", strays, want)
	}
}

func TestLoadNamespaced(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"en/common.json": `{"a":"A"}`, "en/home.json": `{"b":"B"}`,
		"de/common.json": `{"a":"A-de"}`, "de/extra.json": `{}`, "de/readme.md": "",
		"pt_BR/common.json": `{}`, "top.json": `{}`,
	})
	m := load(t, dir, project.LayoutNamespaced)
	if want := []string{"common", "home"}; !slices.Equal(m.Namespaces, want) {
		t.Errorf("namespaces = %v, want %v", m.Namespaces, want)
	}
	de := m.Language("de")
	var nss []string
	for _, f := range de.Files {
		nss = append(nss, f.NS+":"+boolStr(f.Exists))
	}
	if want := []string{"common:yes", "home:no", "extra:yes"}; !slices.Equal(nss, want) {
		t.Errorf("de files = %v, want %v", nss, want)
	}
	if len(m.Strays) != 3 {
		t.Errorf("strays = %+v, want de/readme.md, pt_BR/ and top.json", m.Strays)
	}
}

func boolStr(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func TestClassify(t *testing.T) {
	t.Parallel()
	s := i18n.NewString
	for _, tc := range []struct {
		cur, snap *i18n.Node
		want      State
	}{
		{s("a"), s("a"), Unchanged},
		{s("a"), nil, Added},
		{s("a"), s("b"), Changed},
		{nil, s("b"), Deleted},
		{i18n.NewNull(), s("b"), Missing},
		{i18n.NewNull(), nil, Missing},
		{nil, nil, Unchanged},
	} {
		if got := Classify(tc.cur, tc.snap); got != tc.want {
			t.Errorf("Classify(%v, %v) = %s, want %s", tc.cur, tc.snap, got, tc.want)
		}
	}
}

func TestBaselineFirstSetup(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"en.json": "{\n    \"title\": \"Hi\",\n    \"gone\": null,\n    \"items_one\": \"1 item\",\n    \"items_other\": \"{{count}} items\",\n    \"nav\": {\"home\": \"Home\", \"about\": \"About\"}\n}\n",
		"de.json": `{"extra":"Extra","nav":{"about":"Über"},"title":"Hallo","items_one":"1 Ding","items_other":"Dinge","items_many":"x"}`,
		"pl.json": `{"title":"Cześć"}`,
	})
	m := load(t, dir, project.LayoutFlat)
	w := &recorder{}
	wrote, err := m.Baseline(w)
	if err != nil || !wrote {
		t.Fatalf("Baseline = %v, %v", wrote, err)
	}
	if got, want := read(t, dir, ".openapplocalizer/en.json"), "{\n    \"title\": \"Hi\",\n    \"items_one\": \"1 item\",\n    \"items_other\": \"{{count}} items\",\n    \"nav\": {\n        \"home\": \"Home\",\n        \"about\": \"About\"\n    }\n}\n"; got != want {
		t.Errorf("primary snapshot =\n%s\nwant\n%s", got, want)
	}
	// German: missing nav.home becomes null at the primary's position, the
	// extra key and the extra plural form stay out of the snapshot. A null
	// in the primary is a token too: the translation needs it.
	if got, want := read(t, dir, "de.json"), "{\n    \"title\": \"Hallo\",\n    \"gone\": null,\n    \"items_one\": \"1 Ding\",\n    \"items_other\": \"Dinge\",\n    \"nav\": {\n        \"home\": null,\n        \"about\": \"Über\"\n    },\n    \"extra\": \"Extra\",\n    \"items_many\": \"x\"\n}\n"; got != want {
		t.Errorf("de.json =\n%s\nwant\n%s", got, want)
	}
	if got, want := oneLine(read(t, dir, ".openapplocalizer/de.json")), `{"title": "Hallo","items_one": "1 Ding","items_other": "Dinge","nav": {"about": "Über"}}`; got != want {
		t.Errorf("de snapshot = %s, want %s", got, want)
	}
	// Polish needs four plural forms.
	if got, want := oneLine(read(t, dir, "pl.json")), `{"title": "Cześć","gone": null,"items_one": null,"items_few": null,"items_many": null,"items_other": null,"nav": {"home": null,"about": null}}`; got != want {
		t.Errorf("pl.json = %s, want %s", got, want)
	}
	states := map[string]State{}
	for _, tk := range m.File("de", "").Tokens() {
		states[tk.Path.Dotted()] = tk.State
	}
	for k, want := range map[string]State{"title": Unchanged, "nav.home": Missing, "extra": Added, "items_many": Added} {
		if states[k] != want {
			t.Errorf("de %s = %s, want %s", k, states[k], want)
		}
	}
	if c := m.Counts("de"); c.Added != 2 || c.Missing != 2 || c.Changed != 0 {
		t.Errorf("de counts = %+v", c)
	}

	// A second baseline has nothing left to do.
	m2 := load(t, dir, project.LayoutFlat)
	if wrote, err := m2.Baseline(&recorder{}); wrote || err != nil {
		t.Errorf("second Baseline = %v, %v, want nothing written", wrote, err)
	}
}

func oneLine(s string) string {
	s = strings.ReplaceAll(s, "\n", "")
	for strings.Contains(s, "  ") {
		s = strings.ReplaceAll(s, "  ", "")
	}
	return s
}

func TestBaselineOnlyNewLanguage(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"en.json": `{"a":"A","b":"B2"}`, ".openapplocalizer/en.json": `{"a":"A","b":"B"}`,
		"de.json": `{"a":"x"}`, ".openapplocalizer/de.json": `{"a":"y"}`,
		"fr.json": `{"a":"fr"}`,
	})
	m := load(t, dir, project.LayoutFlat)
	w := &recorder{}
	if _, err := m.Baseline(w); err != nil {
		t.Fatal(err)
	}
	for _, p := range w.wrote {
		if strings.Contains(p, "de.json") || strings.HasSuffix(p, filepath.Join(".openapplocalizer", "en.json")) {
			t.Errorf("baseline touched %s, which has a snapshot", p)
		}
	}
	if got := oneLine(read(t, dir, "fr.json")); got != `{"a": "fr","b": null}` {
		t.Errorf("fr.json = %s", got)
	}
	// The primary's own pending change is untouched.
	if st := m.File("en", "").Tokens()[1].State; st != Changed {
		t.Errorf("en b = %s, want changed", st)
	}
}

func TestApproveAndRevert(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"en.json": `{"a":"A","b":"B","c":"C"}`, ".openapplocalizer/en.json": `{"a":"A","b":"B","c":"C","old":"Old"}`,
		"de.json": `{"a":"A2","c":"C","new":"N","num":5}`, ".openapplocalizer/de.json": `{"a":"A1","b":"Bde","c":"C"}`,
	})
	m := load(t, dir, project.LayoutFlat)
	w := &recorder{}
	p := func(k string) i18n.Path { return i18n.Path{k} }

	// Changed: approve copies the value into the snapshot.
	if err := m.Approve(w, "de", "", p("a")); err != nil {
		t.Fatal(err)
	}
	if got := oneLine(read(t, dir, ".openapplocalizer/de.json")); got != `{"a": "A2","b": "Bde","c": "C"}` {
		t.Errorf("after approve a: snapshot %s", got)
	}
	// A translation deleted while the primary still has it becomes null;
	// the snapshot keeps the old value.
	if err := m.Approve(w, "de", "", p("b")); err != nil {
		t.Fatal(err)
	}
	if got := oneLine(read(t, dir, "de.json")); got != `{"a": "A2","b": null,"c": "C","new": "N","num": 5}` {
		t.Errorf("after approving the deletion of b: %s", got)
	}
	if tk := find(m.File("de", ""), "b"); tk.State != Missing || tk.Snap.Str != "Bde" {
		t.Errorf("b = %+v, want missing with the old snapshot value", tk)
	}
	// Approving a number fails.
	if err := m.Approve(w, "de", "", p("num")); !errors.Is(err, ErrInvalidValue) {
		t.Errorf("approve num: err = %v, want ErrInvalidValue", err)
	}
	// Reverting an addition removes it.
	if err := m.Revert(w, "de", "", p("new")); err != nil {
		t.Fatal(err)
	}
	if find(m.File("de", ""), "new").Path != nil {
		t.Error("new still there after revert")
	}
	// The primary: approving a deletion removes it from the snapshot.
	if err := m.Approve(w, "en", "", p("old")); err != nil {
		t.Fatal(err)
	}
	if got := oneLine(read(t, dir, ".openapplocalizer/en.json")); got != `{"a": "A","b": "B","c": "C"}` {
		t.Errorf("en snapshot = %s", got)
	}
}

func TestRevertDeletionRestoresPrimaryPosition(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"en.json": `{"a":"A","b":"B","c":"C"}`, ".openapplocalizer/en.json": `{"a":"A","b":"B","c":"C"}`,
		"de.json": `{"a":"a","c":"c"}`, ".openapplocalizer/de.json": `{"a":"a","b":"b","c":"c"}`,
	})
	m := load(t, dir, project.LayoutFlat)
	if err := m.Revert(&recorder{}, "de", "", i18n.Path{"b"}); err != nil {
		t.Fatal(err)
	}
	if got := oneLine(read(t, dir, "de.json")); got != `{"a": "a","b": "b","c": "c"}` {
		t.Errorf("de.json = %s, want b back between a and c", got)
	}
}

func find(f *File, key string) Token {
	for _, tk := range f.Tokens() {
		if tk.Path.Dotted() == key {
			return tk
		}
	}
	return Token{}
}

func TestLanguageLevelOps(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"en.json": `{"a":"A","b":"B"}`, ".openapplocalizer/en.json": `{"a":"A","b":"B"}`,
		"de.json": `{"a":"x","b":"y","c":"z"}`, ".openapplocalizer/de.json": `{"a":"1","b":"y"}`,
	})
	m := load(t, dir, project.LayoutFlat)
	if err := m.RevertLanguage(&recorder{}, "de"); err != nil {
		t.Fatal(err)
	}
	if got := oneLine(read(t, dir, "de.json")); got != `{"a": "1","b": "y"}` {
		t.Errorf("after RevertLanguage: %s", got)
	}
	writeFiles(t, dir, map[string]string{"de.json": `{"a":"new","b":"y","c":"z"}`})
	m = load(t, dir, project.LayoutFlat)
	if err := m.ApproveLanguage(&recorder{}, "de"); err != nil {
		t.Fatal(err)
	}
	if m.HasChanges() {
		t.Error("changes left after ApproveLanguage")
	}
}

func TestSetValueFollowsPrimary(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"en.json":     "{\n\t\"a\": \"A\",\n\t\"list\": [\"x\", \"y\"],\n\t\"z\": \"Z\"\n}",
		"de.json":     `{"z":"Zet"}`,
		"broken.json": `{`,
	})
	m := load(t, dir, project.LayoutFlat)
	v := "Ypsilon <b>&</b> ö"
	if err := m.SetValue(&recorder{}, "de", "", i18n.Path{"list", "1"}, &v); err != nil {
		t.Fatal(err)
	}
	if err := m.SetValue(&recorder{}, "de", "", i18n.Path{"a"}, nil); err != nil {
		t.Fatal(err)
	}
	want := "{\n\t\"a\": null,\n\t\"list\": [\n\t\tnull,\n\t\t\"Ypsilon <b>&</b> ö\"\n\t],\n\t\"z\": \"Zet\"\n}"
	if got := read(t, dir, "de.json"); got != want {
		t.Errorf("de.json =\n%s\nwant\n%s", got, want)
	}
}

func TestReadOnlyInvalidFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"en.json": `{"a":"A"}`, "de.json": `{"a":`})
	m := load(t, dir, project.LayoutFlat)
	v := "x"
	if err := m.SetValue(&recorder{}, "de", "", i18n.Path{"a"}, &v); !errors.Is(err, ErrReadOnly) {
		t.Errorf("SetValue on invalid JSON: err = %v, want ErrReadOnly", err)
	}
	if _, err := m.Baseline(&recorder{}); err != nil {
		t.Fatal(err)
	}
	if got := read(t, dir, "de.json"); got != `{"a":` {
		t.Errorf("baseline rewrote an invalid file: %q", got)
	}
}

func TestAddAndRemoveLanguage(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"en/common.json": `{"a":"A","n_one":"one","n_other":"many"}`, "en/home.json": `{"b":"B"}`,
		".openapplocalizer/en/common.json": `{"a":"A","n_one":"one","n_other":"many"}`, ".openapplocalizer/en/home.json": `{"b":"B"}`,
	})
	m := load(t, dir, project.LayoutNamespaced)
	w := &recorder{}
	if err := m.AddLanguage(w, "ja"); err != nil {
		t.Fatal(err)
	}
	if got := oneLine(read(t, dir, "ja/common.json")); got != `{"a": null,"n_other": null}` {
		t.Errorf("ja/common.json = %s", got)
	}
	if got := oneLine(read(t, dir, ".openapplocalizer/ja/home.json")); got != `{}` {
		t.Errorf("ja snapshot = %s, want {}", got)
	}
	if err := m.AddLanguage(w, "ja"); !errors.Is(err, ErrLanguageExists) {
		t.Errorf("adding twice: err = %v", err)
	}
	if err := m.AddLanguage(w, "pt_BR"); !errors.Is(err, i18n.ErrInvalidCode) {
		t.Errorf("adding pt_BR: err = %v", err)
	}
	// A reload sees the empty snapshot and does not baseline again.
	if wrote, _ := load(t, dir, project.LayoutNamespaced).Baseline(&recorder{}); wrote {
		t.Error("baseline ran for a language added with an empty snapshot")
	}
	if err := m.RemoveLanguage(w, "en"); !errors.Is(err, ErrPrimary) {
		t.Errorf("removing the primary: err = %v", err)
	}
	if err := m.RemoveLanguage(w, "ja"); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"ja", ".openapplocalizer/ja"} {
		if _, err := os.Stat(filepath.Join(dir, p)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s still exists", p)
		}
	}
	if m.Language("ja") != nil {
		t.Error("ja still in the model")
	}
}

func TestRebuildBaseline(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"en.json": `{"a":"A","b":"B"}`, ".openapplocalizer/en.json": `{"a":"old"}`,
		"de.json": `{"a":"Ade"}`, ".openapplocalizer/de.json": `{"a":"x"}`,
	})
	m, err := Load(Project{Dir: dir, Layout: project.LayoutFlat, Primary: "de"})
	if err != nil {
		t.Fatal(err)
	}
	if err := m.RebuildBaseline(&recorder{}); err != nil {
		t.Fatal(err)
	}
	if got := oneLine(read(t, dir, ".openapplocalizer/de.json")); got != `{"a": "Ade"}` {
		t.Errorf("new primary snapshot = %s", got)
	}
	if got := oneLine(read(t, dir, ".openapplocalizer/en.json")); got != `{"a": "A"}` {
		t.Errorf("en snapshot = %s", got)
	}
	if find(m.File("en", ""), "b").State != Added {
		t.Error("b, which the new primary lacks, should be added (unknown)")
	}
}
