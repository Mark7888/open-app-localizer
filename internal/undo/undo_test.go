package undo

import (
	"errors"
	"io/fs"
	"maps"
	"testing"
)

// memFS is an in-memory FS.
type memFS map[string]string

func (m memFS) ReadFile(p string) ([]byte, error) {
	v, ok := m[p]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return []byte(v), nil
}

func (m memFS) WriteFile(p string, b []byte) error { m[p] = string(b); return nil }
func (m memFS) Remove(p string) error              { delete(m, p); return nil }
func (m memFS) Exists(p string) bool               { _, ok := m[p]; return ok }

// write changes files in m and records it as one entry.
func write(h *History, m memFS, label string, keys []string, files map[string]string) {
	var cs []Change
	for p, v := range files {
		old, ok := m[p]
		c := Change{Path: p, Before: Version{Exists: ok, Data: []byte(old)}, After: Version{Exists: v != "", Data: []byte(v)}}
		if v == "" {
			delete(m, p)
		} else {
			m[p] = v
		}
		cs = append(cs, c)
	}
	h.Record(label, keys, cs)
}

func TestPerFileHistory(t *testing.T) {
	t.Parallel()
	m := memFS{"a": "a0", "b": "b0"}
	h := New()
	write(h, m, "a1", []string{"a"}, map[string]string{"a": "a1"})
	write(h, m, "b1", []string{"b"}, map[string]string{"b": "b1"})
	write(h, m, "a2", []string{"a"}, map[string]string{"a": "a2"})

	// Undo in b goes back through b only, even though a changed later.
	e, err := h.Undo(m, "b")
	if err != nil || e.Label != "b1" {
		t.Fatalf("Undo(b) = %v, %v", e, err)
	}
	want := memFS{"a": "a2", "b": "b0"}
	if !maps.Equal(m, want) {
		t.Errorf("files = %v, want %v", m, want)
	}
	if _, err := h.Undo(m, "b"); !errors.Is(err, ErrNothing) {
		t.Errorf("second Undo(b) err = %v, want %v", err, ErrNothing)
	}
	if _, err := h.Undo(m, "a"); err != nil {
		t.Fatal(err)
	}
	if got := m["a"]; got != "a1" {
		t.Errorf("a = %q, want a1", got)
	}
	if _, err := h.Redo(m, "a"); err != nil {
		t.Fatal(err)
	}
	if got := m["a"]; got != "a2" {
		t.Errorf("a after redo = %q, want a2", got)
	}
	// A new entry clears the redo stack.
	if _, err := h.Undo(m, "a"); err != nil {
		t.Fatal(err)
	}
	write(h, m, "a3", []string{"a"}, map[string]string{"a": "a3"})
	if h.CanRedo("a") {
		t.Error("CanRedo(a) after a new entry = true, want false")
	}
}

func TestMultiFileEntry(t *testing.T) {
	t.Parallel()
	m := memFS{"a": "a0", "b": "b0"}
	h := New()
	write(h, m, "both", []string{"a", "b"}, map[string]string{"a": "a1", "b": "b1", "new": "n"})
	e, err := h.Undo(m, "b")
	if err != nil || e.Label != "both" {
		t.Fatalf("Undo = %v, %v", e, err)
	}
	if want := (memFS{"a": "a0", "b": "b0"}); !maps.Equal(m, want) {
		t.Errorf("after undo files = %v, want %v", m, want)
	}
	if _, err := h.Redo(m, "a"); err != nil {
		t.Fatal(err)
	}
	if want := (memFS{"a": "a1", "b": "b1", "new": "n"}); !maps.Equal(m, want) {
		t.Errorf("after redo files = %v, want %v", m, want)
	}
	// A later change in b blocks undoing the shared entry from a.
	write(h, m, "b2", []string{"b"}, map[string]string{"b": "b2"})
	if _, err := h.Undo(m, "a"); !errors.Is(err, ErrBlocked) {
		t.Errorf("Undo(a) err = %v, want %v", err, ErrBlocked)
	}
}

func TestStaleAndClear(t *testing.T) {
	t.Parallel()
	m := memFS{"a": "a0", "b": "b0"}
	h := New()
	write(h, m, "a1", []string{"a"}, map[string]string{"a": "a1"})
	m["a"] = "outside"
	if _, err := h.Undo(m, "a"); !errors.Is(err, ErrStale) {
		t.Errorf("Undo err = %v, want %v", err, ErrStale)
	}
	if m["a"] != "outside" || h.CanUndo("a") {
		t.Errorf("a = %q, CanUndo = %v; want untouched and cleared", m["a"], h.CanUndo("a"))
	}

	write(h, m, "both", []string{"a", "b"}, map[string]string{"a": "x", "b": "y"})
	h.Clear("a")
	if h.CanUndo("b") {
		t.Error("CanUndo(b) after clearing a shared entry = true, want false")
	}
	write(h, m, "b", []string{"b"}, map[string]string{"b": "z"})
	h.ClearAll()
	if h.CanUndo("b") {
		t.Error("CanUndo after ClearAll = true")
	}
}

func TestRecordDropsNoOps(t *testing.T) {
	t.Parallel()
	h := New()
	h.Record("same", []string{"a"}, []Change{{Path: "a", Before: Version{Exists: true, Data: []byte("x")}, After: Version{Exists: true, Data: []byte("x")}}})
	if h.CanUndo("a") {
		t.Error("an entry that changed nothing was recorded")
	}
}

func TestTrim(t *testing.T) {
	t.Parallel()
	m := memFS{}
	h := New()
	for i := range MaxEntries + 5 {
		write(h, m, "", []string{"a"}, map[string]string{"a": string(rune('a' + i%26))})
	}
	if n := len(h.undo["a"]); n != MaxEntries {
		t.Errorf("entries = %d, want %d", n, MaxEntries)
	}
}
