package editor

import (
	"slices"

	"github.com/Mark7888/open-app-localizer/internal/i18n"
	"github.com/Mark7888/open-app-localizer/internal/project"
	"github.com/Mark7888/open-app-localizer/internal/snapshot"
	"github.com/Mark7888/open-app-localizer/internal/validate"
)

// RowKind is what a row stands for.
type RowKind string

// The kinds of row.
const (
	// RowNamespace is a namespace, the top level of a namespaced project.
	RowNamespace RowKind = "namespace"
	// RowNode is an object or array: it has children and can be expanded
	// or collapsed.
	RowNode RowKind = "node"
	// RowToken is a token: a string, null or invalid value.
	RowToken RowKind = "token"
)

// Cell is one side of a row. A row with a nil cell on one side is a
// placeholder there: that side has no such key (SPEC §11.3).
type Cell struct {
	// Kind is the value's kind: string, null, invalid, object or array.
	Kind string `json:"kind"`
	// Value is a string's value, or the literal of an invalid value. For
	// a deleted token it is the snapshot's value.
	Value string `json:"value"`
	// State compares the token with its snapshot (SPEC §10.2); unchanged
	// for objects and arrays.
	State snapshot.State `json:"state"`
	// Present is false for a token only the snapshot has (deleted).
	Present bool `json:"present"`
	// Previous is the snapshot's value, set when it differs from the
	// current value or the current value is null (SPEC §11.5).
	Previous *string `json:"previous"`
}

// RowProblem is a problem shown inline on a row.
type RowProblem struct {
	ID      string         `json:"id"`
	Level   validate.Level `json:"level"`
	Message string         `json:"message"`
}

// Row is one line of both panes.
type Row struct {
	// ID is unique in the view: the namespace and the token path.
	ID string `json:"id"`
	// Parent is the ID of the row this row sits under; "" at the top.
	Parent string  `json:"parent"`
	Depth  int     `json:"depth"`
	Kind   RowKind `json:"kind"`
	NS     string  `json:"ns"`
	// Path is the token path as an i18n.Path ID, which the edit calls
	// take; "" for a namespace row.
	Path string `json:"path"`
	// Key is the label: the last key, or the namespace.
	Key string `json:"key"`
	// Dotted is the full key for search ("home.title").
	Dotted string `json:"dotted"`
	// Plural is the plural form when the key is one ("one", "few").
	Plural string `json:"plural"`
	Left   *Cell  `json:"left"`
	Right  *Cell  `json:"right"`
	// LeftProblems and RightProblems are the problems of each side's file
	// at this row.
	LeftProblems  []RowProblem `json:"leftProblems"`
	RightProblems []RowProblem `json:"rightProblems"`
}

// FileInfo is one file shown in a pane.
type FileInfo struct {
	NS  string `json:"ns"`
	Rel string `json:"rel"`
	// ReadOnly is a file that is not valid JSON (SPEC §10.7); Error says
	// why.
	ReadOnly bool   `json:"readOnly"`
	Error    string `json:"error"`
	Exists   bool   `json:"exists"`
}

// View is what the editor shows for one selected language.
type View struct {
	// Lang is the selected language; when it is the primary, the right
	// pane is greyed out and every Right is nil (SPEC §11.3).
	Lang    string `json:"lang"`
	Primary string `json:"primary"`
	Rows    []Row  `json:"rows"`
	// LeftFiles and RightFiles are the primary's and the selected
	// language's files.
	LeftFiles  []FileInfo `json:"leftFiles"`
	RightFiles []FileInfo `json:"rightFiles"`
}

// sides are the four trees one level of the alignment compares: the
// primary's file and snapshot (left) and the selected language's (right).
type sides struct {
	lf, ls, rf, rs *i18n.Node
}

func (s sides) child(k string) sides {
	return sides{lf: s.lf.Get(k), ls: s.ls.Get(k), rf: s.rf.Get(k), rs: s.rs.Get(k)}
}

func (s sides) anyContainer() bool {
	return s.lf.IsContainer() || s.ls.IsContainer() || s.rf.IsContainer() || s.rs.IsContainer()
}

// RowID is the row ID of a token path in a namespace.
func RowID(ns string, p i18n.Path) string { return ns + "\x1e" + p.ID() }

