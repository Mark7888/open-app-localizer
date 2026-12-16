package project

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func write(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestParse(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		in      string
		err     error
		literal bool
	}{
		{name: "minimal", in: `{"version":1,"projects":[]}`},
		{name: "literal dots", in: `{"version":1,"projects":[{"id":"a","name":"w","path":"l","layout":"flat","primary":"en","keySeparator":false}]}`, literal: true},
		{name: "dot", in: `{"version":1,"projects":[{"id":"a","name":"w","path":"l","layout":"flat","primary":"en","keySeparator":"."}]}`},
		{name: "not json", in: `{"version":1,`, err: ErrUnreadable},
		{name: "unknown version", in: `{"version":2,"projects":[]}`, err: ErrUnreadable},
		{name: "no version", in: `{"projects":[]}`, err: ErrUnreadable},
		{name: "bad separator", in: `{"version":1,"projects":[{"id":"a","keySeparator":":"}]}`, err: ErrUnreadable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c, err := Parse([]byte(tc.in))
			if !errors.Is(err, tc.err) || (tc.err == nil && err != nil) {
				t.Fatalf("err = %v, want %v", err, tc.err)
			}
			if err == nil && len(c.Projects) > 0 && c.Projects[0].KeySeparator.Literal != tc.literal {
				t.Errorf("literal = %v, want %v", c.Projects[0].KeySeparator.Literal, tc.literal)
			}
		})
	}
}

func TestSaveRoundTrip(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if _, err := Load(dir); !errors.Is(err, ErrNoConfig) {
		t.Fatalf("Load of a repo without config: err = %v, want ErrNoConfig", err)
	}
	c := Config{AI: json.RawMessage(`{"maxRounds":2}`)}
	c, p, err := c.Add(Input{Path: "apps/web/public/locales/", Layout: LayoutNamespaced, Primary: "en"})
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "web" || p.Path != "apps/web/public/locales" || len(p.ID) != 16 {
		t.Errorf("added project = %+v", p)
	}
	c, _, err = c.Add(Input{Name: "Mobile <app>", Path: "mobile/i18n", Layout: LayoutFlat, Primary: "de", LiteralDots: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := Save(dir, c); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, FileName))
	s := string(b)
	for _, want := range []string{"{\n  \"version\": 1,\n  \"projects\": [\n", `"keySeparator": "."`, `"keySeparator": false`, `"Mobile <app>"`, `"ai": {`, "\n}\n"} {
		if !strings.Contains(s, want) {
			t.Errorf("saved file lacks %q:\n%s", want, s)
		}
	}
	got, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Projects, c.Projects) {
		t.Errorf("round trip: got %+v, want %+v", got.Projects, c.Projects)
	}
	var ai map[string]any
	if err := json.Unmarshal(got.AI, &ai); err != nil || ai["maxRounds"] != 2.0 {
		t.Errorf("the ai overrides were not kept: %s", got.AI)
	}
}

func TestSaveNeverOverwritesUnreadable(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, dir, FileName, `{"version": 7}`)
	if err := Save(dir, Config{}); !errors.Is(err, ErrUnreadable) {
		t.Errorf("err = %v, want ErrUnreadable", err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, FileName)); string(b) != `{"version": 7}` {
		t.Errorf("the file was changed: %s", b)
	}
}

func TestProblems(t *testing.T) {
	t.Parallel()
	ok := func(id, path string) Project {
		return Project{ID: id, Name: id, Path: path, Layout: LayoutFlat, Primary: "en"}
	}
	for _, tc := range []struct {
		name     string
		projects []Project
		want     int
		contains string
	}{
		{"valid", []Project{ok("a", "web/locales"), ok("b", "mobile/locales")}, 0, ""},
		{"same folder", []Project{ok("a", "locales"), ok("b", "locales")}, 1, "same folder"},
		{"nested", []Project{ok("a", "locales"), ok("b", "locales/extra")}, 1, "nested"},
		{"nested reverse", []Project{ok("a", "locales/extra"), ok("b", "locales")}, 1, "nested"},
		{"prefix is not nesting", []Project{ok("a", "locales"), ok("b", "locales2")}, 0, ""},
		{"duplicate id", []Project{ok("a", "x"), ok("a", "y")}, 1, "used twice"},
		{"bad primary", []Project{{ID: "a", Name: "a", Path: "x", Layout: LayoutFlat, Primary: "pt_BR"}}, 1, "primary"},
		{"bad layout", []Project{{ID: "a", Name: "a", Path: "x", Layout: "tree", Primary: "en"}}, 1, "layout"},
		{"escaping path", []Project{ok("a", "../x")}, 1, "folder"},
		{"bad id", []Project{ok("a/b", "x")}, 1, "ID"},
	} {
		got := Problems(Config{Version: 1, Projects: tc.projects})
		if len(got) != tc.want {
			t.Errorf("%s: %d problems (%v), want %d", tc.name, len(got), got, tc.want)
			continue
		}
		if tc.contains != "" && !strings.Contains(got[0].Message, tc.contains) {
			t.Errorf("%s: problem %q lacks %q", tc.name, got[0].Message, tc.contains)
		}
	}
}

