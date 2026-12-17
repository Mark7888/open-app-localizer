package snapshot

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/Mark7888/open-app-localizer/internal/i18n"
	"github.com/Mark7888/open-app-localizer/internal/project"
)

// file returns lang's file for ns, or ErrNoLanguage.
func (m *Model) file(lang, ns string) (*File, error) {
	f := m.File(lang, ns)
	if f == nil {
		return nil, fmt.Errorf("%w: %s %s", ErrNoLanguage, lang, ns)
	}
	return f, nil
}

// order is the tree a file of lang is arranged by when written: the
// primary's order for every file (SPEC §9.7), with lang's plural forms.
func (m *Model) order(lang, ns string) *i18n.Node { return m.Expected(lang, ns) }

// saveFile writes a language file in the project's format and in the
// primary's key order.
func (m *Model) saveFile(w Writer, f *File) error {
	if f.Tree == nil {
		f.Tree = i18n.NewObject()
	}
	if f.Lang != m.Project.Primary {
		i18n.Reorder(f.Tree, m.order(f.Lang, f.NS))
	} else {
		// The primary defines the order; plural forms of other languages
		// are worked out from it again.
		m.expected = map[string]*i18n.Node{}
	}
	if err := w.WriteFile(m.FilePath(f.Lang, f.NS), i18n.Marshal(f.Tree, m.Format)); err != nil {
		return fmt.Errorf("save %s: %w", f.Rel, err)
	}
	f.Exists, f.Err = true, nil
	return nil
}

// saveSnap writes a snapshot, arranged like the language file would be.
func (m *Model) saveSnap(w Writer, f *File) error {
	if f.Snap == nil {
		f.Snap = i18n.NewObject()
	}
	i18n.Reorder(f.Snap, m.order(f.Lang, f.NS))
	if err := w.WriteFile(m.SnapshotPath(f.Lang, f.NS), i18n.Marshal(f.Snap, m.Format)); err != nil {
		return fmt.Errorf("save the snapshot of %s: %w", f.Rel, err)
	}
	f.SnapErr = nil
	return nil
}

func writable(f *File) error {
	if f.Exists && f.Err != nil {
		return fmt.Errorf("%s: %w", f.Rel, ErrReadOnly)
	}
	return nil
}

func snapWritable(f *File) error {
	if f.SnapErr != nil {
		return fmt.Errorf("the snapshot of %s is not valid JSON; fix or delete it first: %w", f.Rel, ErrReadOnly)
	}
	return nil
}

// approve copies one token's file value into the snapshot, in memory. It
// reports which of the two it changed.
func (m *Model) approve(f *File, p i18n.Path) (fileChanged, snapChanged bool, err error) {
	cur, snap := LeafAt(f.Tree, p), LeafAt(f.Snap, p)
	switch {
	case cur == nil && snap == nil:
		return false, false, nil
	case cur == nil:
		// A deletion. A translation deleted while the primary still has
		// the token becomes missing (SPEC §10.4); the snapshot keeps the
		// old value to show as the previous value.
		if f.Lang != m.Project.Primary && LeafAt(m.Expected(f.Lang, f.NS), p) != nil {
			if f.Tree == nil {
				f.Tree = i18n.NewObject()
			}
			if err := i18n.SetAt(f.Tree, p, i18n.NewNull(), m.order(f.Lang, f.NS)); err != nil {
				return false, false, fmt.Errorf("approve the deletion of %s: %w", p.Dotted(), err)
			}
			return true, false, nil
		}
		return false, i18n.DeleteAt(f.Snap, p), nil
	case cur.Kind == i18n.KindNull:
		return false, false, nil
	case cur.Kind == i18n.KindInvalid:
		return false, false, fmt.Errorf("approve %s: %w", p.Dotted(), ErrInvalidValue)
	case snap != nil && snap.Kind == cur.Kind && snap.Str == cur.Str:
		return false, false, nil
	}
	if f.Snap == nil {
		f.Snap = i18n.NewObject()
	}
	if err := i18n.SetAt(f.Snap, p, cur.Clone(), m.order(f.Lang, f.NS)); err != nil {
		return false, false, fmt.Errorf("approve %s: %w", p.Dotted(), err)
	}
	return false, true, nil
}