// BuildView aligns the primary with lang (SPEC §11.3). Rows follow the
// primary's order; keys only one side has are placed after the key they
// follow on that side. A file that is not valid JSON shows no rows of its
// own: it is read-only until fixed, and its problem says why.
func BuildView(m *snapshot.Model, lang string, problems []validate.Problem) (View, error) {
	l := m.Language(lang)
	if l == nil {
		return View{}, snapshot.ErrNoLanguage
	}
	primary := m.Primary()
	isPrimary := lang == m.Project.Primary
	v := View{Lang: lang, Primary: m.Project.Primary, Rows: []Row{}, LeftFiles: files(primary), RightFiles: []FileInfo{}}
	if !isPrimary {
		v.RightFiles = files(l)
	}

	byToken := map[string][]validate.Problem{}
	for _, p := range problems {
		if p.Lang == "" {
			continue
		}
		k := p.Lang + "\x00" + RowID(p.NS, i18n.ParseID(p.Token))
		byToken[k] = append(byToken[k], p)
	}
	attach := func(r *Row) {
		r.LeftProblems = rowProblems(byToken[m.Project.Primary+"\x00"+r.ID])
		r.RightProblems = []RowProblem{}
		if !isPrimary {
			r.RightProblems = rowProblems(byToken[lang+"\x00"+r.ID])
		}
	}

	namespaced := m.Project.Layout == project.LayoutNamespaced
	nss := slices.Clone(m.Namespaces)
	if !isPrimary {
		for _, f := range l.Files {
			if !slices.Contains(nss, f.NS) {
				nss = append(nss, f.NS)
			}
		}
	}
	for _, ns := range nss {
		var s sides
		lFile, rFile := primary.File(ns), (*snapshot.File)(nil)
		if lFile != nil && lFile.Err == nil {
			s.lf, s.ls = lFile.Tree, lFile.Snap
		}
		if !isPrimary {
			rFile = l.File(ns)
			if rFile != nil && rFile.Err == nil {
				s.rf, s.rs = rFile.Tree, rFile.Snap
			}
		}
		parent, depth := "", 0
		if namespaced {
			r := Row{ID: RowID(ns, nil), Kind: RowNamespace, NS: ns, Key: ns, Dotted: ns + ":"}
			if lFile != nil && lFile.Exists {
				r.Left = &Cell{Kind: "object", Present: true, State: snapshot.Unchanged}
			}
			if rFile != nil && rFile.Exists {
				r.Right = &Cell{Kind: "object", Present: true, State: snapshot.Unchanged}
			}
			attach(&r)
			v.Rows = append(v.Rows, r)
			parent, depth = r.ID, 1
		}
		v.Rows = appendRows(v.Rows, ns, i18n.Path{}, s, parent, depth, attach)
	}
	return v, nil
}

func files(l *snapshot.Language) []FileInfo {
	out := []FileInfo{}
	for _, f := range l.Files {
		fi := FileInfo{NS: f.NS, Rel: f.Rel, Exists: f.Exists}
		if f.Err != nil {
			fi.ReadOnly, fi.Error = true, f.Err.Error()
		}
		out = append(out, fi)
	}
	return out
}

func rowProblems(ps []validate.Problem) []RowProblem {
	out := make([]RowProblem, 0, len(ps))
	for _, p := range ps {
		out = append(out, RowProblem{ID: p.ID, Level: p.Level, Message: p.Message})
	}
	return out
}

func appendRows(rows []Row, ns string, at i18n.Path, s sides, parent string, depth int, attach func(*Row)) []Row {
	for _, k := range MergeKeys(s.lf.Keys(), s.ls.Keys(), s.rf.Keys(), s.rs.Keys()) {
		c := s.child(k)
		p := at.Child(k)
		r := Row{ID: RowID(ns, p), Parent: parent, Depth: depth, NS: ns, Path: p.ID(), Key: k, Dotted: p.Dotted(), Kind: RowToken}
		if pk, ok := i18n.SplitPlural(k); ok {
			r.Plural = pk.Form
		}
		if c.anyContainer() {
			r.Kind = RowNode
		}
		r.Left, r.Right = cell(c.lf, c.ls), cell(c.rf, c.rs)
		attach(&r)
		rows = append(rows, r)
		if r.Kind == RowNode {
			rows = appendRows(rows, ns, p, c, r.ID, depth+1, attach)
		}
	}
	return rows
}

// cell describes one side of a row from the file's and the snapshot's
// node at that key; nil when neither has it.
func cell(f, s *i18n.Node) *Cell {
	switch {
	case f == nil && s == nil:
		return nil
	case f.IsContainer():
		return &Cell{Kind: f.Kind.String(), Present: true, State: snapshot.Unchanged}
	case f == nil && s.IsContainer():
		return &Cell{Kind: s.Kind.String(), State: snapshot.Deleted}
	}
	var snap *i18n.Node
	if !s.IsContainer() {
		snap = s
	}
	c := &Cell{State: snapshot.Classify(f, snap), Present: f != nil}
	if f != nil {
		c.Kind, c.Value = f.Kind.String(), f.Str
	} else {
		c.Kind, c.Value = snap.Kind.String(), snap.Str
	}
	if snap != nil && (f == nil || f.Kind != snap.Kind || f.Str != snap.Str) {
		prev := snap.Str
		c.Previous = &prev
	}
	return c
}

// MergeKeys merges the key orders of several sources into one: the first
// source's order, then each key the others add placed right after the key
// it follows in its own source (or first, when it leads its source). Every
// key appears once.
func MergeKeys(sources ...[]string) []string {
	var out []string
	pos := map[string]bool{}
	for i, src := range sources {
		if i == 0 {
			for _, k := range src {
				if !pos[k] {
					pos[k] = true
					out = append(out, k)
				}
			}
			continue
		}
		prev := ""
		havePrev := false
		for _, k := range src {
			if !pos[k] {
				at := 0
				if havePrev {
					at = slices.Index(out, prev) + 1
				}
				out = slices.Insert(out, at, k)
				pos[k] = true
			}
			prev, havePrev = k, true
		}
	}
	return out
}
