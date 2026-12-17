package watch

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestOwnSaw(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	p := filepath.Join(dir, "a.json")
	o := NewOwn()
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	o.Saw(p)
	if !o.IsOwn(p) {
		t.Error("a reported file whose content did not change is reported again")
	}
	if err := os.WriteFile(p, []byte("y"), 0o644); err != nil {
		t.Fatal(err)
	}
	if o.IsOwn(p) {
		t.Error("a new outside edit after a report is not reported")
	}
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	o.Saw(p)
	if !o.IsOwn(p) {
		t.Error("a reported deletion is reported again")
	}
	o.Saw(dir)
	if o.IsOwn(dir) {
		t.Error("a folder is never own")
	}
}

func TestOwn(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	p := filepath.Join(dir, "a.json")
	o := NewOwn()
	if o.IsOwn(p) {
		t.Error("an unknown path is own")
	}
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	o.Wrote(p, []byte("x"))
	if !o.IsOwn(p) {
		t.Error("OAL's write is not own")
	}
	if err := os.WriteFile(p, []byte("y"), 0o644); err != nil {
		t.Fatal(err)
	}
	if o.IsOwn(p) {
		t.Error("an outside edit after OAL's write is own")
	}
	o.Removed(p)
	if o.IsOwn(p) {
		t.Error("a file OAL deleted but that exists again is own")
	}
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if !o.IsOwn(p) {
		t.Error("OAL's deletion is not own")
	}
}

// immediate makes the debounce fire at once, so a test waits only for the
// file system's events.
func immediate(time.Duration) <-chan time.Time {
	c := make(chan time.Time, 1)
	c <- time.Time{}
	return c
}

func TestWatcherReportsOutsideChanges(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "own.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := make(chan []string, 64)
	own := NewOwn()
	w, err := New(Options{Own: own, After: immediate, OnChange: func(p []string) { got <- p }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(w.Close)
	if err := w.Watch(dir, true); err != nil {
		t.Fatal(err)
	}

	// OAL's own write, then a temporary file, then a new folder with a
	// file in it, then an outside edit. Events arrive in order, so once
	// the outside edit is reported the earlier ones have been handled.
	own.Wrote(filepath.Join(dir, "own.json"), []byte(`{"a":1}`))
	if err := os.WriteFile(filepath.Join(dir, "own.json"), []byte(`{"a":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".de.json.tmp-123"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(dir, "de")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	waitFor(t, got, sub)
	inSub := filepath.Join(sub, "common.json")
	if err := os.WriteFile(inSub, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	seen := waitFor(t, got, inSub)
	outside := filepath.Join(dir, "en.json")
	if err := os.WriteFile(outside, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	seen = append(seen, waitFor(t, got, outside)...)
	for _, p := range seen {
		if filepath.Base(p) == "own.json" || filepath.Base(p) == ".de.json.tmp-123" {
			t.Errorf("%s was reported", p)
		}
	}
}

// waitFor collects reported paths until want is among them, and returns
// everything reported meanwhile.
func waitFor(t *testing.T, got <-chan []string, want string) []string {
	t.Helper()
	var all []string
	deadline := time.After(10 * time.Second)
	for {
		select {
		case ps := <-got:
			all = append(all, ps...)
			if slices.Contains(ps, want) {
				return all
			}
		case <-deadline:
			t.Fatalf("%s not reported; got %v", want, all)
		}
	}
}

func TestDebounceWaitsForQuiet(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	timers := make(chan chan time.Time, 16)
	after := func(time.Duration) <-chan time.Time {
		c := make(chan time.Time, 1)
		timers <- c
		return c
	}
	got := make(chan []string, 4)
	w, err := New(Options{After: after, OnChange: func(p []string) { got <- p }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(w.Close)
	if err := w.Watch(dir, false); err != nil {
		t.Fatal(err)
	}
	a, b := filepath.Join(dir, "a.json"), filepath.Join(dir, "b.json")
	if err := os.WriteFile(a, []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	first := <-timers
	if err := os.WriteFile(b, []byte("2"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A new event restarts the wait: the first timer no longer counts.
	var last chan time.Time
	for last == nil {
		select {
		case c := <-timers:
			last = c
		case <-time.After(10 * time.Second):
			t.Fatal("the second event did not restart the debounce")
		}
	}
	first <- time.Time{}
	select {
	case p := <-got:
		t.Fatalf("reported %v before the events were quiet", p)
	default:
	}
	// Drain any further timers (several events per write) and fire the
	// newest.
	for {
		select {
		case c := <-timers:
			last = c
			continue
		default:
		}
		break
	}
	last <- time.Time{}
	var all []string
	deadline := time.After(10 * time.Second)
	for !slices.Contains(all, a) || !slices.Contains(all, b) {
		select {
		case p := <-got:
			all = append(all, p...)
		case c := <-timers:
			c <- time.Time{}
		case <-deadline:
			t.Fatalf("reported %v, want a.json and b.json together", all)
		}
	}
}

func TestUnwatchReleasesTheTree(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	dir := filepath.Join(root, "locales")
	snaps := filepath.Join(dir, ".openapplocalizer", "en")
	if err := os.MkdirAll(snaps, 0o755); err != nil {
		t.Fatal(err)
	}
	w, err := New(Options{After: immediate, OnChange: func([]string) {}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(w.Close)
	if err := w.Watch(root, false); err != nil {
		t.Fatal(err)
	}
	if err := w.Watch(dir, true); err != nil {
		t.Fatal(err)
	}
	w.Unwatch(dir)
	if got := w.fs.WatchList(); !slices.Equal(got, []string{root}) {
		t.Errorf("watched after Unwatch = %v, want only %v", got, []string{root})
	}
	if w.underRecursive(dir) {
		t.Error("the released tree is still recursive")
	}
	// On Windows a watched folder cannot be renamed; released, it can.
	if err := os.Rename(filepath.Join(dir, ".openapplocalizer"), filepath.Join(root, "moved")); err != nil {
		t.Errorf("rename after Unwatch: %v", err)
	}
}
