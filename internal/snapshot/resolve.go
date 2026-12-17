package snapshot

import (
	"errors"
	"fmt"
	"slices"

	"github.com/Mark7888/open-app-localizer/internal/i18n"
)

// The operations of the resolve flow (SPEC §12): renames, accepting
// deletions, deleting unknown keys and starting translations. Each writes
// every file it changes at once, like the operations in ops.go.

// Ref is a token of a project in every language: its namespace and path.
type Ref struct {
	NS   string
	Path i18n.Path
}

// IsUnknown reports whether the token at p of a translation is a key the
// primary does not have. Added (not yet in the snapshot), its only option
// is delete (SPEC §12.2).
func (m *Model) IsUnknown(lang, ns string, p i18n.Path) bool {
	if lang == m.Project.Primary {
		return false
	}
	return LeafAt(m.Expected(lang, ns), p) == nil
}

// pluralGroup lists the paths under p's parent in tree that are forms of
// the same plural key as p ("items_one" → "items_one", "items_other").
// Without a plural suffix it is p alone, when tree has it.
func pluralGroup(tree *i18n.Node, p i18n.Path) []i18n.Path {
	pk, ok := i18n.SplitPlural(p.Last())
	if !ok {
		if LeafAt(tree, p) != nil {
			return []i18n.Path{p}
		}
		return nil
	}
	var out []i18n.Path
	for _, k := range i18n.Lookup(tree, p.Parent()).Keys() {
		if q, ok := i18n.SplitPlural(k); ok && q.Base == pk.Base && q.Ordinal == pk.Ordinal {
			if child := p.Parent().Child(k); LeafAt(tree, child) != nil {
				out = append(out, child)
			}
		}
	}
	return out
}

// changed tracks which files and snapshots an operation changed.
type changed struct {
	files, snaps []*File
}

func (c *changed) file(f *File) {
	if !slices.Contains(c.files, f) {
		c.files = append(c.files, f)
	}
}

func (c *changed) snap(f *File) {
	if !slices.Contains(c.snaps, f) {
		c.snaps = append(c.snaps, f)
	}
}

func (m *Model) save(w Writer, c changed) error {
	var errs []error
	for _, f := range c.files {
		errs = append(errs, m.saveFile(w, f))
	}
	for _, f := range c.snaps {
		errs = append(errs, m.saveSnap(w, f))
	}
	return errors.Join(errs...)
}

// move moves the token at from in src to to in dst. An existing string at
// to is kept: it is not overwritten with an older value. It reports
// whether anything changed.
func move(src, dst *i18n.Node, from, to i18n.Path, shape *i18n.Node) (bool, error) {
	v := LeafAt(src, from)
	if v == nil {
		return false, nil
	}
	i18n.DeleteAt(src, from)
	if cur := LeafAt(dst, to); cur != nil && cur.Kind != i18n.KindNull {
		return true, nil
	}
	if err := i18n.SetAt(dst, to, v, shape); err != nil {
		return true, fmt.Errorf("move %s to %s: %w", from.Dotted(), to.Dotted(), err)
	}
	return true, nil
}

// renamePaths pairs the paths to move in one tree. A plural form brings
// its sibling forms along (Russian's "few" and "many" when English renames
// "one" and "other"), unless the primary file still has forms of the old
// key: then only the one form moves.
func (m *Model) renamePaths(tree *i18n.Node, from, to Ref) [][2]i18n.Path {
	fk, fok := i18n.SplitPlural(from.Path.Last())
	tk, tok := i18n.SplitPlural(to.Path.Last())
	if !fok || !tok || fk.Ordinal != tk.Ordinal || len(pluralGroup(m.PrimaryTree(from.NS), from.Path)) > 0 {
		return [][2]i18n.Path{{from.Path, to.Path}}
	}
	var out [][2]i18n.Path
	for _, p := range pluralGroup(tree, from.Path) {
		q, _ := i18n.SplitPlural(p.Last())
		out = append(out, [2]i18n.Path{p, to.Path.Parent().Child(i18n.PluralKey{Base: tk.Base, Form: q.Form, Ordinal: tk.Ordinal}.Key())})
	}
	return out
}

