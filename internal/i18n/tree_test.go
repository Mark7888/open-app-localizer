package i18n

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestParseKeepsOrderAndKinds(t *testing.T) {
	t.Parallel()
	src := `{"b": "B", "a": {"z": null, "y": ["x", {"w": "W"}]}, "n": 3, "t": true, "e": ""}`
	root, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got, want := root.Keys(), []string{"b", "a", "n", "t", "e"}; !slices.Equal(got, want) {
		t.Errorf("keys = %v, want %v", got, want)
	}
	for _, tc := range []struct {
		path string
		kind Kind
		str  string
	}{
		{"b", KindString, "B"},
		{"a.z", KindNull, ""},
		{"a.y", KindArray, ""},
		{"a.y.0", KindString, "x"},
		{"a.y.1.w", KindString, "W"},
		{"n", KindInvalid, "3"},
		{"t", KindInvalid, "true"},
		{"e", KindString, ""},
	} {
		n := Lookup(root, strings.Split(tc.path, "."))
		if n == nil {
			t.Errorf("%s: missing", tc.path)
			continue
		}
		if n.Kind != tc.kind || n.Str != tc.str {
			t.Errorf("%s = %v %q, want %v %q", tc.path, n.Kind, n.Str, tc.kind, tc.str)
		}
	}
}

func TestParseErrors(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, src  string
		line, col  int
		wantSyntax bool
	}{
		{"not an object", `["a"]`, 1, 1, true},
		{"trailing comma", "{\n  \"a\": \"b\",\n}", 3, 1, true},
		{"cut off", "{\n  \"a\": ", 2, 8, true},
		{"after the object", `{"a":"b"} {}`, 1, 11, true},
		{"empty", ``, 1, 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := Parse([]byte(tc.src))
			if !errors.Is(err, ErrSyntax) {
				t.Fatalf("err = %v, want ErrSyntax", err)
			}
			var se *SyntaxError
			if !errors.As(err, &se) {
				t.Fatalf("err = %T, want *SyntaxError", err)
			}
			if se.Line != tc.line {
				t.Errorf("line = %d, want %d (%v)", se.Line, tc.line, err)
			}
		})
	}
}

func TestParseDuplicateKeyLastWins(t *testing.T) {
	t.Parallel()
	root, err := Parse([]byte(`{"a":"1","b":"2","a":"3"}`))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := root.Keys(), []string{"a", "b"}; !slices.Equal(got, want) {
		t.Errorf("keys = %v, want %v", got, want)
	}
	if got := root.Get("a").Str; got != "3" {
		t.Errorf("a = %q, want 3", got)
	}
}

func TestRoundTrip(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, src string }{
		{"two spaces", "{\n  \"title\": \"Größe <b>&</b>\",\n  \"nested\": {\n    \"a\": null,\n    \"list\": [\n      \"x\",\n      \"y\"\n    ]\n  },\n  \"empty\": {},\n  \"none\": []\n}\n"},
		{"tabs, no final newline", "{\n\t\"a\": \"b\",\n\t\"c\": {\n\t\t\"d\": \"e\"\n\t}\n}"},
		{"four spaces", "{\n    \"z\": \"1\",\n    \"a\": \"2\"\n}\n"},
		{"numbers kept", "{\n  \"n\": 1.50,\n  \"t\": false\n}\n"},
		{"escapes", "{\n  \"q\": \"say \\\"hi\\\"\\n\\ttab \\\\ ✓\"\n}\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root, err := Parse([]byte(tc.src))
			if err != nil {
				t.Fatal(err)
			}
			got := string(Marshal(root, DetectFormat([]byte(tc.src))))
			if got != tc.src {
				t.Errorf("Marshal =\n%s\nwant\n%s", got, tc.src)
			}
		})
	}
}

