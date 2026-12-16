// Package logfile is the rotating log file Open App Localizer writes to
// (SPEC §21): <app dir>/logs/oal.log, rolled over to oal.1.log, oal.2.log, …
// once it reaches a size, keeping a fixed number of old files.
//
// Only main configures logging; it wraps this writer in a slog handler.
package logfile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Writer is an io.Writer that appends to a file and rotates it by size. It is
// safe for concurrent use.
type Writer struct {
	dir      string
	base     string // file name without .log
	maxBytes int64
	keep     int

	mu   sync.Mutex
	f    *os.File
	size int64
}

// Open opens (creating if needed) dir/name.log. When the file would grow past
// maxBytes it is renamed to name.1.log, shifting older ones up, and at most
// keep old files are kept.
func Open(dir, name string, maxBytes int64, keep int) (*Writer, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create the log folder %s: %w", dir, err)
	}
	w := &Writer{dir: dir, base: strings.TrimSuffix(name, ".log"), maxBytes: maxBytes, keep: keep}
	if err := w.open(); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *Writer) path(n int) string {
	if n == 0 {
		return filepath.Join(w.dir, w.base+".log")
	}
	return filepath.Join(w.dir, fmt.Sprintf("%s.%d.log", w.base, n))
}

func (w *Writer) open() error {
	f, err := os.OpenFile(w.path(0), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("open the log file: %w", err)
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return fmt.Errorf("stat the log file: %w", err)
	}
	w.f, w.size = f, info.Size()
	return nil
}

// Write implements io.Writer.
func (w *Writer) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.f == nil {
		return 0, errors.New("the log file is closed")
	}
	if w.size > 0 && w.size+int64(len(p)) > w.maxBytes {
		if err := w.rotate(); err != nil {
			return 0, err
		}
	}
	n, err := w.f.Write(p)
	w.size += int64(n)
	if err != nil {
		return n, fmt.Errorf("write the log file: %w", err)
	}
	return n, nil
}

// rotate shifts name.log → name.1.log → name.2.log …, dropping the oldest.
func (w *Writer) rotate() error {
	if err := w.f.Close(); err != nil {
		return fmt.Errorf("close the log file: %w", err)
	}
	w.f = nil
	if err := os.Remove(w.path(w.keep)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove the oldest log file: %w", err)
	}
	for n := w.keep - 1; n >= 0; n-- {
		if err := os.Rename(w.path(n), w.path(n+1)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("rotate the log files: %w", err)
		}
	}
	return w.open()
}

// Close closes the file.
func (w *Writer) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.f == nil {
		return nil
	}
	err := w.f.Close()
	w.f = nil
	if err != nil {
		return fmt.Errorf("close the log file: %w", err)
	}
	return nil
}