// Rename renames a primary token in every language file and snapshot of
// the project, keeping the values, at the primary's position (SPEC §12.3).
// The primary file already has the new key; its snapshot takes the old
// approved value under the new key, so a "rename + change" shows as a
// changed token in step 4.
func (m *Model) Rename(w Writer, from, to Ref) error {
	var c changed
	var errs []error
	for _, l := range m.Languages {
		src, dst := l.File(from.NS), l.File(to.NS)
		if src == nil || dst == nil {
			continue
		}
		if err := errors.Join(writable(src), writable(dst), snapWritable(src), snapWritable(dst)); err != nil {
			errs = append(errs, err)
			continue
		}
		shape := m.order(l.Code, to.NS)
		if l.Code != m.Project.Primary {
			if dst.Tree == nil {
				dst.Tree = i18n.NewObject()
			}
			for _, pr := range m.renamePaths(src.Tree, from, to) {
				ok, err := move(src.Tree, dst.Tree, pr[0], pr[1], shape)
				errs = append(errs, err)
				if ok {
					c.file(src)
					c.file(dst)
				}
			}
		}
		if dst.Snap == nil {
			dst.Snap = i18n.NewObject()
		}
		for _, pr := range m.renamePaths(src.Snap, from, to) {
			ok, err := move(src.Snap, dst.Snap, pr[0], pr[1], shape)
			errs = append(errs, err)
			if ok {
				c.snap(src)
				c.snap(dst)
			}
		}
	}
	return errors.Join(append(errs, m.save(w, c))...)
}

// AcceptDeletion removes a token the primary deleted from every language
// file and snapshot (SPEC §12.4). When the primary has no form of a plural
// key left, every form of it goes, including forms only other languages
// use.
func (m *Model) AcceptDeletion(w Writer, ref Ref) error {
	whole := len(pluralGroup(m.PrimaryTree(ref.NS), ref.Path)) == 0
	paths := func(tree *i18n.Node) []i18n.Path {
		if _, plural := i18n.SplitPlural(ref.Path.Last()); plural && whole {
			return pluralGroup(tree, ref.Path)
		}
		return []i18n.Path{ref.Path}
	}
	var c changed
	var errs []error
	for _, l := range m.Languages {
		f := l.File(ref.NS)
		if f == nil {
			continue
		}
		if l.Code != m.Project.Primary {
			if err := writable(f); err != nil {
				errs = append(errs, err)
			} else {
				for _, p := range paths(f.Tree) {
					if i18n.DeleteAt(f.Tree, p) {
						c.file(f)
					}
				}
			}
		}
		if err := snapWritable(f); err != nil {
			errs = append(errs, err)
			continue
		}
		for _, p := range paths(f.Snap) {
			if i18n.DeleteAt(f.Snap, p) {
				c.snap(f)
			}
		}
	}
	return errors.Join(append(errs, m.save(w, c))...)
}

// RestoreDeletion puts a token the primary deleted back into the primary
// file, with its snapshot value, where the snapshot has it (SPEC §12.4).
// A plural form brings back every deleted form of its group.
func (m *Model) RestoreDeletion(w Writer, ref Ref) error {
	f, err := m.file(m.Project.Primary, ref.NS)
	if err != nil {
		return err
	}
	if err := writable(f); err != nil {
		return err
	}
	paths := []i18n.Path{ref.Path}
	if _, plural := i18n.SplitPlural(ref.Path.Last()); plural {
		if g := pluralGroup(f.Snap, ref.Path); len(g) > 0 {
			paths = g
		}
	}
	changed := false
	for _, p := range paths {
		if LeafAt(f.Tree, p) != nil {
			// This form was not deleted.
			continue
		}
		c, err := m.revert(f, p)
		if err != nil {
			return err
		}
		changed = changed || c
	}
	if !changed {
		return nil
	}
	return m.saveFile(w, f)
}

// DeleteKey removes a token from one language's file and snapshot: the
// option for a key the primary does not have (SPEC §12.2).
func (m *Model) DeleteKey(w Writer, lang, ns string, p i18n.Path) error {
	f, err := m.file(lang, ns)
	if err != nil {
		return err
	}
	if err := errors.Join(writable(f), snapWritable(f)); err != nil {
		return err
	}
	var c changed
	if i18n.DeleteAt(f.Tree, p) {
		c.file(f)
	}
	if i18n.DeleteAt(f.Snap, p) {
		c.snap(f)
	}
	return m.save(w, c)
}

// ApproveKnown approves every change of a language except added tokens
// the primary does not have, which can only be deleted (SPEC §12.2). Tokens
// that cannot be approved are reported; the others are approved.
func (m *Model) ApproveKnown(w Writer, lang string) error {
	return m.eachFile(lang, func(f *File) error {
		if err := errors.Join(writable(f), snapWritable(f)); err != nil {
			return err
		}
		var errs []error
		var fc, sc bool
		for _, t := range f.Tokens() {
			if !t.State.IsChange() || (t.State == Added && m.IsUnknown(lang, f.NS, t.Path)) {
				continue
			}
			a, b, err := m.approve(f, t.Path)
			errs = append(errs, err)
			fc, sc = fc || a, sc || b
		}
		return errors.Join(append(errs, m.saveChanged(w, f, fc, sc))...)
	})
}

