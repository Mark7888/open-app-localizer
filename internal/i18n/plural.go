package i18n

import (
	_ "embed"
	"encoding/json"
	"slices"
	"strings"
	"sync"
)

// The CLDR plural rules (Unicode CLDR, cldr-json; licence in cldr/LICENSE).
// Only the category names and their integer samples are used: i18next
// picks the form at runtime, OAL only needs to know which forms each
// language has and which numbers select them (SPEC §9.6, §14.6).
var (
	//go:embed cldr/plurals.json
	cardinalJSON []byte
	//go:embed cldr/ordinals.json
	ordinalJSON []byte
)

// PluralForms are the CLDR plural categories in the order OAL writes them.
var PluralForms = []string{"zero", "one", "two", "few", "many", "other"}

type pluralRules struct {
	// forms maps a CLDR locale to its categories, in PluralForms order.
	forms map[string][]string
	// samples maps locale + "/" + category to the category's integer
	// samples, as CLDR writes them ("1", "2~16", "…").
	samples map[string][]string
	// locales are the locale codes as CLDR writes them.
	locales []string
}

var (
	pluralOnce                  sync.Once
	cardinalRules, ordinalRules pluralRules
)

func loadPlurals() {
	pluralOnce.Do(func() {
		cardinalRules = parseRules(cardinalJSON, "plurals-type-cardinal")
		ordinalRules = parseRules(ordinalJSON, "plurals-type-ordinal")
	})
}

func parseRules(b []byte, key string) pluralRules {
	var doc struct {
		Supplemental map[string]json.RawMessage `json:"supplemental"`
	}
	r := pluralRules{forms: map[string][]string{}, samples: map[string][]string{}}
	if err := json.Unmarshal(b, &doc); err != nil {
		return r
	}
	var locales map[string]map[string]string
	if err := json.Unmarshal(doc.Supplemental[key], &locales); err != nil {
		return r
	}
	for loc, rules := range locales {
		r.locales = append(r.locales, loc)
		loc = strings.ToLower(loc)
		var forms []string
		for name, rule := range rules {
			form := strings.TrimPrefix(name, "pluralRule-count-")
			forms = append(forms, form)
			r.samples[loc+"/"+form] = integerSamples(rule)
		}
		slices.SortFunc(forms, func(a, b string) int { return formIndex(a) - formIndex(b) })
		r.forms[loc] = forms
	}
	return r
}