// revert copies one token's snapshot value back into the file, in memory.
func (m *Model) revert(f *File, p i18n.Path) (bool, error) {
	cur, snap := LeafAt(f.Tree, p), LeafAt(f.Snap, p)
	switch {
	case snap == nil && cur == nil:
		return false, nil
	case snap == nil:
		// An addition: reverting removes it.
		return i18n.DeleteAt(f.Tree, p), nil
	case cur != nil && cur.Kind == snap.Kind && cur.Str == snap.Str:
		return false, nil
	}
	if f.Tree == nil {
		f.Tree = i18n.NewObject()
	}
	created := len(p)
	for i := range p {
		if i18n.Lookup(f.Tree, p[:i+1]) == nil {
			created = i
			break
		}
	}
	// A translation is written in the primary's order, so a restored key
	// lands at the primary's position (SPEC §10.3). The primary sets the
	// order itself: a key restored there goes back where its snapshot has
	// it (SPEC §12.4).
	if err := i18n.SetAt(f.Tree, p, snap.Clone(), m.order(f.Lang, f.NS)); err != nil {
		return false, fmt.Errorf("revert %s: %w", p.Dotted(), err)
	}
	if f.Lang == m.Project.Primary {
		placeAsIn(f.Tree, f.Snap, p, created)
	}
	return true, nil
}

// placeAsIn moves the keys of p that were just created, from level from
// on, to where ref has them: right after the nearest key before them in
// ref that the tree also has, or first.
func placeAsIn(root, ref *i18n.Node, p i18n.Path, from int) {
	for i := from; i < len(p); i++ {
		n, r := i18n.Lookup(root, p[:i]), i18n.Lookup(ref, p[:i])
		if n == nil || r == nil || n.Kind != i18n.KindObject || r.Kind != i18n.KindObject {
			return
		}
		key := p[i]
		at := slices.IndexFunc(n.Members, func(m i18n.Member) bool { return m.Key == key })
		if at < 0 {
			return
		}
		member := n.Members[at]
		n.Members = slices.Delete(n.Members, at, at+1)
		order := r.Keys()
		to := 0
		for j := slices.Index(order, key) - 1; j >= 0; j-- {
			if k := slices.IndexFunc(n.Members, func(m i18n.Member) bool { return m.Key == order[j] }); k >= 0 {
				to = k + 1
				break
			}
		}
		n.Members = slices.Insert(n.Members, to, member)
	}
}

// Approve copies a token's current value into its snapshot (SPEC §10.3).
// Approving a deletion removes the token from the snapshot; for a
// translation of a token the primary still has, it makes the token
// missing instead (SPEC §10.4).
func (m *Model) Approve(w Writer, lang, ns string, p i18n.Path) error {
	f, err := m.file(lang, ns)
	if err != nil {
		return err
	}
	if err := errors.Join(writable(f), snapWritable(f)); err != nil {
		return err
	}
	fc, sc, err := m.approve(f, p)
	if err != nil {
		return err
	}
	return m.saveChanged(w, f, fc, sc)
}

// Revert copies a token's snapshot value back into the file (SPEC §10.3).
// Reverting an addition removes the token.
func (m *Model) Revert(w Writer, lang, ns string, p i18n.Path) error {
	f, err := m.file(lang, ns)
	if err != nil {
		return err
	}
	if err := writable(f); err != nil {
		return err
	}
	changed, err := m.revert(f, p)
	if err != nil || !changed {
		return err
	}
	return m.saveFile(w, f)
}

func (m *Model) saveChanged(w Writer, f *File, file, snap bool) error {
	if file {
		if err := m.saveFile(w, f); err != nil {
			return err
		}
	}
	if snap {
		return m.saveSnap(w, f)
	}
	return nil
}

// ApproveLanguage approves every change in every file of a language. A
// token that cannot be approved (a number, say) is left as it is and
// reported; the others are approved.
func (m *Model) ApproveLanguage(w Writer, lang string) error {
	return m.eachFile(lang, func(f *File) error {
		if err := errors.Join(writable(f), snapWritable(f)); err != nil {
			return err
		}
		var errs []error
		var fc, sc bool
		for _, t := range f.Tokens() {
			if !t.State.IsChange() {
				continue
			}
			a, b, err := m.approve(f, t.Path)
			errs = append(errs, err)
			fc, sc = fc || a, sc || b
		}
		return errors.Join(append(errs, m.saveChanged(w, f, fc, sc))...)
	})
}