func TestCleanPath(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		in, want string
		ok       bool
	}{
		{"locales", "locales", true},
		{"./apps/web/locales/", "apps/web/locales", true},
		{`apps\web\locales`, "apps/web/locales", true},
		{"", "", false},
		{".", "", false},
		{"/abs", "", false},
		{`C:\x`, "", false},
		{"a/../../x", "", false},
		{".git/x", "", false},
		{"locales/.openapplocalizer", "", false},
	} {
		got, err := CleanPath(tc.in)
		if (err == nil) != tc.ok || got != tc.want {
			t.Errorf("CleanPath(%q) = %q, %v; want %q, ok %v", tc.in, got, err, tc.want, tc.ok)
		}
	}
}

func TestDeriveName(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"apps/web/public/locales":     "web",
		"src/i18n":                    "i18n",
		"mobile/assets/lang":          "mobile",
		"locales":                     "locales",
		"packages/admin/translations": "admin",
	} {
		if got := DeriveName(in); got != want {
			t.Errorf("DeriveName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestUpdateAndRemove(t *testing.T) {
	t.Parallel()
	c, p, err := Config{}.Add(Input{Path: "web/locales", Layout: LayoutFlat, Primary: "en"})
	if err != nil {
		t.Fatal(err)
	}
	c, q, err := c.Add(Input{Path: "mobile/locales", Layout: LayoutFlat, Primary: "en"})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.Update(p.ID, Input{Path: "mobile/locales/x", Layout: LayoutFlat, Primary: "en"}); !errors.Is(err, ErrInvalid) {
		t.Errorf("moving into another project: err = %v, want ErrInvalid", err)
	}
	c, up, err := c.Update(p.ID, Input{Name: "Website", Path: "web/locales", Layout: LayoutNamespaced, Primary: "fr", LiteralDots: true})
	if err != nil {
		t.Fatal(err)
	}
	if up.ID != p.ID || up.Name != "Website" || up.Primary != "fr" || !up.KeySeparator.Literal {
		t.Errorf("updated = %+v", up)
	}
	c, removed, err := c.Remove(q.ID)
	if err != nil || removed.ID != q.ID || len(c.Projects) != 1 {
		t.Errorf("Remove: %v, %+v, %d left", err, removed, len(c.Projects))
	}
	if _, _, err := c.Remove("nope"); !errors.Is(err, ErrNoProject) {
		t.Errorf("Remove(nope): err = %v, want ErrNoProject", err)
	}
}

func TestInspect(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	write(t, root, "flat/en.json", "{}")
	write(t, root, "flat/pt-BR.json", "{}")
	write(t, root, "flat/pt_BR.json", "{}")
	write(t, root, "flat/.openapplocalizer/en.json", "{}")
	write(t, root, "ns/de/common.json", "{}")
	write(t, root, "ns/en/common.json", "{}")
	write(t, root, "ns/fr/README.md", "")
	write(t, root, "ns/shared/x.json", "{}")
	write(t, root, "mixed/en.json", "{}")
	write(t, root, "mixed/de/common.json", "{}")
	write(t, root, "none/package.json", "{}")

	for _, tc := range []struct {
		path    string
		layout  Layout
		codes   []string
		unknown []string
		primary string
		problem error
	}{
		{path: "flat", layout: LayoutFlat, codes: []string{"en", "pt-BR"}, unknown: []string{"pt_BR.json"}, primary: "en"},
		{path: "ns", layout: LayoutNamespaced, codes: []string{"de", "en"}, unknown: []string{"shared/"}, primary: "en"},
		{path: "mixed", problem: ErrMixedLayout},
		{path: "none", problem: ErrNoLanguages},
	} {
		f, err := Inspect(root, tc.path)
		if err != nil {
			t.Fatalf("Inspect(%s): %v", tc.path, err)
		}
		if tc.problem != nil {
			if f.Problem != tc.problem.Error() {
				t.Errorf("Inspect(%s).Problem = %q, want %q", tc.path, f.Problem, tc.problem)
			}
			continue
		}
		var codes []string
		for _, l := range f.Languages {
			codes = append(codes, l.Code)
		}
		if f.Layout != tc.layout || !reflect.DeepEqual(codes, tc.codes) || !reflect.DeepEqual(f.Unknown, tc.unknown) || f.SuggestedPrimary != tc.primary {
			t.Errorf("Inspect(%s) = %+v", tc.path, f)
		}
	}
	if f, _ := Inspect(root, "flat"); f.Languages[1].Name != "Portuguese (Brazil)" {
		t.Errorf("language name = %q", f.Languages[1].Name)
	}
}

func TestSuggestAndListDirs(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	write(t, root, "apps/web/public/locales/en/common.json", "{}")
	write(t, root, "apps/web/public/locales/de/common.json", "{}")
	write(t, root, "apps/mobile/src/i18n/en.json", "{}")
	write(t, root, "node_modules/lib/locales/en.json", "{}")
	write(t, root, ".git/x/en.json", "{}")
	write(t, root, "src/app.json", "{}")

	got, err := Suggest(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, f := range got {
		paths = append(paths, f.Path)
	}
	if want := []string{"apps/mobile/src/i18n", "apps/web/public/locales"}; !reflect.DeepEqual(paths, want) {
		t.Errorf("Suggest = %v, want %v", paths, want)
	}
	got, _ = Suggest(root, []string{"apps/web/public/locales"})
	if len(got) != 1 || got[0].Path != "apps/mobile/src/i18n" {
		t.Errorf("Suggest with an excluded project = %+v", got)
	}

	dirs, err := ListDirs(root, "")
	if err != nil {
		t.Fatal(err)
	}
	want := []Dir{{Name: "apps", Path: "apps", HasChildren: true}, {Name: "src", Path: "src"}}
	if !reflect.DeepEqual(dirs, want) {
		t.Errorf("ListDirs(root) = %+v, want %+v", dirs, want)
	}
	dirs, _ = ListDirs(root, "apps/web/public")
	if len(dirs) != 1 || !dirs[0].Suggested || dirs[0].Path != "apps/web/public/locales" {
		t.Errorf("ListDirs(apps/web/public) = %+v", dirs)
	}
	if _, err := ListDirs(root, "../x"); err == nil {
		t.Error("ListDirs outside the clone did not fail")
	}
}

func TestSnapshotsMoveAndRemove(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	write(t, root, "old/.openapplocalizer/en.json", "{}")
	write(t, root, "new/en.json", "{}")
	moved, err := MoveSnapshots(root, "old", "new")
	if err != nil || !moved {
		t.Fatalf("MoveSnapshots = %v, %v", moved, err)
	}
	if _, err := os.Stat(filepath.Join(root, "new", SnapshotDir, "en.json")); err != nil {
		t.Errorf("the snapshot did not arrive: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "old")); !os.IsNotExist(err) {
		t.Errorf("the emptied old folder is still there")
	}
	if moved, _ := MoveSnapshots(root, "old", "new"); moved {
		t.Error("moved twice")
	}
	if err := RemoveSnapshots(root, Project{Path: "new"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "new", "en.json")); err != nil {
		t.Errorf("a language file was deleted with the snapshots")
	}
	if _, err := os.Stat(filepath.Join(root, "new", SnapshotDir)); !os.IsNotExist(err) {
		t.Errorf("the snapshot folder is still there")
	}
}

func TestBroken(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	write(t, root, "ok/en.json", "{}")
	write(t, root, "left/.openapplocalizer/en.json", "{}")
	for path, want := range map[string]bool{"ok": false, "left": true, "gone": true} {
		if got := Broken(root, Project{Path: path}); got != want {
			t.Errorf("Broken(%s) = %v, want %v", path, got, want)
		}
	}
}