// integerSamples pulls the "@integer" samples out of a CLDR rule.
func integerSamples(rule string) []string {
	_, after, ok := strings.Cut(rule, "@integer")
	if !ok {
		return nil
	}
	after, _, _ = strings.Cut(after, "@decimal")
	var out []string
	for _, s := range strings.Split(after, ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func formIndex(f string) int {
	if i := slices.Index(PluralForms, f); i >= 0 {
		return i
	}
	return len(PluralForms)
}

// lookup finds the rules for a language code, dropping subtags from the
// end until CLDR has it (pt-BR → pt), like Intl.PluralRules, which i18next
// uses. A language CLDR does not know has only "other".
func (r pluralRules) lookup(code string) string {
	c := strings.ToLower(code)
	for {
		if _, ok := r.forms[c]; ok {
			return c
		}
		i := strings.LastIndex(c, "-")
		if i < 0 {
			return ""
		}
		c = c[:i]
	}
}

// CardinalForms are the plural categories a language uses for counts, in
// PluralForms order (en: one, other; pl: one, few, many, other).
func CardinalForms(code string) []string {
	loadPlurals()
	if loc := cardinalRules.lookup(code); loc != "" {
		return slices.Clone(cardinalRules.forms[loc])
	}
	return []string{"other"}
}

// OrdinalForms are the categories a language uses for ordinals (en: one,
// two, few, other).
func OrdinalForms(code string) []string {
	loadPlurals()
	if loc := ordinalRules.lookup(code); loc != "" {
		return slices.Clone(ordinalRules.forms[loc])
	}
	return []string{"other"}
}

// PluralExamples are numbers that select form in the language, as CLDR
// lists them ("2~16" is a range), for showing and for the AI (SPEC §14.6).
// The ordinal _zero form, which CLDR does not have, has none; the cardinal
// _zero form that i18next adds for 0 is "0".
func PluralExamples(code, form string, ordinal bool) []string {
	loadPlurals()
	r := cardinalRules
	if ordinal {
		r = ordinalRules
	}
	loc := r.lookup(code)
	if s, ok := r.samples[loc+"/"+form]; ok && loc != "" {
		return slices.Clone(s)
	}
	if form == "zero" && !ordinal {
		return []string{"0"}
	}
	return nil
}

// PluralKey is a key split into its plural parts: "items_one" is base
// "items", form "one"; "place_ordinal_two" is ordinal form "two".
type PluralKey struct {
	Base    string
	Form    string
	Ordinal bool
}

// SplitPlural splits a key with an i18next v4 plural suffix (SPEC §9.6).
func SplitPlural(key string) (PluralKey, bool) {
	i := strings.LastIndex(key, "_")
	if i <= 0 {
		return PluralKey{}, false
	}
	form := key[i+1:]
	if formIndex(form) == len(PluralForms) {
		return PluralKey{}, false
	}
	base := key[:i]
	if b, ok := strings.CutSuffix(base, "_ordinal"); ok {
		if b == "" {
			return PluralKey{}, false
		}
		return PluralKey{Base: b, Form: form, Ordinal: true}, true
	}
	return PluralKey{Base: base, Form: form}, true
}

// Key joins the parts back into a key.
func (k PluralKey) Key() string {
	if k.Ordinal {
		return k.Base + "_ordinal_" + k.Form
	}
	return k.Base + "_" + k.Form
}

// pluralGroup is the set of forms one base has in one object.
type pluralGroup struct {
	base    string
	ordinal bool
	forms   []string
}

// groupsIn finds the plural groups among an object's keys, in the order
// of their first form.
func groupsIn(keys []string) []pluralGroup {
	var out []pluralGroup
	for _, k := range keys {
		pk, ok := SplitPlural(k)
		if !ok {
			continue
		}
		i := slices.IndexFunc(out, func(g pluralGroup) bool { return g.base == pk.Base && g.ordinal == pk.Ordinal })
		if i < 0 {
			out = append(out, pluralGroup{base: pk.Base, ordinal: pk.Ordinal})
			i = len(out) - 1
		}
		out[i].forms = append(out[i].forms, pk.Form)
	}
	return out
}

// expectedForms are the forms a language needs in a plural group of the
// primary (SPEC §9.6): the language's own categories, plus _zero when the
// primary has it. Ordinal groups use the language's ordinal categories.
func expectedForms(code string, g pluralGroup) []string {
	if g.ordinal {
		return OrdinalForms(code)
	}
	forms := CardinalForms(code)
	if slices.Contains(g.forms, "zero") && !slices.Contains(forms, "zero") {
		forms = append([]string{"zero"}, forms...)
	}
	return forms
}

// Expected returns the token tree a language file should have, given the
// primary file: the primary's tree with every plural group's forms
// replaced by the forms the language needs (SPEC §9.6). A form the primary
// lacks takes the value of the primary's _other form (or its first form),
// so the tree can stand in for the primary when showing or translating it.
// Everywhere else the tokens are the primary's. The tree is new; primary
// is not changed.
func Expected(primary *Node, code string) *Node {
	if primary == nil {
		return nil
	}
	switch primary.Kind {
	case KindObject:
		out := NewObject()
		groups := groupsIn(primary.Keys())
		done := map[string]bool{}
		for _, m := range primary.Members {
			pk, ok := SplitPlural(m.Key)
			if !ok {
				out.Members = append(out.Members, Member{Key: m.Key, Value: Expected(m.Value, code)})
				continue
			}
			gk := pk.Base + "/" + boolKey(pk.Ordinal)
			if done[gk] {
				continue
			}
			done[gk] = true
			g := groups[slices.IndexFunc(groups, func(g pluralGroup) bool { return g.base == pk.Base && g.ordinal == pk.Ordinal })]
			for _, f := range expectedForms(code, g) {
				key := PluralKey{Base: g.base, Form: f, Ordinal: g.ordinal}.Key()
				v := primary.Get(key)
				if v == nil {
					v = primary.Get(PluralKey{Base: g.base, Form: "other", Ordinal: g.ordinal}.Key())
				}
				if v == nil {
					v = primary.Get(PluralKey{Base: g.base, Form: g.forms[0], Ordinal: g.ordinal}.Key())
				}
				out.Members = append(out.Members, Member{Key: key, Value: v.Clone()})
			}
		}
		return out
	case KindArray:
		out := &Node{Kind: KindArray, Items: make([]*Node, len(primary.Items))}
		for i, it := range primary.Items {
			out.Items[i] = Expected(it, code)
		}
		return out
	}
	return primary.Clone()
}

func boolKey(b bool) string {
	if b {
		return "o"
	}
	return "c"
}

// IsExtraPluralForm reports whether the token at p of a language file is a
// plural form the language does not use: its key is a form of a plural
// group in expected (the language's Expected tree) that expected does not
// have.
func IsExtraPluralForm(expected *Node, p Path) bool {
	pk, ok := SplitPlural(p.Last())
	if !ok {
		return false
	}
	parent := Lookup(expected, p.Parent())
	if parent == nil || parent.Kind != KindObject || parent.Get(p.Last()) != nil {
		return false
	}
	for _, k := range parent.Keys() {
		if other, ok := SplitPlural(k); ok && other.Base == pk.Base && other.Ordinal == pk.Ordinal {
			return true
		}
	}
	return false
}
