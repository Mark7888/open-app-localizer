package undo

import (
	"errors"
	"io/fs"
	"os"
	"slices"
)

// Writer writes and deletes files; the snapshot model writes through one.
type Writer interface {
	WriteFile(path string, data []byte) error
	Remove(path string) error
}

// Recorder is a Writer that remembers every file's content before its
// first write in the operation and after its last, so the operation can
// be recorded as one entry.
type Recorder struct {
	w      Writer
	order  []string
	before map[string]Version
	after  map[string]Version
}

// NewRecorder records the writes made through w.
func NewRecorder(w Writer) *Recorder {
	return &Recorder{w: w, before: map[string]Version{}, after: map[string]Version{}}
}

func (r *Recorder) remember(path string) {
	if _, ok := r.before[path]; ok {
		return
	}
	r.order = append(r.order, path)
	b, err := os.ReadFile(path)
	switch {
	case err == nil:
		r.before[path] = Version{Exists: true, Data: b}
	case errors.Is(err, fs.ErrNotExist):
		r.before[path] = Version{}
	default:
		// Unreadable: recorded as absent; undo then refuses as stale
		// rather than writing something wrong.
		r.before[path] = Version{}
	}
}

// WriteFile writes data to path and records it.
func (r *Recorder) WriteFile(path string, data []byte) error {
	r.remember(path)
	err := r.w.WriteFile(path, data)
	if err == nil {
		r.after[path] = Version{Exists: true, Data: slices.Clone(data)}
	}
	return err //nolint:wrapcheck // The writer names the path.
}

// Remove deletes path and records it.
func (r *Recorder) Remove(path string) error {
	r.remember(path)
	err := r.w.Remove(path)
	if err == nil {
		r.after[path] = Version{}
	}
	return err //nolint:wrapcheck // The writer names the path.
}

// Changes are the files written, in the order first written. A file whose
// write failed is left out.
func (r *Recorder) Changes() []Change {
	out := []Change{}
	for _, p := range r.order {
		a, ok := r.after[p]
		if !ok {
			continue
		}
		out = append(out, Change{Path: p, Before: r.before[p], After: a})
	}
	return out
}

// DiskFS is the FS undo restores files with, over a Writer.
type DiskFS struct{ Writer }

// ReadFile reads path from disk.
func (DiskFS) ReadFile(path string) ([]byte, error) { return os.ReadFile(path) } //nolint:wrapcheck // os names the path.

// Exists reports whether path is on disk.
func (DiskFS) Exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
