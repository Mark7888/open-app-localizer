// Package validate builds a project's problems list (SPEC §13): every
// error and warning, its level, whether it blocks Apply, and where it is,
// so the problems panel can jump to the token.
package validate

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Mark7888/open-app-localizer/internal/i18n"
	"github.com/Mark7888/open-app-localizer/internal/snapshot"
)

// Level is how serious a problem is.
type Level string

// The levels.
const (
	Error   Level = "error"
	Warning Level = "warning"
)

// Kind names a row of the table in SPEC §13.
type Kind string

// The kinds of problem.
const (
	InvalidJSON         Kind = "invalid_json"
	InvalidValue        Kind = "invalid_value"
	KeyCollision        Kind = "key_collision"
	PlaceholderMismatch Kind = "placeholder_mismatch"
	BrokenRef           Kind = "broken_ref"
	ArrayLength         Kind = "array_length"
	MissingToken        Kind = "missing_token"
	ExtraToken          Kind = "extra_token"
	ExtraPluralForm     Kind = "extra_plural_form"
	ExtraNamespace      Kind = "extra_namespace"
	UnknownLanguage     Kind = "unknown_language"
	LayoutMismatch      Kind = "layout_mismatch"
	ProjectMissing      Kind = "project_missing"
	// ReviewerRejected is an AI translation the reviewer still failed
	// after the last round (SPEC §14.4). It does not block Apply: the
	// user decides.
	ReviewerRejected Kind = "reviewer_rejected"
)

// Problem is one entry of the problems panel.
type Problem struct {
	// ID is stable while the problem stands, for selection and React keys.
	ID     string `json:"id"`
	Kind   Kind   `json:"kind"`
	Level  Level  `json:"level"`
	Blocks bool   `json:"blocks"`
	// Lang and NS locate the file; Lang is "" for entries that are not a
	// language (a stray file).
	Lang string `json:"lang"`
	NS   string `json:"ns"`
	// File is the path inside the project folder.
	File string `json:"file"`
	// Token is the token's path ID (i18n.Path.ID), "" for a whole file.
	Token string `json:"token"`
	// Key is the token's path for display ("home.title").
	Key string `json:"key"`
	// Line and Column locate invalid JSON; 0 otherwise.
	Line    int    `json:"line"`
	Column  int    `json:"column"`
	Message string `json:"message"`
}

type builder struct {
	m    *snapshot.Model
	out  []Problem
	seen map[string]int
}

func (b *builder) add(p Problem) {
	p.ID = strings.Join([]string{string(p.Kind), p.Lang, p.NS, p.File, p.Token}, "|")
	if b.seen == nil {
		b.seen = map[string]int{}
	}
	if n := b.seen[p.ID]; n > 0 {
		b.seen[p.ID]++
		p.ID = fmt.Sprintf("%s|%d", p.ID, n)
	} else {
		b.seen[p.ID] = 1
	}
	switch p.Kind {
	case InvalidJSON, InvalidValue, KeyCollision, PlaceholderMismatch, ProjectMissing:
		p.Level = Error
	default:
		p.Level = Warning
	}
	p.Blocks = p.Kind != UnknownLanguage && p.Kind != LayoutMismatch && p.Kind != ReviewerRejected
	b.out = append(b.out, p)
}

// Check lists the problems of a loaded project, ordered by language (the
// primary first), then file, then token order.
func Check(m *snapshot.Model) []Problem {
	b := &builder{m: m}
	for _, s := range m.Strays {
		if s.UnknownLanguage {
			b.add(Problem{Kind: UnknownLanguage, File: s.Rel, Message: fmt.Sprintf("Unknown language file %s, ignored: the name is not a language code like de, pt-BR or zh-Hant (no underscores).", s.Rel)})
		} else {
			b.add(Problem{Kind: LayoutMismatch, File: s.Rel, Message: fmt.Sprintf("%s does not match the project's layout and is ignored.", s.Rel)})
		}
	}
	for _, l := range m.Languages {
		for _, f := range l.Files {
			b.file(f)
		}
	}
	return b.out
}

// Rejected is the problem for a token the AI reviewer rejected (SPEC
// §14.4); reason is the reviewer's.
func Rejected(lang, ns, file string, p i18n.Path, reason string) Problem {
	b := &builder{}
	msg := fmt.Sprintf("Reviewer rejected %s.", p.Dotted())
	if reason != "" {
		msg = fmt.Sprintf("Reviewer rejected %s: %s", p.Dotted(), reason)
	}
	b.add(Problem{Kind: ReviewerRejected, Lang: lang, NS: ns, File: file, Token: p.ID(), Key: p.Dotted(), Message: msg})
	return b.out[0]
}

