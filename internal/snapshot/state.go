package snapshot

import (
	"github.com/Mark7888/open-app-localizer/internal/i18n"
)

// State is how a token compares with its snapshot (SPEC §10.2).
type State string

// The states.
const (
	Unchanged State = "unchanged"
	// Added is in the file, not in the snapshot.
	Added State = "added"
	// Changed is in both with different values.
	Changed State = "changed"
	// Deleted is in the snapshot, not in the file.
	Deleted State = "deleted"
	// Missing is null in the file: it needs a translation (SPEC §10.4).
	Missing State = "missing"
)

// IsChange reports whether s needs approving or reverting: added, changed
// or deleted.
func (s State) IsChange() bool { return s == Added || s == Changed || s == Deleted }

// LeafAt returns the token at p: a string, null or invalid value. It is
// nil when there is none or an object or array stands there.
func LeafAt(root *i18n.Node, p i18n.Path) *i18n.Node {
	n := i18n.Lookup(root, p)
	if n == nil || n.IsContainer() {
		return nil
	}
	return n
}

// Classify compares a token's value in the file with its snapshot value;
// either may be nil (absent).
func Classify(cur, snap *i18n.Node) State {
	switch {
	case cur != nil && cur.Kind == i18n.KindNull:
		return Missing
	case cur == nil && snap == nil:
		return Unchanged
	case cur == nil:
		return Deleted
	case snap == nil:
		return Added
	case cur.Kind == snap.Kind && cur.Str == snap.Str:
		return Unchanged
	}
	return Changed
}

// Token is one token of a file with its state.
type Token struct {
	Path  i18n.Path
	State State
	// Value is the file's value; nil when deleted.
	Value *i18n.Node
	// Snap is the snapshot's value; nil when there is none.
	Snap *i18n.Node
}

// Tokens lists the tokens of the file and its snapshot: the file's in file
// order, then those only the snapshot has.
func (f *File) Tokens() []Token {
	var out []Token
	seen := map[string]bool{}
	for _, l := range i18n.Leaves(f.Tree) {
		seen[l.Path.ID()] = true
		s := LeafAt(f.Snap, l.Path)
		out = append(out, Token{Path: l.Path, State: Classify(l.Node, s), Value: l.Node, Snap: s})
	}
	for _, l := range i18n.Leaves(f.Snap) {
		if seen[l.Path.ID()] {
			continue
		}
		cur := LeafAt(f.Tree, l.Path)
		out = append(out, Token{Path: l.Path, State: Classify(cur, l.Node), Value: cur, Snap: l.Node})
	}
	return out
}

// Counts sums up a language for the file list (SPEC §11.2).
type Counts struct {
	Added   int `json:"added"`
	Changed int `json:"changed"`
	Deleted int `json:"deleted"`
	// Missing counts nulls and tokens the language lacks compared with
	// the primary; a deleted token counts as deleted only.
	Missing int `json:"missing"`
}

// absent reports whether a translation lacks the token at p entirely: not
// in the file, and not in the snapshot either (that is a deletion, counted
// and reviewed as one, SPEC §12.2).
func absent(f *File, p i18n.Path) bool {
	return i18n.Lookup(f.Tree, p) == nil && LeafAt(f.Snap, p) == nil
}

// Counts counts the changes and missing tokens of a language. An invalid
// file counts nothing: its problem says enough.
func (m *Model) Counts(code string) Counts {
	var c Counts
	l := m.Language(code)
	if l == nil {
		return c
	}
	for _, f := range l.Files {
		if f.Err != nil {
			continue
		}
		for _, t := range f.Tokens() {
			switch t.State {
			case Added:
				c.Added++
			case Changed:
				c.Changed++
			case Deleted:
				c.Deleted++
			case Missing:
				c.Missing++
			}
		}
		if code == m.Project.Primary {
			continue
		}
		for _, e := range i18n.Leaves(m.Expected(code, f.NS)) {
			if absent(f, e.Path) {
				c.Missing++
			}
		}
	}
	return c
}

// HasChanges reports whether any token of the project differs from its
// snapshot or is null (SPEC §10.6; blocking problems are the other half).
func (m *Model) HasChanges() bool {
	for _, l := range m.Languages {
		for _, f := range l.Files {
			for _, t := range f.Tokens() {
				if t.State != Unchanged {
					return true
				}
			}
		}
	}
	return false
}
