package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// The committed key must parse, or every build ships an updater that refuses
// everything.
func TestTheEmbeddedSigningKeyParses(t *testing.T) {
	t.Parallel()
	key, err := SigningKey()
	if err != nil {
		t.Fatal(err)
	}
	if len(key) != ed25519.PublicKeySize {
		t.Fatalf("key is %d bytes, want %d", len(key), ed25519.PublicKeySize)
	}
}

func TestAssetName(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		goos, goarch string
		rosetta      bool
		want         string
		platform     string
	}{
		{"darwin", "arm64", false, "OpenAppLocalizer-macOS-arm64.zip", "macOS-arm64"},
		{"darwin", "amd64", false, "OpenAppLocalizer-macOS-x64.zip", "macOS-x64"},
		{"darwin", "amd64", true, "OpenAppLocalizer-macOS-arm64.zip", "macOS-arm64"},
		{"windows", "amd64", false, "OpenAppLocalizer-Windows-x64.exe", "Windows-x64"},
		{"linux", "amd64", false, "OpenAppLocalizer-Linux-amd64.tar.gz", "Linux-amd64"},
		{"linux", "arm64", false, "OpenAppLocalizer-Linux-arm64.tar.gz", "Linux-arm64"},
	} {
		got, err := assetName(tc.goos, tc.goarch, tc.rosetta)
		if err != nil || got != tc.want {
			t.Errorf("assetName(%s, %s, %v) = %q, %v; want %q", tc.goos, tc.goarch, tc.rosetta, got, err, tc.want)
		}
		if p := platformOf(got); p != tc.platform {
			t.Errorf("platformOf(%q) = %q, want %q", got, p, tc.platform)
		}
	}
	if _, err := assetName("windows", "arm64", false); err == nil {
		t.Error("assetName(windows/arm64) succeeded; no such build is published")
	}
}

func TestVerifyManifest(t *testing.T) {
	t.Parallel()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(Manifest{Schema: 1, Platform: "desktop", Version: "1.0.0", Stamp: 5, Channel: "stable"})
	if _, err := VerifyManifest(data, ed25519.Sign(priv, data), pub); err != nil {
		t.Errorf("a good signature: %v", err)
	}
	tampered := bytes.Replace(data, []byte("stable"), []byte("beta!!"), 1)
	if _, err := VerifyManifest(tampered, ed25519.Sign(priv, data), pub); !errors.Is(err, ErrBadSignature) {
		t.Errorf("tampered manifest: err = %v, want ErrBadSignature", err)
	}
	other, _, _ := ed25519.GenerateKey(rand.Reader)
	if _, err := VerifyManifest(data, ed25519.Sign(priv, data), other); !errors.Is(err, ErrBadSignature) {
		t.Errorf("another key: err = %v, want ErrBadSignature", err)
	}
	android, _ := json.Marshal(Manifest{Schema: 1, Platform: "android", Version: "1.0.0", Stamp: 5})
	if _, err := VerifyManifest(android, ed25519.Sign(priv, android), pub); err == nil {
		t.Error("a manifest for another platform was accepted")
	}
}

func TestSwapIn(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cur, next, prev := filepath.Join(dir, "app"), filepath.Join(dir, "app.new"), filepath.Join(dir, "app.old")
	for path, content := range map[string]string{cur: "v1", next: "v2", prev: "v0"} {
		if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := swapIn(cur, next, prev); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{cur: "v2", prev: "v1"} {
		if b, _ := os.ReadFile(path); string(b) != want {
			t.Errorf("%s = %q, want %q", filepath.Base(path), b, want)
		}
	}
	if _, err := os.Stat(next); !os.IsNotExist(err) {
		t.Errorf("%s still exists", next)
	}

	// A failed second rename puts the running build back.
	if err := swapIn(cur, filepath.Join(dir, "missing"), prev); err == nil {
		t.Fatal("swapping in a missing file succeeded")
	}
	if b, _ := os.ReadFile(cur); string(b) != "v2" {
		t.Errorf("after a failed swap the running build is %q, want v2", b)
	}
}

func tarGz(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, content := range files {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(content)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestExtractBinary(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	good := filepath.Join(dir, "good.tar.gz")
	if err := os.WriteFile(good, tarGz(t, map[string]string{
		"OpenAppLocalizer-Linux-amd64/LICENSE":            "MPL",
		"OpenAppLocalizer-Linux-amd64/open-app-localizer": "ELF binary",
	}), 0o600); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(dir, "out")
	if err := extractBinary(good, dst); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(dst)
	info, _ := os.Stat(dst)
	if string(b) != "ELF binary" {
		t.Errorf("extracted %q, want the binary", b)
	}
	// Windows file modes have no executable bit; the Linux applier is the
	// only caller, and there it must be set.
	if runtime.GOOS != "windows" && info.Mode()&0o100 == 0 {
		t.Errorf("extracted with mode %v, want it executable", info.Mode())
	}

	bad := filepath.Join(dir, "bad.tar.gz")
	if err := os.WriteFile(bad, tarGz(t, map[string]string{"README": "x"}), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := extractBinary(bad, filepath.Join(dir, "out2")); err == nil {
		t.Error("an archive without the binary was accepted")
	}
}
