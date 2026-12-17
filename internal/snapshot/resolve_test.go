package snapshot

import (
	"strings"
	"testing"

	"github.com/Mark7888/open-app-localizer/internal/i18n"
	"github.com/Mark7888/open-app-localizer/internal/project"
)

func TestRenameKeepsValues(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"en.json": `{"a":"A","pages":{"home":{"title":"Home"}},"z":"Z"}`, ".openapplocalizer/en.json": `{"a":"A","home":{"title":"Home"},"z":"Z"}`,
		"de.json": `{"a":"a","home":{"title":"Start"},"z":"z"}`, ".openapplocalizer/de.json": `{"a":"a","home":{"title":"Start"},"z":"z"}`,
	})
	m := load(t, dir, project.LayoutFlat)
	if err := m.Rename(&recorder{}, Ref{Path: i18n.Path{"home", "title"}}, Ref{Path: i18n.Path{"pages", "home", "title"}}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ file, want string }{
		{"de.json", `{"a": "a","pages": {"home": {"title": "Start"}},"z": "z"}`},
		{".openapplocalizer/de.json", `{"a": "a","pages": {"home": {"title": "Start"}},"z": "z"}`},
		{".openapplocalizer/en.json", `{"a": "A","pages": {"home": {"title": "Home"}},"z": "Z"}`},
	} {
		if got := oneLine(read(t, dir, tc.file)); got != tc.want {
			t.Errorf("%s = %s, want %s", tc.file, got, tc.want)
		}
	}
	if m.HasChanges() {
		t.Error("changes left after an exact rename")
	}
}

func TestRenamePluralAndAcrossNamespaces(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"en/common.json": `{"x":"X"}`, "en/settings.json": `{"things_one":"1 thing","things_other":"{{count}} things"}`,
		".openapplocalizer/en/common.json":   `{"x":"X","items_one":"1 item","items_other":"{{count}} items"}`,
		".openapplocalizer/en/settings.json": `{}`,
		"ru/common.json":                     `{"x":"x","items_one":"o","items_few":"f","items_many":"m","items_other":"t"}`,
		"ru/settings.json":                   `{}`,
		".openapplocalizer/ru/common.json":   `{"x":"x","items_one":"o","items_few":"f","items_many":"m","items_other":"t"}`,
		".openapplocalizer/ru/settings.json": `{}`,
	})
	m := load(t, dir, project.LayoutNamespaced)
	if err := m.Rename(&recorder{}, Ref{NS: "common", Path: i18n.Path{"items_one"}}, Ref{NS: "settings", Path: i18n.Path{"things_one"}}); err != nil {
		t.Fatal(err)
	}
	want := `{"things_one": "o","things_few": "f","things_many": "m","things_other": "t"}`
	if got := oneLine(read(t, dir, "ru/settings.json")); got != want {
		t.Errorf("ru/settings.json = %s, want %s", got, want)
	}
	if got := oneLine(read(t, dir, "ru/common.json")); got != `{"x": "x"}` {
		t.Errorf("ru/common.json = %s", got)
	}
	// The whole group moved in the primary snapshot too: one confirm.
	if got := oneLine(read(t, dir, ".openapplocalizer/en/settings.json")); got != `{"things_one": "1 item","things_other": "{{count}} items"}` {
		t.Errorf("en settings snapshot = %s", got)
	}
}

func TestAcceptDeletionAndDeleteKey(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"en.json": `{"a":"A"}`, ".openapplocalizer/en.json": `{"a":"A","n_one":"1","n_other":"n","gone":"G"}`,
		"ru.json":                   `{"a":"a","n_one":"1","n_few":"f","n_many":"m","n_other":"n","gone":"g","extra":"e"}`,
		".openapplocalizer/ru.json": `{"a":"a","n_one":"1","n_few":"f","n_many":"m","n_other":"n","gone":"g"}`,
	})
	m := load(t, dir, project.LayoutFlat)
	w := &recorder{}
	if err := m.AcceptDeletion(w, Ref{Path: i18n.Path{"gone"}}); err != nil {
		t.Fatal(err)
	}
	if err := m.AcceptDeletion(w, Ref{Path: i18n.Path{"n_one"}}); err != nil {
		t.Fatal(err)
	}
	if !m.IsUnknown("ru", "", i18n.Path{"extra"}) || m.IsUnknown("ru", "", i18n.Path{"a"}) {
		t.Error("IsUnknown is wrong")
	}
	if err := m.DeleteKey(w, "ru", "", i18n.Path{"extra"}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ file, want string }{
		{"ru.json", `{"a": "a"}`},
		{".openapplocalizer/ru.json", `{"a": "a"}`},
		{".openapplocalizer/en.json", `{"a": "A"}`},
	} {
		if got := oneLine(read(t, dir, tc.file)); got != tc.want {
			t.Errorf("%s = %s, want %s", tc.file, got, tc.want)
		}
	}
}