// StartTranslations approves the given primary tokens and sets them to
// null in every other language (SPEC §12.5, §10.4): the translations are
// filled in afterwards, by hand or by AI. The translations' snapshots keep
// the old values as previous values. A plural token nulls every form the
// language uses.
func (m *Model) StartTranslations(w Writer, refs []Ref) error {
	var c changed
	var errs []error
	for _, r := range refs {
		pf, err := m.file(m.Project.Primary, r.NS)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if err := errors.Join(writable(pf), snapWritable(pf)); err != nil {
			errs = append(errs, err)
			continue
		}
		fc, sc, err := m.approve(pf, r.Path)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if fc {
			c.file(pf)
		}
		if sc {
			c.snap(pf)
		}
	}
	// The primary's new tokens change what the other languages expect.
	m.expected = map[string]*i18n.Node{}
	for _, l := range m.Languages[1:] {
		for _, r := range refs {
			f := l.File(r.NS)
			if f == nil {
				continue
			}
			if err := writable(f); err != nil {
				errs = append(errs, err)
				continue
			}
			exp := m.Expected(l.Code, r.NS)
			if f.Tree == nil {
				f.Tree = i18n.NewObject()
			}
			for _, p := range pluralGroup(exp, r.Path) {
				if cur := LeafAt(f.Tree, p); cur != nil && cur.Kind == i18n.KindNull {
					continue
				}
				if err := i18n.SetAt(f.Tree, p, i18n.NewNull(), exp); err != nil {
					errs = append(errs, fmt.Errorf("clear %s in %s: %w", p.Dotted(), f.Rel, err))
					continue
				}
				c.file(f)
			}
		}
	}
	return errors.Join(append(errs, m.save(w, c))...)
}

// AddMissingKeys writes null for every token a translation lacks compared
// with the primary, so it shows as missing and can be filled in (SPEC
// §10.4). A deleted token is left to step 1.
func (m *Model) AddMissingKeys(w Writer) error {
	var c changed
	var errs []error
	for _, l := range m.Languages[1:] {
		for _, ns := range m.Namespaces {
			f := l.File(ns)
			if f == nil {
				continue
			}
			if err := writable(f); err != nil {
				errs = append(errs, err)
				continue
			}
			exp := m.Expected(l.Code, ns)
			for _, e := range i18n.Leaves(exp) {
				if !absent(f, e.Path) {
					continue
				}
				if f.Tree == nil {
					f.Tree = i18n.NewObject()
				}
				if err := i18n.SetAt(f.Tree, e.Path, i18n.NewNull(), exp); err == nil {
					c.file(f)
				}
			}
		}
	}
	return errors.Join(append(errs, m.save(w, c))...)
}

// Absent counts the tokens translations lack compared with the primary,
// leaving out deleted ones (they are step 1 changes).
func (m *Model) Absent() int {
	n := 0
	for _, l := range m.Languages[1:] {
		for _, ns := range m.Namespaces {
			f := l.File(ns)
			if f == nil || (f.Exists && f.Err != nil) {
				continue
			}
			for _, e := range i18n.Leaves(m.Expected(l.Code, ns)) {
				if absent(f, e.Path) {
					n++
				}
			}
		}
	}
	return n
}

// PluralGroup lists the tokens lang's file should have for the primary
// token at p: every form of a plural key that lang uses, or p alone (SPEC
// §9.6). Nil when the primary has no such token.
func (m *Model) PluralGroup(lang, ns string, p i18n.Path) []i18n.Path {
	exp := m.Expected(lang, ns)
	if exp == nil {
		return nil
	}
	if pk, ok := i18n.SplitPlural(p.Last()); ok {
		// The primary's form may be one lang does not use (ja has only
		// "other"): any form of the group finds the others.
		for _, k := range i18n.Lookup(exp, p.Parent()).Keys() {
			if q, ok := i18n.SplitPlural(k); ok && q.Base == pk.Base && q.Ordinal == pk.Ordinal {
				return pluralGroup(exp, p.Parent().Child(k))
			}
		}
		return nil
	}
	return pluralGroup(exp, p)
}

// Value is a token's new value for SetValues.
type Value struct {
	NS   string
	Path i18n.Path
	// Value nil writes null.
	Value *string
}

// SetValues writes several tokens of a language, each file once.
func (m *Model) SetValues(w Writer, lang string, values []Value) error {
	var c changed
	var errs []error
	for _, v := range values {
		f, err := m.file(lang, v.NS)
		if err == nil {
			err = writable(f)
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		n := i18n.NewNull()
		if v.Value != nil {
			n = i18n.NewString(*v.Value)
		}
		if f.Tree == nil {
			f.Tree = i18n.NewObject()
		}
		if err := i18n.SetAt(f.Tree, v.Path, n, m.order(lang, v.NS)); err != nil {
			errs = append(errs, fmt.Errorf("set %s: %w", v.Path.Dotted(), err))
			continue
		}
		c.file(f)
	}
	return errors.Join(append(errs, m.save(w, c))...)
}