// Missing is the problem for a project whose folder is gone (SPEC §8.6).
func Missing(path string) Problem {
	b := &builder{}
	b.add(Problem{Kind: ProjectMissing, File: path, Message: fmt.Sprintf("The project folder %s does not exist or holds no language files.", path)})
	return b.out[0]
}

func (b *builder) file(f *snapshot.File) {
	m := b.m
	primary := f.Lang == m.Project.Primary
	at := Problem{Lang: f.Lang, NS: f.NS, File: f.Rel}
	syntax := func(err error, what string) {
		p := at
		p.Kind = InvalidJSON
		var se *i18n.SyntaxError
		if errors.As(err, &se) {
			p.Line, p.Column = se.Line, se.Column
		}
		p.Message = fmt.Sprintf("%s is not valid JSON: %v", what, err)
		b.add(p)
	}
	if f.Exists && f.Err != nil {
		syntax(f.Err, f.Rel)
		return
	}
	if f.SnapErr != nil {
		syntax(f.SnapErr, "The snapshot of "+f.Rel)
	}
	exp := m.Expected(f.Lang, f.NS)
	if !primary && exp == nil && f.Exists {
		p := at
		p.Kind = ExtraNamespace
		p.Message = fmt.Sprintf("%s is a namespace the primary language does not have.", f.Rel)
		b.add(p)
	}
	if f.Tree == nil {
		if !primary && exp != nil {
			b.missingFile(f, exp)
		}
		return
	}
	if !m.Project.LiteralDots {
		for _, c := range i18n.Collisions(f.Tree) {
			p := at
			p.Kind, p.Token, p.Key = KeyCollision, c.Paths[0].ID(), c.Key
			p.Message = fmt.Sprintf("%q is both a key with dots and a nested key in %s. If the project uses literal dots, switch the key separator off.", c.Key, f.Rel)
			b.add(p)
		}
	}
	refs := b.refIndex(f.Lang)
	for _, l := range i18n.Leaves(f.Tree) {
		p := at
		p.Token, p.Key = l.Path.ID(), l.Path.Dotted()
		switch l.Node.Kind {
		case i18n.KindInvalid:
			p.Kind = InvalidValue
			p.Message = fmt.Sprintf("%s is %s: values must be strings.", p.Key, l.Node.Str)
			b.add(p)
			continue
		case i18n.KindNull:
			if !primary {
				p.Kind = MissingToken
				p.Message = fmt.Sprintf("%s needs a translation.", p.Key)
				b.add(p)
			}
			continue
		}
		for _, key := range i18n.RefKeys(l.Node.Str) {
			if !refs.has(f.NS, key) {
				q := p
				q.Kind = BrokenRef
				q.Message = fmt.Sprintf("%s refers to $t(%s), which does not exist.", p.Key, key)
				b.add(q)
			}
		}
		if primary || exp == nil {
			continue
		}
		want := snapshot.LeafAt(exp, l.Path)
		switch {
		case want == nil && i18n.IsExtraPluralForm(exp, l.Path):
			p.Kind = ExtraPluralForm
			p.Message = fmt.Sprintf("%s is a plural form %s does not use.", p.Key, i18n.EnglishName(f.Lang))
			b.add(p)
		case want == nil && !inLongerArray(exp, l.Path):
			p.Kind = ExtraToken
			p.Message = fmt.Sprintf("%s is not in the primary language.", p.Key)
			b.add(p)
		case want != nil && want.Kind == i18n.KindString:
			d := i18n.ComparePlaceholders(want.Str, l.Node.Str)
			if _, plural := i18n.SplitPlural(l.Path.Last()); plural {
				// A form may need {{count}} in one language and not in
				// another (Russian "one" covers 21 and 31, English "one"
				// only 1), so it is left out of the comparison.
				d = d.Without("{{count}}")
			}
			if !d.Empty() {
				p.Kind = PlaceholderMismatch
				p.Message = placeholderMessage(p.Key, d)
				b.add(p)
			}
		}
	}
	if primary || exp == nil {
		return
	}
	b.arrays(f, exp, f.Tree, i18n.Path{})
	b.missingFile(f, exp)
}