// RevertLanguage reverts every change in every file of a language.
func (m *Model) RevertLanguage(w Writer, lang string) error {
	return m.eachFile(lang, func(f *File) error {
		if err := writable(f); err != nil {
			return err
		}
		var errs []error
		changed := false
		for _, t := range f.Tokens() {
			if !t.State.IsChange() {
				continue
			}
			c, err := m.revert(f, t.Path)
			errs = append(errs, err)
			changed = changed || c
		}
		if changed {
			errs = append(errs, m.saveFile(w, f))
		}
		return errors.Join(errs...)
	})
}

func (m *Model) eachFile(lang string, fn func(*File) error) error {
	l := m.Language(lang)
	if l == nil {
		return fmt.Errorf("%w: %s", ErrNoLanguage, lang)
	}
	var errs []error
	for _, f := range l.Files {
		if f.Exists || f.Snap != nil {
			errs = append(errs, fn(f))
		}
	}
	return errors.Join(errs...)
}

// SetValue writes one token: a string, or null (value nil) to mark it
// missing (SPEC §11.6). Objects and arrays on the way are created like the
// primary's.
func (m *Model) SetValue(w Writer, lang, ns string, p i18n.Path, value *string) error {
	f, err := m.file(lang, ns)
	if err != nil {
		return err
	}
	if err := writable(f); err != nil {
		return err
	}
	v := i18n.NewNull()
	if value != nil {
		v = i18n.NewString(*value)
	}
	if f.Tree == nil {
		f.Tree = i18n.NewObject()
	}
	if err := i18n.SetAt(f.Tree, p, v, m.order(lang, ns)); err != nil {
		return fmt.Errorf("set %s: %w", p.Dotted(), err)
	}
	return m.saveFile(w, f)
}

// approved is a copy of a tree holding only what a snapshot may hold:
// strings, without nulls or invalid values (SPEC §10.1). Objects left
// empty are kept, as in the file.
func approved(n *i18n.Node) *i18n.Node {
	out := n.Clone()
	var strip func(*i18n.Node)
	strip = func(n *i18n.Node) {
		switch n.Kind {
		case i18n.KindObject:
			n.Members = slices.DeleteFunc(n.Members, func(m i18n.Member) bool {
				return m.Value.Kind == i18n.KindNull || m.Value.Kind == i18n.KindInvalid
			})
			for _, m := range n.Members {
				strip(m.Value)
			}
		case i18n.KindArray:
			// Only trailing elements can go without moving the others.
			for len(n.Items) > 0 && !n.Items[len(n.Items)-1].IsContainer() && n.Items[len(n.Items)-1].Kind != i18n.KindString {
				n.Items = n.Items[:len(n.Items)-1]
			}
			for _, it := range n.Items {
				strip(it)
			}
		}
	}
	strip(out)
	return out
}

// Baseline creates the snapshots that are missing (SPEC §10.5). When the
// primary has none (first setup, or the primary language changed), every
// language is baselined; otherwise only the languages without any
// snapshot (added outside OAL, or their snapshots deleted):
//
//   - the primary's current values become its snapshot;
//   - a translation's tokens that the primary also has become its
//     snapshot;
//   - tokens the primary has and the translation lacks are written as
//     null in the translation (missing);
//   - tokens only the translation has stay out of the snapshot, so they
//     show as added (unknown keys).
//
// A file that is not valid JSON is left out. It reports whether anything
// was written.
func (m *Model) Baseline(w Writer) (bool, error) {
	primary := m.Primary()
	var errs []error
	wrote := false
	targets := []*Language{}
	if !primary.HasSnapshot() {
		for _, ns := range m.Namespaces {
			f := primary.File(ns)
			if f == nil || f.Tree == nil {
				continue
			}
			f.Snap = approved(f.Tree)
			errs = append(errs, m.saveSnap(w, f))
			wrote = true
		}
		targets = m.Languages[1:]
	} else {
		for _, l := range m.Languages[1:] {
			if !l.HasSnapshot() {
				targets = append(targets, l)
			}
		}
	}
	for _, l := range targets {
		for _, ns := range m.Namespaces {
			f := l.File(ns)
			if f == nil || (f.Exists && f.Err != nil) {
				continue
			}
			errs = append(errs, m.baselineFile(w, f))
			wrote = true
		}
	}
	return wrote, errors.Join(errs...)
}