func TestDetectFormat(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		src  string
		want Format
	}{
		{"{\n  \"a\": \"b\"\n}\n", Format{Indent: "  ", FinalNewline: true}},
		{"{\n    \"a\": \"b\"\n}", Format{Indent: "    ", FinalNewline: false}},
		{"{\n\t\"a\": \"b\"\n}\n", Format{Indent: "\t", FinalNewline: true}},
		{"{\"a\":\"b\"}", Format{Indent: "  ", FinalNewline: false}},
		{"", DefaultFormat},
	} {
		if got := DetectFormat([]byte(tc.src)); got != tc.want {
			t.Errorf("DetectFormat(%q) = %+v, want %+v", tc.src, got, tc.want)
		}
	}
}

func TestReorder(t *testing.T) {
	t.Parallel()
	primary, _ := Parse([]byte(`{"a":"","b":{"x":"","y":""},"c":[{"p":"","q":""}]}`))
	other, _ := Parse([]byte(`{"extra":"1","c":[{"q":"2","p":"3"}],"b":{"y":"4","z":"5","x":"6"},"a":"7"}`))
	Reorder(other, primary)
	want := `{"a": "7","b": {"x": "6","y": "4","z": "5"},"c": [{"p": "3","q": "2"}],"extra": "1"}`
	if got := oneLine(Marshal(other, Format{})); got != want {
		t.Errorf("Reorder =\n%s\nwant\n%s", got, want)
	}
}

func oneLine(b []byte) string { return strings.ReplaceAll(string(b), "\n", "") }

func TestSetAtAndDeleteAt(t *testing.T) {
	t.Parallel()
	shape, _ := Parse([]byte(`{"a":{"b":["x","y"]}}`))
	root := NewObject()
	if err := SetAt(root, Path{"a", "b", "1"}, NewString("Y"), shape); err != nil {
		t.Fatal(err)
	}
	if got, want := oneLine(Marshal(root, Format{})), `{"a": {"b": [null,"Y"]}}`; got != want {
		t.Errorf("after SetAt = %s, want %s", got, want)
	}
	if err := SetAt(root, Path{"a", "b", "1", "deep"}, NewString("no"), nil); !errors.Is(err, ErrPathBlocked) {
		t.Errorf("SetAt through a string: err = %v, want ErrPathBlocked", err)
	}
	if !DeleteAt(root, Path{"a", "b", "1"}) || !DeleteAt(root, Path{"a", "b", "0"}) {
		t.Fatal("DeleteAt reported nothing removed")
	}
	if got := oneLine(Marshal(root, Format{})); got != "{}" {
		t.Errorf("empty containers left behind: %s", got)
	}
	if DeleteAt(root, Path{"nope"}) {
		t.Error("DeleteAt of a missing key reported a removal")
	}
}

func TestLeavesAndCollisions(t *testing.T) {
	t.Parallel()
	root, _ := Parse([]byte(`{"home.title":"A","home":{"title":"B","sub":"C"},"list":["x"],"a.b":{"c":"1"},"a":{"b.c":"2"}}`))
	var got []string
	for _, l := range Leaves(root) {
		got = append(got, l.Path.Dotted())
	}
	want := []string{"home.title", "home.title", "home.sub", "list.0", "a.b.c", "a.b.c"}
	if !slices.Equal(got, want) {
		t.Errorf("leaves = %v, want %v", got, want)
	}
	cs := Collisions(root)
	if len(cs) != 2 || cs[0].Key != "home.title" || cs[1].Key != "a.b.c" {
		t.Fatalf("collisions = %+v, want home.title and a.b.c", cs)
	}
	if got := cs[0].Paths[0].ID(); got != (Path{"home.title"}).ID() {
		t.Errorf("first colliding path = %q, want the dotted key", got)
	}
	if p := ParseID(Path{"a.b", "c"}.ID()); !slices.Equal(p, Path{"a.b", "c"}) {
		t.Errorf("ParseID(ID) = %v", p)
	}
}