func TestStartTranslationsAndMissingKeys(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"en.json": `{"a":"A2","n_one":"1","n_other":"many","b":"B"}`, ".openapplocalizer/en.json": `{"a":"A","b":"B"}`,
		"ru.json": `{"a":"a"}`, ".openapplocalizer/ru.json": `{"a":"a"}`,
		"de.json": `{"a":"a","b":"b"}`, ".openapplocalizer/de.json": `{"a":"a","b":"b"}`,
	})
	m := load(t, dir, project.LayoutFlat)
	w := &recorder{}
	if got := m.Absent(); got != 7 {
		t.Errorf("Absent = %d, want 7", got)
	}
	err := m.StartTranslations(w, []Ref{{Path: i18n.Path{"a"}}, {Path: i18n.Path{"n_one"}}, {Path: i18n.Path{"n_other"}}})
	if err != nil {
		t.Fatal(err)
	}
	if got := oneLine(read(t, dir, "ru.json")); got != `{"a": null,"n_one": null,"n_few": null,"n_many": null,"n_other": null}` {
		t.Errorf("ru.json = %s", got)
	}
	if got := oneLine(read(t, dir, ".openapplocalizer/ru.json")); got != `{"a":"a"}` {
		t.Errorf("ru snapshot = %s, want it untouched", got)
	}
	if st := find(m.File("en", ""), "a").State; st != Unchanged {
		t.Errorf("primary a = %s, want approved", st)
	}
	if err := m.AddMissingKeys(w); err != nil {
		t.Fatal(err)
	}
	if got := oneLine(read(t, dir, "ru.json")); got != `{"a": null,"n_one": null,"n_few": null,"n_many": null,"n_other": null,"b": null}` {
		t.Errorf("ru.json after AddMissingKeys = %s", got)
	}
	if got := m.Absent(); got != 0 {
		t.Errorf("Absent after AddMissingKeys = %d", got)
	}
}

func TestApproveKnownSkipsUnknownKeys(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"en.json": `{"a":"A"}`, ".openapplocalizer/en.json": `{"a":"A"}`,
		"de.json": `{"a":"neu","x":"X"}`, ".openapplocalizer/de.json": `{"a":"alt"}`,
	})
	m := load(t, dir, project.LayoutFlat)
	if err := m.ApproveKnown(&recorder{}, "de"); err != nil {
		t.Fatal(err)
	}
	if got := oneLine(read(t, dir, ".openapplocalizer/de.json")); got != `{"a": "neu"}` {
		t.Errorf("de snapshot = %s", got)
	}
}

func TestPluralGroupAndSetValues(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"en.json": `{"items_one":"{{count}} item","items_other":"{{count}} items","title":"Hi"}`,
		"ru.json": `{"title":"Привет"}`,
		"ja.json": `{}`,
	})
	m := load(t, dir, project.LayoutFlat)
	ids := func(ps []i18n.Path) string {
		var out []string
		for _, p := range ps {
			out = append(out, p.Dotted())
		}
		return strings.Join(out, ",")
	}
	tests := []struct {
		lang, path, want string
	}{
		{"ru", "items_one", "items_one,items_few,items_many,items_other"},
		{"ja", "items_one", "items_other"},
		{"ru", "title", "title"},
		{"ru", "nope", ""},
	}
	for _, tt := range tests {
		if got := ids(m.PluralGroup(tt.lang, "", i18n.Path{tt.path})); got != tt.want {
			t.Errorf("PluralGroup(%s, %s) = %q, want %q", tt.lang, tt.path, got, tt.want)
		}
	}

	one, other := "{{count}} штука", "{{count}} штук"
	if err := m.SetValues(DiskWriter{}, "ru", []Value{{Path: i18n.Path{"items_one"}, Value: &one}, {Path: i18n.Path{"items_other"}, Value: &other}, {Path: i18n.Path{"items_few"}}}); err != nil {
		t.Fatal(err)
	}
	b := read(t, dir, "ru.json")
	// Written once, in the primary's order, with the plural forms Russian uses.
	if got, want := b, "{\n  \"items_one\": \"{{count}} штука\",\n  \"items_few\": null,\n  \"items_other\": \"{{count}} штук\",\n  \"title\": \"Привет\"\n}"; got != want {
		t.Errorf("ru.json = %q, want %q", got, want)
	}
}

func TestRestoreDeletionPutsTheGroupBackInPlace(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"en.json":                   `{"a":"A","z":"Z"}`,
		".openapplocalizer/en.json": `{"a":"A","items_one":"1 item","items_other":"{{count}} items","page":{"title":"T"},"z":"Z"}`,
	})
	m := load(t, dir, project.LayoutFlat)
	if err := m.RestoreDeletion(&recorder{}, Ref{Path: i18n.Path{"items_other"}}); err != nil {
		t.Fatal(err)
	}
	want := `{"a": "A","items_one": "1 item","items_other": "{{count}} items","z": "Z"}`
	if got := oneLine(read(t, dir, "en.json")); got != want {
		t.Errorf("en.json = %s, want %s", got, want)
	}
	if err := m.RestoreDeletion(&recorder{}, Ref{Path: i18n.Path{"page", "title"}}); err != nil {
		t.Fatal(err)
	}
	want = `{"a": "A","items_one": "1 item","items_other": "{{count}} items","page": {"title": "T"},"z": "Z"}`
	if got := oneLine(read(t, dir, "en.json")); got != want {
		t.Errorf("en.json = %s, want %s", got, want)
	}
	if m.HasChanges() {
		t.Error("changes left after restoring every deletion")
	}
}

func TestDeletedTranslationIsNotAlsoMissing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"en.json": `{"a":"A","b":"B","c":"C"}`, ".openapplocalizer/en.json": `{"a":"A","b":"B","c":"C"}`,
		"de.json": `{"a":"a"}`, ".openapplocalizer/de.json": `{"a":"a","b":"b"}`,
	})
	m := load(t, dir, project.LayoutFlat)
	// b is deleted (step 1); only c is missing.
	if c := m.Counts("de"); c.Deleted != 1 || c.Missing != 1 {
		t.Errorf("counts = %+v, want 1 deleted and 1 missing", c)
	}
	if n := m.Absent(); n != 1 {
		t.Errorf("Absent = %d, want 1", n)
	}
	if err := m.AddMissingKeys(&recorder{}); err != nil {
		t.Fatal(err)
	}
	if got := oneLine(read(t, dir, "de.json")); got != `{"a": "a","c": null}` {
		t.Errorf("de.json = %s, want only c added as null", got)
	}
}
