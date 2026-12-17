// Package undo keeps the undo and redo history of the files OAL changes
// (SPEC §15). Every operation that writes files is one entry holding each
// file's content before and after. Histories are per file: undo in a file
// goes back only through that file's entries. An entry that touched several
// files (Approve all, a rename in every language) is undone or redone as a
// whole, in every file it touched.
//
// History lives in memory only: it is cleared on restart, and the app
// clears it on an outside change to a file, a branch switch, a pull and
// Apply (SPEC §15.4).
package undo

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
)

// MaxEntries bounds the history: the oldest entries are dropped beyond it,
// so many large multi-file entries cannot grow memory without limit.
const MaxEntries = 200

// Errors of Undo and Redo.
var (
	// ErrNothing is an undo or redo with no entry to take.
	ErrNothing = errors.New("nothing to undo")
	// ErrNothingToRedo is a redo with no entry to take.
	ErrNothingToRedo = errors.New("nothing to redo")
	// ErrBlocked is a multi-file entry that is not the newest in one of
	// its other files: undoing it would also throw away the later change
	// there.
	ErrBlocked = errors.New("undo the later changes in the other files first")
	// ErrStale is a file whose content is not what the entry left: it
	// changed in a way the history does not know about. Its history is
	// cleared.
	ErrStale = errors.New("the file changed since; its undo history was cleared")
)

// Version is a file's content at one point; Exists is false for a file
// that was not there.
type Version struct {
	Exists bool
	Data   []byte
}

// Change is what one operation did to one file on disk.
type Change struct {
	Path   string
	Before Version
	After  Version
}

// Entry is one operation: the files it changed, grouped under the history
// keys they belong to (a language file and its snapshot share one key).
type Entry struct {
	// Label says what the operation was, for logs.
	Label   string
	Keys    []string
	Changes []Change
	seq     int
}

// FS reads and writes the files an entry restores.
type FS interface {
	ReadFile(path string) ([]byte, error)
	WriteFile(path string, data []byte) error
	Remove(path string) error
	// Exists reports whether path is there.
	Exists(path string) bool
}

// History is the undo and redo stacks of every file. It is not safe for
// concurrent use; the app guards it with the repository's lock.
type History struct {
	seq  int
	undo map[string][]*Entry
	redo map[string][]*Entry
}

// New returns an empty history.
func New() *History {
	return &History{undo: map[string][]*Entry{}, redo: map[string][]*Entry{}}
}

// Record adds an entry: it becomes the newest undo entry of every key it
// names, and clears their redo stacks. Changes that changed nothing are
// dropped; an entry without changes is not recorded.
func (h *History) Record(label string, keys []string, changes []Change) {
	changes = slices.DeleteFunc(slices.Clone(changes), func(c Change) bool {
		return c.Before.Exists == c.After.Exists && bytes.Equal(c.Before.Data, c.After.Data)
	})
	if len(changes) == 0 || len(keys) == 0 {
		return
	}
	h.seq++
	e := &Entry{Label: label, Keys: dedupe(keys), Changes: changes, seq: h.seq}
	for _, k := range e.Keys {
		h.undo[k] = append(h.undo[k], e)
		delete(h.redo, k)
	}
	h.trim()
}

func dedupe(keys []string) []string {
	out := slices.Clone(keys)
	slices.Sort(out)
	return slices.Compact(out)
}

// trim drops the oldest entries beyond MaxEntries.
func (h *History) trim() {
	all := map[*Entry]bool{}
	for _, s := range h.undo {
		for _, e := range s {
			all[e] = true
		}
	}
	if len(all) <= MaxEntries {
		return
	}
	entries := make([]*Entry, 0, len(all))
	for e := range all {
		entries = append(entries, e)
	}
	slices.SortFunc(entries, func(a, b *Entry) int { return a.seq - b.seq })
	drop := map[*Entry]bool{}
	for _, e := range entries[:len(entries)-MaxEntries] {
		drop[e] = true
	}
	for k, s := range h.undo {
		s = slices.DeleteFunc(s, func(e *Entry) bool { return drop[e] })
		if len(s) == 0 {
			delete(h.undo, k)
		} else {
			h.undo[k] = s
		}
	}
}

