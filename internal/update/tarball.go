package update

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
)

// linuxBinary is the executable's name inside the Linux .tar.gz
// (.github/workflows/desktop.yml).
const linuxBinary = "open-app-localizer"

// extractBinary copies the linuxBinary entry of the .tar.gz at src to a new
// executable file dst. Nothing else in the archive is written anywhere, so
// an entry's path cannot point outside dst.
func extractBinary(src, dst string) (err error) {
	f, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("open the download: %w", err)
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("read the download: %w", err)
	}
	defer func() { _ = gz.Close() }()
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return fmt.Errorf("the download holds no %s", linuxBinary)
		}
		if err != nil {
			return fmt.Errorf("read the download: %w", err)
		}
		if h.Typeflag != tar.TypeReg || path.Base(h.Name) != linuxBinary {
			continue
		}
		return writeExecutable(dst, io.LimitReader(tr, maxPayloadBytes))
	}
}

func writeExecutable(dst string, r io.Reader) (err error) {
	_ = os.Remove(dst)
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o755)
	if err != nil {
		return fmt.Errorf("create %s: %w", dst, err)
	}
	defer func() {
		if cerr := out.Close(); err == nil && cerr != nil {
			err = fmt.Errorf("close %s: %w", dst, cerr)
		}
		if err != nil {
			_ = os.Remove(dst)
		}
	}()
	if _, err := io.Copy(out, r); err != nil {
		return fmt.Errorf("write %s: %w", dst, err)
	}
	if err := out.Sync(); err != nil {
		return fmt.Errorf("flush %s: %w", dst, err)
	}
	return nil
}
