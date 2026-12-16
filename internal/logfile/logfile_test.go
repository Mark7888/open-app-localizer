package logfile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRotation(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	w, err := Open(dir, "oal.log", 20, 2)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	for _, line := range []string{"first line 1234\n", "second line 123\n", "third line 1234\n", "fourth line 123\n"} {
		if _, err := w.Write([]byte(line)); err != nil {
			t.Fatal(err)
		}
	}
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return "<missing>"
		}
		return strings.TrimSpace(string(b))
	}
	for name, want := range map[string]string{
		"oal.log":   "fourth line 123",
		"oal.1.log": "third line 1234",
		"oal.2.log": "second line 123",
		"oal.3.log": "<missing>", // only two old files are kept
	} {
		if got := read(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

func TestAppendsToAnExistingFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "oal.log"), []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	w, err := Open(dir, "oal.log", 1<<20, 3)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("new\n")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "oal.log"))
	if got, want := string(b), "old\nnew\n"; got != want {
		t.Errorf("file = %q, want %q", got, want)
	}
}
