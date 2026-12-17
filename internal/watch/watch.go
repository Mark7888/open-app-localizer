// Package watch tells OAL when files of the open repository change outside
// the app (SPEC §10.7): it watches folders with fsnotify, waits until the
// events have been quiet for a moment (debounce), drops OAL's own writes,
// and reports the paths that changed.
package watch

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

// Debounce is how long the events must be quiet before the changes are
// reported (SPEC §10.7).
const Debounce = 200 * time.Millisecond

// Own remembers OAL's own writes by path and content hash, so the watcher
// can tell them from outside edits (SPEC §10.7). It also remembers what the
// watcher last reported, so the same content is not reported twice. Only the last write per
// path is kept: an outside edit after it has other content and is
// reported. It is safe for concurrent use.
type Own struct {
	mu sync.Mutex
	// hashes maps a path to the hash of what OAL last wrote there, or to
	// nil when OAL deleted it.
	hashes map[string][]byte
}

// NewOwn returns an empty registry.
func NewOwn() *Own { return &Own{hashes: map[string][]byte{}} }

// Wrote records that OAL wrote data to path.
func (o *Own) Wrote(path string, data []byte) {
	h := sha256.Sum256(data)
	o.mu.Lock()
	o.hashes[filepath.Clean(path)] = h[:]
	o.mu.Unlock()
}

// Removed records that OAL deleted path.
func (o *Own) Removed(path string) {
	o.mu.Lock()
	o.hashes[filepath.Clean(path)] = nil
	o.mu.Unlock()
}

// Saw records path as it is now, after the watcher reported it as an
// outside change. One write can arrive as several events (a replace by
// rename is a remove and a create on macOS, and Windows reports some
// writes twice), and the later ones can come after the debounce has fired;
// without this a late event for content already reported would count as a
// second outside edit and clear undo history recorded since (SPEC §10.7,
// §15.4).
// Folders and unreadable files are forgotten, so they are always reported.
func (o *Own) Saw(path string) {
	path = filepath.Clean(path)
	var h []byte
	fi, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil || fi.IsDir():
		o.forget(path)
		return
	default:
		b, err := os.ReadFile(path)
		if err != nil {
			o.forget(path)
			return
		}
		sum := sha256.Sum256(b)
		h = sum[:]
	}
	o.mu.Lock()
	o.hashes[path] = h
	o.mu.Unlock()
}

func (o *Own) forget(path string) {
	o.mu.Lock()
	delete(o.hashes, path)
	o.mu.Unlock()
}

// IsOwn reports whether path is as OAL last left it: OAL deleted it and it
// is still gone, or OAL wrote it and it still holds what OAL wrote.
func (o *Own) IsOwn(path string) bool {
	path = filepath.Clean(path)
	o.mu.Lock()
	h, ok := o.hashes[path]
	o.mu.Unlock()
	if !ok {
		return false
	}
	fi, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return h == nil
	}
	if err != nil || h == nil || fi.IsDir() {
		return false
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	sum := sha256.Sum256(b)
	return bytes.Equal(sum[:], h)
}

// Options configure a Watcher.
type Options struct {
	// OnChange receives the paths that changed, after the events have been
	// quiet for Debounce. It is called on the watcher's goroutine.
	OnChange func(paths []string)
	// Own holds OAL's own writes, which are not reported, and what was
	// last reported, which is not reported again while unchanged. Nil
	// reports everything.
	Own *Own
	// After waits like time.After; tests drive the debounce with it. Nil
	// means time.After.
	After  func(time.Duration) <-chan time.Time
	Logger *slog.Logger
}

// Watcher watches folders until Close. It owns one goroutine.
type Watcher struct {
	fs   *fsnotify.Watcher
	opts Options
	stop chan struct{}
	done chan struct{}

	mu sync.Mutex
	// recursive are the roots whose new subfolders are watched too.
	recursive []string
}

