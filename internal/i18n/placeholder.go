package i18n

import (
	"regexp"
	"slices"
	"strings"
)

// Placeholders are the interpolations, $t() references and Trans tags in a
// value, in i18next's default syntax (SPEC §9.5).
type Placeholders struct {
	// Vars are interpolation variables, written "{{name}}" whatever their
	// format ("{{value, number}}" is "{{value}}").
	Vars []string
	// Refs are $t() keys, written "$t(key)".
	Refs []string
	// Tags are Trans tags: "<1>", "</1>", "<strong>", "<br/>".
	Tags []string
}

var (
	varRE = regexp.MustCompile(`\{\{(.*?)\}\}`)
	tagRE = regexp.MustCompile(`<(/)?([A-Za-z][A-Za-z0-9-]*|[0-9]+)\s*(/)?>`)
)

// ExtractPlaceholders finds the placeholders in a value. Each list is
// sorted and has no duplicates: only the set matters (SPEC §9.5).
func ExtractPlaceholders(s string) Placeholders {
	var p Placeholders
	for _, m := range varRE.FindAllStringSubmatch(s, -1) {
		name := strings.TrimSpace(m[1])
		name = strings.TrimSpace(strings.TrimPrefix(name, "-"))
		name, _, _ = strings.Cut(name, ",")
		if name = strings.TrimSpace(name); name != "" {
			p.Vars = append(p.Vars, "{{"+name+"}}")
		}
	}
	for _, key := range RefKeys(s) {
		p.Refs = append(p.Refs, "$t("+key+")")
	}
	for _, m := range tagRE.FindAllStringSubmatch(s, -1) {
		switch {
		case m[1] != "":
			p.Tags = append(p.Tags, "</"+m[2]+">")
		case m[3] != "":
			p.Tags = append(p.Tags, "<"+m[2]+"/>")
		default:
			p.Tags = append(p.Tags, "<"+m[2]+">")
		}
	}
	for _, l := range []*[]string{&p.Vars, &p.Refs, &p.Tags} {
		slices.Sort(*l)
		*l = slices.Compact(*l)
	}
	return p
}

// All is every placeholder in one sorted list.
func (p Placeholders) All() []string {
	out := slices.Concat(p.Vars, p.Refs, p.Tags)
	slices.Sort(out)
	return out
}

// RefKeys returns the keys of the $t() references in s, in order:
// "$t(key)" and "$t(key, { … })", with the key unquoted.
func RefKeys(s string) []string {
	var out []string
	for {
		i := strings.Index(s, "$t(")
		if i < 0 {
			return out
		}
		s = s[i+3:]
		depth, end := 1, -1
		for j, c := range s {
			switch c {
			case '(':
				depth++
			case ')':
				depth--
			}
			if depth == 0 {
				end = j
				break
			}
		}
		if end < 0 {
			return out
		}
		key, _, _ := strings.Cut(s[:end], ",")
		key = strings.Trim(strings.TrimSpace(key), `"'`)
		if key != "" {
			out = append(out, key)
		}
		s = s[end+1:]
	}
}

// PlaceholderDiff compares a translation's placeholders with the
// primary's: Missing are in the primary but not the translation, Extra the
// other way round. Both empty means the sets match.
type PlaceholderDiff struct {
	Missing []string `json:"missing"`
	Extra   []string `json:"extra"`
}

// Empty reports whether the sets match.
func (d PlaceholderDiff) Empty() bool { return len(d.Missing) == 0 && len(d.Extra) == 0 }

// Without returns d without the placeholder x on either side.
func (d PlaceholderDiff) Without(x string) PlaceholderDiff {
	drop := func(l []string) []string {
		return slices.DeleteFunc(slices.Clone(l), func(s string) bool { return s == x })
	}
	return PlaceholderDiff{Missing: drop(d.Missing), Extra: drop(d.Extra)}
}

// ComparePlaceholders compares the placeholders of a translation with the
// primary value it translates (SPEC §9.5).
func ComparePlaceholders(primary, translation string) PlaceholderDiff {
	a, b := ExtractPlaceholders(primary).All(), ExtractPlaceholders(translation).All()
	var d PlaceholderDiff
	for _, x := range a {
		if !slices.Contains(b, x) {
			d.Missing = append(d.Missing, x)
		}
	}
	for _, x := range b {
		if !slices.Contains(a, x) {
			d.Extra = append(d.Extra, x)
		}
	}
	return d
}
