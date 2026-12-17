package i18n

import (
	"slices"
	"strings"
	"testing"
)

func TestPluralForms(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		code     string
		cardinal []string
		ordinal  []string
	}{
		{"en", []string{"one", "other"}, []string{"one", "two", "few", "other"}},
		{"en-GB", []string{"one", "other"}, []string{"one", "two", "few", "other"}},
		{"de", []string{"one", "other"}, []string{"other"}},
		{"pl", []string{"one", "few", "many", "other"}, []string{"other"}},
		{"ar", []string{"zero", "one", "two", "few", "many", "other"}, []string{"other"}},
		{"ja", []string{"other"}, []string{"other"}},
		{"pt-PT", []string{"one", "many", "other"}, []string{"other"}},
		{"pt-BR", []string{"one", "many", "other"}, []string{"other"}},
		{"xx-unknown", []string{"other"}, []string{"other"}},
	} {
		if got := CardinalForms(tc.code); !slices.Equal(got, tc.cardinal) {
			t.Errorf("CardinalForms(%s) = %v, want %v", tc.code, got, tc.cardinal)
		}
		if got := OrdinalForms(tc.code); !slices.Equal(got, tc.ordinal) {
			t.Errorf("OrdinalForms(%s) = %v, want %v", tc.code, got, tc.ordinal)
		}
	}
}

func TestPluralExamples(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		code, form string
		ordinal    bool
		want       string
	}{
		{"en", "one", false, "1"},
		{"en", "other", false, "0,2~16,100,1000,10000,100000,1000000,…"},
		{"pl", "few", false, "2~4,22~24,32~34,42~44,52~54,62,102,1002,…"},
		{"en", "two", true, "2,22,32,42,52,62,72,82,102,1002,…"},
		{"de", "zero", false, "0"},
		{"de", "zero", true, ""},
	} {
		if got := strings.Join(PluralExamples(tc.code, tc.form, tc.ordinal), ","); got != tc.want {
			t.Errorf("PluralExamples(%s, %s, %v) = %q, want %q", tc.code, tc.form, tc.ordinal, got, tc.want)
		}
	}
}

func TestSplitPlural(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		key  string
		want PluralKey
		ok   bool
	}{
		{"item_one", PluralKey{"item", "one", false}, true},
		{"item_count_other", PluralKey{"item_count", "other", false}, true},
		{"place_ordinal_few", PluralKey{"place", "few", true}, true},
		{"_ordinal_one", PluralKey{}, false},
		{"item_some", PluralKey{}, false},
		{"_one", PluralKey{}, false},
		{"one", PluralKey{}, false},
	} {
		got, ok := SplitPlural(tc.key)
		if ok != tc.ok || got != tc.want {
			t.Errorf("SplitPlural(%q) = %+v %v, want %+v %v", tc.key, got, ok, tc.want, tc.ok)
		}
		if ok && got.Key() != tc.key {
			t.Errorf("Key() = %q, want %q", got.Key(), tc.key)
		}
	}
}

func TestExpected(t *testing.T) {
	t.Parallel()
	primary, err := Parse([]byte(`{
		"title": "Hi",
		"items_one": "{{count}} item",
		"items_other": "{{count}} items",
		"cats_zero": "no cats",
		"cats_one": "a cat",
		"cats_other": "cats",
		"place_ordinal_one": "{{count}}st",
		"place_ordinal_other": "{{count}}th",
		"tail": "end"
	}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		code string
		keys []string
	}{
		// English ordinals have four forms; the primary lacking two of them
		// does not change what English needs.
		{"en", []string{"title", "items_one", "items_other", "cats_zero", "cats_one", "cats_other", "place_ordinal_one", "place_ordinal_two", "place_ordinal_few", "place_ordinal_other", "tail"}},
		{"pl", []string{"title", "items_one", "items_few", "items_many", "items_other", "cats_zero", "cats_one", "cats_few", "cats_many", "cats_other", "place_ordinal_other", "tail"}},
		{"ja", []string{"title", "items_other", "cats_zero", "cats_other", "place_ordinal_other", "tail"}},
	} {
		got := Expected(primary, tc.code).Keys()
		if !slices.Equal(got, tc.keys) {
			t.Errorf("Expected(%s) keys = %v, want %v", tc.code, got, tc.keys)
		}
	}
	pl := Expected(primary, "pl")
	if got := pl.Get("items_few").Str; got != "{{count}} items" {
		t.Errorf("a form the primary lacks takes _other: got %q", got)
	}
	if primary.Get("items_few") != nil {
		t.Error("Expected changed the primary")
	}
	if !IsExtraPluralForm(Expected(primary, "ja"), Path{"items_one"}) {
		t.Error("items_one is an extra form in Japanese")
	}
	if IsExtraPluralForm(Expected(primary, "ja"), Path{"title"}) || IsExtraPluralForm(Expected(primary, "ja"), Path{"other_one"}) {
		t.Error("only forms of an existing group are extra plural forms")
	}
}

func TestKnownLanguages(t *testing.T) {
	t.Parallel()
	ls := KnownLanguages()
	if len(ls) < 100 {
		t.Fatalf("only %d known languages", len(ls))
	}
	codes := map[string]string{}
	for i, l := range ls {
		if !ValidCode(l.Code) {
			t.Errorf("%q is listed but not valid", l.Code)
		}
		if _, dup := codes[strings.ToLower(l.Code)]; dup {
			t.Errorf("%q listed twice", l.Code)
		}
		codes[strings.ToLower(l.Code)] = l.Name
		if i > 0 && ls[i-1].Name > l.Name {
			t.Errorf("not sorted by name at %q", l.Name)
		}
	}
	for code, name := range map[string]string{"de": "German", "pt-br": "Portuguese (Brazil)", "zh-hant": "Chinese (Traditional)"} {
		if codes[code] != name {
			t.Errorf("%s = %q, want %q", code, codes[code], name)
		}
	}
}