func (m *Model) baselineFile(w Writer, f *File) error {
	if f.Tree == nil {
		f.Tree = i18n.NewObject()
	}
	exp := m.Expected(f.Lang, f.NS)
	f.Snap = i18n.NewObject()
	for _, e := range i18n.Leaves(exp) {
		cur := LeafAt(f.Tree, e.Path)
		switch {
		case cur == nil && i18n.Lookup(f.Tree, e.Path) == nil:
			// A value in the way is an extra token; it is left as it is.
			_ = i18n.SetAt(f.Tree, e.Path, i18n.NewNull(), exp)
		case cur != nil && cur.Kind == i18n.KindString:
			_ = i18n.SetAt(f.Snap, e.Path, cur.Clone(), exp)
		}
	}
	return errors.Join(m.saveFile(w, f), m.saveSnap(w, f))
}

// RebuildBaseline deletes every snapshot of the project and runs the
// baseline again, as when the primary language changes (SPEC §8.5).
func (m *Model) RebuildBaseline(w Writer) error {
	var errs []error
	for _, l := range m.Languages {
		for _, f := range l.Files {
			if f.Snap != nil || f.SnapErr != nil {
				errs = append(errs, w.Remove(m.SnapshotPath(f.Lang, f.NS)))
			}
			f.Snap, f.SnapErr = nil, nil
		}
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("delete the old snapshots: %w", err)
	}
	_, err := m.Baseline(w)
	return err
}

// AddLanguage creates a language (SPEC §10.8): a file per namespace with
// every token the language needs set to null, in the primary's order, and
// an empty snapshot for each.
func (m *Model) AddLanguage(w Writer, code string) error {
	if !i18n.ValidCode(code) {
		return fmt.Errorf("add %q: %w", code, i18n.ErrInvalidCode)
	}
	if m.Language(code) != nil {
		return fmt.Errorf("add %s: %w", code, ErrLanguageExists)
	}
	l := &Language{Code: code}
	var errs []error
	for _, ns := range m.Namespaces {
		f := &File{Lang: code, NS: ns, Rel: relPath(m.Project.Layout, code, ns)}
		l.Files = append(l.Files, f)
		f.Tree = nulled(m.Expected(code, ns))
		f.Snap = i18n.NewObject()
		errs = append(errs, m.saveFile(w, f), m.saveSnap(w, f))
	}
	m.Languages = append(m.Languages, l)
	slices.SortFunc(m.Languages[1:], func(a, b *Language) int {
		switch {
		case a.Code < b.Code:
			return -1
		case a.Code > b.Code:
			return 1
		}
		return 0
	})
	return errors.Join(errs...)
}

// nulled is a copy of a tree with every token set to null.
func nulled(n *i18n.Node) *i18n.Node {
	out := n.Clone()
	var walk func(*i18n.Node)
	walk = func(n *i18n.Node) {
		for i := range n.Members {
			if n.Members[i].Value.IsContainer() {
				walk(n.Members[i].Value)
			} else {
				n.Members[i].Value = i18n.NewNull()
			}
		}
		for i := range n.Items {
			if n.Items[i].IsContainer() {
				walk(n.Items[i])
			} else {
				n.Items[i] = i18n.NewNull()
			}
		}
	}
	walk(out)
	return out
}

// RemoveLanguage deletes a language's files and snapshots (SPEC §10.8).
// The primary cannot be removed.
func (m *Model) RemoveLanguage(w Writer, code string) error {
	if code == m.Project.Primary {
		return ErrPrimary
	}
	l := m.Language(code)
	if l == nil {
		return fmt.Errorf("remove %s: %w", code, ErrNoLanguage)
	}
	var errs []error
	for _, f := range l.Files {
		errs = append(errs, w.Remove(m.FilePath(f.Lang, f.NS)), w.Remove(m.SnapshotPath(f.Lang, f.NS)))
	}
	if m.Project.Layout == project.LayoutNamespaced {
		// The language's folders go when nothing else is left in them.
		_ = os.Remove(filepath.Join(m.Project.Dir, code))
		_ = os.Remove(filepath.Join(m.Project.Dir, project.SnapshotDir, code))
	}
	m.Languages = slices.DeleteFunc(m.Languages, func(x *Language) bool { return x == l })
	return errors.Join(errs...)
}