// missingFile reports the tokens the primary has and the file lacks.
func (b *builder) missingFile(f *snapshot.File, exp *i18n.Node) {
	for _, e := range i18n.Leaves(exp) {
		if i18n.Lookup(f.Tree, e.Path) != nil {
			continue
		}
		p := Problem{Lang: f.Lang, NS: f.NS, File: f.Rel, Kind: MissingToken, Token: e.Path.ID(), Key: e.Path.Dotted()}
		p.Message = fmt.Sprintf("%s is missing: the primary language has it.", p.Key)
		b.add(p)
	}
}

// arrays reports arrays whose length differs from the primary's (SPEC
// §9.3). The extra elements of a longer array are covered by this
// problem, not reported one by one.
func (b *builder) arrays(f *snapshot.File, exp, n *i18n.Node, at i18n.Path) {
	if n == nil || exp == nil {
		return
	}
	if n.Kind == i18n.KindArray && exp.Kind == i18n.KindArray && len(n.Items) != len(exp.Items) {
		b.add(Problem{
			Kind: ArrayLength, Lang: f.Lang, NS: f.NS, File: f.Rel, Token: at.ID(), Key: at.Dotted(),
			Message: fmt.Sprintf("%s has %d elements; the primary language has %d.", at.Dotted(), len(n.Items), len(exp.Items)),
		})
	}
	for _, k := range n.Keys() {
		b.arrays(f, exp.Get(k), n.Get(k), at.Child(k))
	}
}

// inLongerArray reports whether p is an element past the end of the
// primary's array at the same place: covered by the array-length problem.
func inLongerArray(exp *i18n.Node, p i18n.Path) bool {
	for i := len(p) - 1; i > 0; i-- {
		parent := i18n.Lookup(exp, p[:i])
		if parent != nil && parent.Kind == i18n.KindArray {
			return parent.Get(p[i]) == nil
		}
		if parent == nil {
			continue
		}
		return false
	}
	return false
}

func placeholderMessage(key string, d i18n.PlaceholderDiff) string {
	var parts []string
	if len(d.Missing) > 0 {
		parts = append(parts, "missing "+strings.Join(d.Missing, ", "))
	}
	if len(d.Extra) > 0 {
		parts = append(parts, "not in the primary "+strings.Join(d.Extra, ", "))
	}
	return fmt.Sprintf("%s: placeholders differ from the primary language (%s).", key, strings.Join(parts, "; "))
}

// refs is the set of keys $t() can reach in one language: per namespace,
// every token's dotted key (or literal key) and every plural base.
type refs struct {
	byNS        map[string]map[string]bool
	namespaced  bool
	literalDots bool
}

func (b *builder) refIndex(lang string) refs {
	r := refs{byNS: map[string]map[string]bool{}, namespaced: len(b.m.Namespaces) > 0 && b.m.Namespaces[0] != "", literalDots: b.m.Project.LiteralDots}
	l := b.m.Language(lang)
	for _, f := range l.Files {
		set := map[string]bool{}
		for _, leaf := range i18n.Leaves(f.Tree) {
			k := leaf.Path.Dotted()
			if r.literalDots {
				k = strings.Join(leaf.Path, "\x00")
			}
			set[k] = true
			if pk, ok := i18n.SplitPlural(leaf.Path.Last()); ok {
				base := slices.Clone(leaf.Path)
				base[len(base)-1] = pk.Base
				if r.literalDots {
					set[strings.Join(base, "\x00")] = true
				} else {
					set[base.Dotted()] = true
				}
			}
		}
		r.byNS[f.NS] = set
	}
	return r
}

// has reports whether key (as written in $t(), maybe "ns:key") exists,
// from a token in namespace ns.
func (r refs) has(ns, key string) bool {
	if r.namespaced {
		if n, k, ok := strings.Cut(key, ":"); ok {
			ns, key = n, k
		}
	}
	return r.byNS[ns][key]
}

// Unfinished reports whether a project has unfinished work (SPEC §10.6):
// a token that differs from its snapshot, a null, or a blocking problem.
// ps are the project's problems from Check.
func Unfinished(m *snapshot.Model, ps []Problem) bool {
	return m.HasChanges() || Blocking(ps)
}

// Blocking reports whether any problem blocks Apply.
func Blocking(ps []Problem) bool {
	return slices.ContainsFunc(ps, func(p Problem) bool { return p.Blocks })
}
