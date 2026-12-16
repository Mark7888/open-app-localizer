package update

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

const testAsset = "OpenAppLocalizer-Windows-x64.exe"

// release is one channel's published files, as a fake GitHub serves them.
type release struct {
	manifest []byte
	sig      []byte
	files    map[string][]byte
}

// fakeGitHub serves releases/latest/download/… and
// releases/download/channel-beta/… from memory.
type fakeGitHub struct {
	mu       sync.Mutex
	channels map[string]*release
}

func (f *fakeGitHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var rel *release
	var name string
	switch {
	case strings.HasPrefix(r.URL.Path, "/releases/latest/download/"):
		rel, name = f.channels["stable"], strings.TrimPrefix(r.URL.Path, "/releases/latest/download/")
	case strings.HasPrefix(r.URL.Path, "/releases/download/channel-beta/"):
		rel, name = f.channels["beta"], strings.TrimPrefix(r.URL.Path, "/releases/download/channel-beta/")
	}
	if rel == nil {
		http.NotFound(w, r)
		return
	}
	switch name {
	case "manifest-desktop.json":
		_, _ = w.Write(rel.manifest)
	case "manifest-desktop.json.sig":
		_, _ = w.Write(rel.sig)
	default:
		b, ok := rel.files[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(b)
	}
}

// publish signs a manifest for payload and puts it on channel. The manifest
// names manifestChannel, which a test sets to something else to replay it.
func (f *fakeGitHub) publish(t *testing.T, key ed25519.PrivateKey, channel, manifestChannel string, stamp int64, payload, served []byte) {
	t.Helper()
	sum := sha256.Sum256(payload)
	m := Manifest{
		Schema: 1, Platform: "desktop", Repository: Repository,
		Version: "1.0." + channel, Numeric: "1.0.0", Stamp: stamp, Channel: manifestChannel,
		Commit: strings.Repeat("a", 40),
		Files:  []File{{Name: testAsset, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(payload))}},
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.channels == nil {
		f.channels = map[string]*release{}
	}
	f.channels[channel] = &release{manifest: b, sig: ed25519.Sign(key, b), files: map[string][]byte{testAsset: served}}
}

// fakeApplier records what the manager asks of it.
type fakeApplier struct {
	mu         sync.Mutex
	notReady   error
	installed  [][]byte
	relaunched int
}

func (a *fakeApplier) Ready() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.notReady
}

func (a *fakeApplier) Install(_ context.Context, path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.installed = append(a.installed, b)
	return nil
}

func (a *fakeApplier) Relaunch() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.relaunched++
	return nil
}

type harness struct {
	m       *Manager
	gh      *fakeGitHub
	key     ed25519.PrivateKey
	applier *fakeApplier
	quit    chan struct{}
}

