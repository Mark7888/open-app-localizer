package i18n

import (
	"slices"
	"testing"
)

func TestExtractPlaceholders(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		in   string
		want []string
	}{
		{"Hello {{name}}!", []string{"{{name}}"}},
		{"{{ value, number }} and {{- raw}} and {{name}} again {{name}}", []string{"{{name}}", "{{raw}}", "{{value}}"}},
		{"See $t(common:help) or $t(nested.key, { \"count\": 2 })", []string{"$t(common:help)", "$t(nested.key)"}},
		{"Click <1>here</1> or <strong>now</strong><br/><br />", []string{"</1>", "</strong>", "<1>", "<br/>", "<strong>"}},
		{"a < b > c, 1 <2", nil},
		{"plain", nil},
		{"$t(unclosed", nil},
	} {
		if got := ExtractPlaceholders(tc.in).All(); !slices.Equal(got, tc.want) {
			t.Errorf("ExtractPlaceholders(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestComparePlaceholders(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		primary, translation string
		missing, extra       []string
	}{
		{"Hi {{name}}, <1>go</1>", "<1>Los</1>, {{name}}", nil, nil},
		{"Hi {{name}}", "Hallo {{nom}}", []string{"{{name}}"}, []string{"{{nom}}"}},
		{"{{count}} items", "{{count, number}} Dinge", nil, nil},
		{"$t(a)", "", []string{"$t(a)"}, nil},
		{"<br/>", "<br/><b>x</b>", nil, []string{"</b>", "<b>"}},
	} {
		d := ComparePlaceholders(tc.primary, tc.translation)
		if !slices.Equal(d.Missing, tc.missing) || !slices.Equal(d.Extra, tc.extra) {
			t.Errorf("Compare(%q, %q) = %+v, want missing %v extra %v", tc.primary, tc.translation, d, tc.missing, tc.extra)
		}
		if d.Empty() != (len(tc.missing) == 0 && len(tc.extra) == 0) {
			t.Errorf("Empty() = %v", d.Empty())
		}
	}
}

func TestRefKeys(t *testing.T) {
	t.Parallel()
	got := RefKeys(`$t(a) $t( "b.c" , {"x": fn(1)}) $t(ns:d)`)
	if want := []string{"a", "b.c", "ns:d"}; !slices.Equal(got, want) {
		t.Errorf("RefKeys = %v, want %v", got, want)
	}
}