// New starts a watcher with nothing watched yet.
func New(opts Options) (*Watcher, error) {
	fw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, fmt.Errorf("start the file watcher: %w", err)
	}
	if opts.After == nil {
		opts.After = time.After
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	w := &Watcher{fs: fw, opts: opts, stop: make(chan struct{}), done: make(chan struct{})}
	go w.loop()
	return w, nil
}

// Watch watches dir; with recursive, every folder below it as well,
// including those created later.
func (w *Watcher) Watch(dir string, recursive bool) error {
	dir = filepath.Clean(dir)
	if !recursive {
		if err := w.fs.Add(dir); err != nil {
			return fmt.Errorf("watch %s: %w", dir, err)
		}
		return nil
	}
	w.mu.Lock()
	if !slices.Contains(w.recursive, dir) {
		w.recursive = append(w.recursive, dir)
	}
	w.mu.Unlock()
	return w.addTree(dir)
}

func (w *Watcher) addTree(dir string) error {
	//nolint:wrapcheck // The walk function wraps its own errors.
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == dir {
				return fmt.Errorf("watch %s: %w", dir, err)
			}
			return fs.SkipDir
		}
		if !d.IsDir() {
			return nil
		}
		if err := w.fs.Add(p); err != nil {
			return fmt.Errorf("watch %s: %w", p, err)
		}
		return nil
	})
}

// Unwatch stops watching dir and every folder watched below it. On
// Windows a watched folder is held open and cannot be renamed or removed,
// nor can the folders above it, so callers release a tree before moving
// or deleting folders in it and watch it again afterwards.
func (w *Watcher) Unwatch(dir string) {
	dir = filepath.Clean(dir)
	w.mu.Lock()
	w.recursive = slices.DeleteFunc(w.recursive, func(r string) bool { return r == dir })
	w.mu.Unlock()
	for _, p := range w.fs.WatchList() {
		if p == dir || strings.HasPrefix(p, dir+string(filepath.Separator)) {
			// A folder that is already gone is no longer watched anyway.
			_ = w.fs.Remove(p)
		}
	}
}

// underRecursive reports whether p lies in a folder watched recursively.
func (w *Watcher) underRecursive(p string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, r := range w.recursive {
		if p == r || strings.HasPrefix(p, r+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// Close stops the watcher and waits for its goroutine. OnChange is not
// called after Close returns.
func (w *Watcher) Close() {
	select {
	case <-w.stop:
	default:
		close(w.stop)
	}
	<-w.done
	_ = w.fs.Close()
}

// isTemp reports whether name is a temporary file of an atomic write
// (internal/fsx names them ".<name>.tmp-<random>").
func isTemp(name string) bool {
	return strings.HasPrefix(name, ".") && strings.Contains(name, ".tmp-")
}

func (w *Watcher) loop() {
	defer close(w.done)
	pending := map[string]bool{}
	var quiet <-chan time.Time
	for {
		select {
		case <-w.stop:
			return
		case ev, ok := <-w.fs.Events:
			if !ok {
				return
			}
			if isTemp(filepath.Base(ev.Name)) || ev.Op == fsnotify.Chmod {
				continue
			}
			if ev.Has(fsnotify.Create) && w.underRecursive(ev.Name) {
				if fi, err := os.Stat(ev.Name); err == nil && fi.IsDir() {
					if err := w.addTree(ev.Name); err != nil {
						w.opts.Logger.Warn("a new folder could not be watched", "error", err)
					}
				}
			}
			pending[filepath.Clean(ev.Name)] = true
			quiet = w.opts.After(Debounce)
		case err, ok := <-w.fs.Errors:
			if !ok {
				return
			}
			w.opts.Logger.Warn("file watcher error", "error", err)
		case <-quiet:
			quiet = nil
			var changed []string
			for p := range pending {
				if w.opts.Own == nil {
					changed = append(changed, p)
				} else if !w.opts.Own.IsOwn(p) {
					w.opts.Own.Saw(p)
					changed = append(changed, p)
				}
			}
			clear(pending)
			if len(changed) == 0 {
				continue
			}
			slices.Sort(changed)
			select {
			case <-w.stop:
				return
			default:
			}
			w.opts.OnChange(changed)
		}
	}
}