func newHarness(t *testing.T, current BuildView) *harness {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	gh := &fakeGitHub{}
	srv := httptest.NewServer(gh)
	t.Cleanup(srv.Close)
	h := &harness{gh: gh, key: priv, applier: &fakeApplier{}, quit: make(chan struct{}, 1)}
	h.m, err = New(Options{
		CacheDir:    t.TempDir(),
		Applier:     h.applier,
		Quit:        func() { h.quit <- struct{}{} },
		Current:     current,
		Asset:       testAsset,
		ReleaseBase: srv.URL + "/releases",
		Key:         pub,
		Client:      &http.Client{Timeout: 10 * time.Second},
	})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func stableBuild(stamp int64) BuildView {
	return BuildView{Version: "1.0.0", Channel: "stable", Commit: strings.Repeat("b", 40), Stamp: stamp}
}

func TestCheckFindsANewerBuildAndInstallsIt(t *testing.T) {
	t.Parallel()
	h := newHarness(t, stableBuild(100))
	payload := []byte("the new build")
	h.gh.publish(t, h.key, "stable", "stable", 200, payload, payload)
	h.m.SetPreferences(Preferences{Channel: "stable"})

	v, err := h.m.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if v.State != StateAvailable || v.Available == nil || v.Available.Stamp != 200 || !v.Available.Signed {
		t.Fatalf("after check: %+v", v)
	}
	if _, err := h.m.Install(context.Background(), InstallRequest{}); err != nil {
		t.Fatal(err)
	}
	<-h.quit
	if len(h.applier.installed) != 1 || string(h.applier.installed[0]) != string(payload) || h.applier.relaunched != 1 {
		t.Errorf("installed %q, relaunched %d times", h.applier.installed, h.applier.relaunched)
	}
	if got := h.m.Status().State; got != StateRestarting {
		t.Errorf("state = %s, want %s", got, StateRestarting)
	}
}

func TestUpToDateAndNothingPublished(t *testing.T) {
	t.Parallel()
	h := newHarness(t, stableBuild(100))
	h.m.SetPreferences(Preferences{Channel: "stable"})
	v, err := h.m.Check(context.Background())
	if err != nil || v.State != StateUpToDate || !strings.Contains(v.Message, "nothing has been published") {
		t.Errorf("nothing published: %+v, %v", v, err)
	}
	h.gh.publish(t, h.key, "stable", "stable", 100, []byte("x"), []byte("x"))
	v, err = h.m.Check(context.Background())
	if err != nil || v.State != StateUpToDate || v.Available != nil {
		t.Errorf("same build: %+v, %v", v, err)
	}
	if _, err := h.m.Install(context.Background(), InstallRequest{}); !errors.Is(err, ErrNothingToDo) {
		t.Errorf("install with nothing on offer: err = %v, want ErrNothingToDo", err)
	}
}

func TestAnOlderBuildNeedsConsent(t *testing.T) {
	t.Parallel()
	h := newHarness(t, BuildView{Version: "1.1.0-dev", Channel: "beta", Stamp: 300})
	h.gh.publish(t, h.key, "stable", "stable", 200, []byte("x"), []byte("x"))
	h.m.SetPreferences(Preferences{Channel: "stable"})
	v, err := h.m.Check(context.Background())
	if err != nil || v.Available == nil || !v.Available.Older {
		t.Fatalf("switching to an older channel: %+v, %v", v, err)
	}
	if _, err := h.m.Install(context.Background(), InstallRequest{}); err == nil {
		t.Fatal("an older build installed without consent")
	}
	if _, err := h.m.Install(context.Background(), InstallRequest{AllowOlder: true}); err != nil {
		t.Fatal(err)
	}
	<-h.quit
}

func TestBadDownloadsAreRefused(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		setup func(h *harness)
	}{
		{"wrong checksum", func(h *harness) {
			h.gh.publish(t, h.key, "stable", "stable", 200, []byte("vouched for"), []byte("something else"))
		}},
		{"manifest from another channel", func(h *harness) {
			h.gh.publish(t, h.key, "stable", "beta", 200, []byte("x"), []byte("x"))
		}},
		{"signed with another key", func(h *harness) {
			_, other, _ := ed25519.GenerateKey(rand.Reader)
			h.gh.publish(t, other, "stable", "stable", 200, []byte("x"), []byte("x"))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t, stableBuild(100))
			tc.setup(h)
			h.m.SetPreferences(Preferences{Channel: "stable"})
			_, checkErr := h.m.Check(context.Background())
			var installErr error
			if checkErr == nil {
				_, installErr = h.m.Install(context.Background(), InstallRequest{})
			}
			if checkErr == nil && installErr == nil {
				t.Fatal("the build was installed")
			}
			if len(h.applier.installed) != 0 {
				t.Errorf("the applier was given %d builds", len(h.applier.installed))
			}
			if got := h.m.Status().State; got != StateError {
				t.Errorf("state = %s, want %s", got, StateError)
			}
		})
	}
}

func TestALocalBuildNeverReplacesItself(t *testing.T) {
	t.Parallel()
	h := newHarness(t, BuildView{Version: "0.0.0-local", Channel: "local"})
	h.gh.publish(t, h.key, "stable", "stable", 200, []byte("x"), []byte("x"))
	h.m.SetPreferences(Preferences{Channel: "stable"})
	v, err := h.m.Check(context.Background())
	if err != nil || v.CanInstall || !strings.Contains(v.CannotInstall, "development build") {
		t.Fatalf("local build: %+v, %v", v, err)
	}
	if _, err := h.m.Install(context.Background(), InstallRequest{}); err == nil {
		t.Error("a local build installed an update")
	}
}

func TestCannotInstallOffersTheDownloadPage(t *testing.T) {
	t.Parallel()
	h := newHarness(t, stableBuild(100))
	h.applier.notReady = errors.New("cannot write to /usr/bin")
	h.gh.publish(t, h.key, "beta", "beta", 200, []byte("x"), []byte("x"))
	h.m.SetPreferences(Preferences{Channel: "beta"})
	v, err := h.m.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if v.CanInstall || v.CannotInstall != "cannot write to /usr/bin" || !strings.HasSuffix(v.DownloadPage, "/releases/tag/channel-beta") {
		t.Errorf("view = %+v", v)
	}
}

func TestChangingChannelForgetsTheOffer(t *testing.T) {
	t.Parallel()
	h := newHarness(t, stableBuild(100))
	h.gh.publish(t, h.key, "stable", "stable", 200, []byte("x"), []byte("x"))
	h.m.SetPreferences(Preferences{Channel: "stable"})
	if _, err := h.m.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	h.m.SetPreferences(Preferences{Channel: "beta"})
	if v := h.m.Status(); v.Available != nil || v.State != StateIdle {
		t.Errorf("after a channel change: %+v", v)
	}
}