// CanUndo reports whether any of keys has an entry to undo.
func (h *History) CanUndo(keys ...string) bool { return newest(h.undo, keys) != nil }

// CanRedo reports whether any of keys has an entry to redo.
func (h *History) CanRedo(keys ...string) bool { return newest(h.redo, keys) != nil }

// newest is the newest entry on top of the stacks of keys.
func newest(stacks map[string][]*Entry, keys []string) *Entry {
	var best *Entry
	for _, k := range keys {
		s := stacks[k]
		if len(s) == 0 {
			continue
		}
		if e := s[len(s)-1]; best == nil || e.seq > best.seq {
			best = e
		}
	}
	return best
}

// Undo undoes the newest entry of keys (normally the active file's one
// key), in every file it touched, and moves it to their redo stacks.
func (h *History) Undo(fsys FS, keys ...string) (*Entry, error) {
	e := newest(h.undo, keys)
	if e == nil {
		return nil, ErrNothing
	}
	if err := h.move(fsys, e, h.undo, h.redo, func(c Change) (Version, Version) { return c.After, c.Before }); err != nil {
		return nil, err
	}
	return e, nil
}

// Redo redoes the newest undone entry of keys, in every file it touched.
func (h *History) Redo(fsys FS, keys ...string) (*Entry, error) {
	e := newest(h.redo, keys)
	if e == nil {
		return nil, ErrNothingToRedo
	}
	if err := h.move(fsys, e, h.redo, h.undo, func(c Change) (Version, Version) { return c.Before, c.After }); err != nil {
		return nil, err
	}
	return e, nil
}

// move checks that e is on top of from in every key and that every file
// holds what e expects (want), then writes each file's other version and
// moves e from one stack to the other.
func (h *History) move(fsys FS, e *Entry, from, to map[string][]*Entry, versions func(Change) (want, put Version)) error {
	for _, k := range e.Keys {
		s := from[k]
		if len(s) == 0 || s[len(s)-1] != e {
			return fmt.Errorf("%s: %w", k, ErrBlocked)
		}
	}
	for _, c := range e.Changes {
		want, _ := versions(c)
		if !matches(fsys, c.Path, want) {
			for _, k := range e.Keys {
				h.Clear(k)
			}
			return fmt.Errorf("%s: %w", c.Path, ErrStale)
		}
	}
	var errs []error
	for _, c := range e.Changes {
		_, put := versions(c)
		if put.Exists {
			errs = append(errs, fsys.WriteFile(c.Path, put.Data))
		} else {
			errs = append(errs, fsys.Remove(c.Path))
		}
	}
	for _, k := range e.Keys {
		from[k] = from[k][:len(from[k])-1]
		if len(from[k]) == 0 {
			delete(from, k)
		}
		to[k] = append(to[k], e)
	}
	return errors.Join(errs...)
}

func matches(fsys FS, path string, v Version) bool {
	if !v.Exists {
		return !fsys.Exists(path)
	}
	b, err := fsys.ReadFile(path)
	return err == nil && bytes.Equal(b, v.Data)
}

// Clear drops the history of one key. An entry that also touched other
// files leaves their histories too: it can no longer be undone as a whole.
func (h *History) Clear(key string) {
	var gone []*Entry
	gone = append(gone, h.undo[key]...)
	gone = append(gone, h.redo[key]...)
	delete(h.undo, key)
	delete(h.redo, key)
	for _, e := range gone {
		for _, k := range e.Keys {
			h.undo[k] = slices.DeleteFunc(h.undo[k], func(x *Entry) bool { return x == e })
			h.redo[k] = slices.DeleteFunc(h.redo[k], func(x *Entry) bool { return x == e })
			if len(h.undo[k]) == 0 {
				delete(h.undo, k)
			}
			if len(h.redo[k]) == 0 {
				delete(h.redo, k)
			}
		}
	}
}

// ClearAll drops every history (branch switch, pull, Apply).
func (h *History) ClearAll() {
	h.undo = map[string][]*Entry{}
	h.redo = map[string][]*Entry{}
}
