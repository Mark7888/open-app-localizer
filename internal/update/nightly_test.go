package update

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	testToken = "gho_test-token-value-0123456789"
	nightSHA  = "0123456789abcdef0123456789abcdef01234567"
)

// fakeActions is the GitHub API and the artifact storage host, as two
// servers, so a test can tell which one saw the token.
type fakeActions struct {
	api     *httptest.Server
	storage *httptest.Server

	mu         sync.Mutex
	runs       []ghRun
	artifacts  map[int64][]ghArtifact
	blobs      map[int64][]byte
	tokenLeaks []string
}

func newFakeActions(t *testing.T) *fakeActions {
	f := &fakeActions{artifacts: map[int64][]ghArtifact{}, blobs: map[int64][]byte{}}
	f.storage = httptest.NewServer(http.HandlerFunc(f.serveStorage))
	f.api = httptest.NewServer(http.HandlerFunc(f.serveAPI))
	t.Cleanup(f.api.Close)
	t.Cleanup(f.storage.Close)
	return f
}

func (f *fakeActions) serveStorage(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if h := r.Header.Get("Authorization"); h != "" {
		f.tokenLeaks = append(f.tokenLeaks, h)
	}
	var id int64
	if _, err := fmt.Sscanf(r.URL.Path, "/blob/%d", &id); err != nil {
		http.NotFound(w, r)
		return
	}
	_, _ = w.Write(f.blobs[id])
}

func (f *fakeActions) serveAPI(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer "+testToken {
		http.Error(w, `{"message":"Bad credentials"}`, http.StatusUnauthorized)
		return
	}
	repo := "/repos/" + Repository
	p := r.URL.Path
	switch {
	case strings.HasPrefix(p, repo+"/commits/") && strings.HasSuffix(p, "/pulls"):
		writeJSONResponse(w, []ghPull{})
	case strings.HasPrefix(p, repo+"/commits/"):
		ref := strings.TrimPrefix(p, repo+"/commits/")
		if !strings.HasPrefix(nightSHA, ref) {
			http.NotFound(w, r)
			return
		}
		c := ghCommit{SHA: nightSHA, HTMLURL: "https://github.com/" + Repository + "/commit/" + nightSHA}
		c.Commit.Message = "Make the thing\n\nWith details."
		c.Commit.Author.Name = "Someone"
		writeJSONResponse(w, c)
	case p == repo+"/actions/workflows/desktop.yml/runs":
		var out []ghRun
		if r.URL.Query().Get("head_sha") == nightSHA {
			out = f.runs
		}
		writeJSONResponse(w, map[string]any{"workflow_runs": out})
	case strings.HasPrefix(p, repo+"/actions/runs/") && strings.HasSuffix(p, "/artifacts"):
		var id int64
		_, _ = fmt.Sscanf(strings.TrimPrefix(p, repo+"/actions/runs/"), "%d", &id)
		writeJSONResponse(w, map[string]any{"artifacts": f.artifacts[id]})
	case strings.HasPrefix(p, repo+"/actions/artifacts/") && strings.HasSuffix(p, "/zip"):
		var id int64
		_, _ = fmt.Sscanf(strings.TrimPrefix(p, repo+"/actions/artifacts/"), "%d", &id)
		http.Redirect(w, r, fmt.Sprintf("%s/blob/%d?sig=secret-signed-url", f.storage.URL, id), http.StatusFound)
	default:
		http.NotFound(w, r)
	}
}

func writeJSONResponse(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// addRun publishes one run's artifacts: the platform payload and the
// manifest, signed with key unless key is nil.
func (f *fakeActions) addRun(t *testing.T, run ghRun, key ed25519.PrivateKey, stamp int64, payload []byte) {
	t.Helper()
	sum := sha256.Sum256(payload)
	man := Manifest{
		Schema: 1, Platform: "desktop", Repository: Repository, Version: "1.0.1-dev.x",
		Stamp: stamp, Channel: "nightly", Commit: nightSHA,
		Files: []File{{Name: testAsset, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(payload))}},
	}
	manJSON, err := json.Marshal(man)
	if err != nil {
		t.Fatal(err)
	}
	manFiles := map[string][]byte{"manifest-desktop.json": manJSON}
	if key != nil {
		manFiles["manifest-desktop.json.sig"] = ed25519.Sign(key, manJSON)
	}
	payloadZip := zipOf(t, map[string][]byte{testAsset: payload, "OpenAppLocalizer-Setup.exe": []byte("installer")})
	manifestZip := zipOf(t, manFiles)

	f.mu.Lock()
	defer f.mu.Unlock()
	f.runs = append(f.runs, run)
	payloadID, manifestID := run.ID*10+1, run.ID*10+2
	f.blobs[payloadID], f.blobs[manifestID] = payloadZip, manifestZip
	digest := sha256.Sum256(payloadZip)
	f.artifacts[run.ID] = []ghArtifact{
		{ID: payloadID, Name: "oal-Windows-x64-1.0.1-dev.x", Digest: "sha256:" + hex.EncodeToString(digest[:]),
			ArchiveDownloadURL: fmt.Sprintf("%s/repos/%s/actions/artifacts/%d/zip", f.api.URL, Repository, payloadID)},
		{ID: manifestID, Name: "oal-manifest-1.0.1-dev.x",
			ArchiveDownloadURL: fmt.Sprintf("%s/repos/%s/actions/artifacts/%d/zip", f.api.URL, Repository, manifestID)},
	}
}

func zipOf(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, b := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(b); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func pushRun(id int64) ghRun {
	r := ghRun{ID: id, Status: "completed", Conclusion: "success", Event: "push", HeadBranch: "feature",
		HTMLURL: fmt.Sprintf("https://github.com/%s/actions/runs/%d", Repository, id), CreatedAt: "2026-10-09T10:00:00Z"}
	r.HeadRepository.FullName = Repository
	return r
}

type nightlyHarness struct {
	*harness
	actions    *fakeActions
	tokenCalls int
	mu         sync.Mutex
}

func newNightlyHarness(t *testing.T) *nightlyHarness {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	n := &nightlyHarness{actions: newFakeActions(t)}
	h := &harness{key: priv, applier: &fakeApplier{}, quit: make(chan struct{}, 1)}
	h.m, err = New(Options{
		CacheDir: t.TempDir(),
		Applier:  h.applier,
		Quit:     func() { h.quit <- struct{}{} },
		Current:  stableBuild(100),
		Asset:    testAsset,
		APIBase:  n.actions.api.URL,
		Key:      pub,
		Client:   &http.Client{Timeout: 10 * time.Second},
		Token: func(context.Context) (string, error) {
			n.mu.Lock()
			defer n.mu.Unlock()
			n.tokenCalls++
			return testToken, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	n.harness = h
	n.m.SetPreferences(Preferences{Channel: "nightly", NightlyCommit: nightSHA})
	return n
}

func TestNightlySignedBuildInstalls(t *testing.T) {
	t.Parallel()
	n := newNightlyHarness(t)
	payload := []byte("nightly build")
	n.actions.addRun(t, pushRun(7), n.key, 500, payload)

	v, err := n.m.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if v.Available == nil || !v.Available.Signed || v.Available.NeedsConfirmation || v.Available.Origin == nil ||
		v.Available.Origin.CommitMessage != "Make the thing" {
		t.Fatalf("candidate = %+v", v.Available)
	}
	if _, err := n.m.Install(context.Background(), InstallRequest{}); err != nil {
		t.Fatal(err)
	}
	<-n.quit
	if string(n.applier.installed[0]) != string(payload) {
		t.Errorf("installed %q", n.applier.installed[0])
	}
	if len(n.actions.tokenLeaks) != 0 {
		t.Errorf("the storage host saw the token: %v", n.actions.tokenLeaks)
	}
	// The token is asked of gh for every use, never kept (SPEC §3.3).
	if n.tokenCalls < 2 {
		t.Errorf("gh was asked for the token %d times, want one per use", n.tokenCalls)
	}
}

func TestNightlyUnsignedBuildNeedsConfirmation(t *testing.T) {
	t.Parallel()
	n := newNightlyHarness(t)
	n.actions.addRun(t, pushRun(8), nil, 500, []byte("unsigned build"))
	v, err := n.m.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if v.Available == nil || v.Available.Signed || !v.Available.NeedsConfirmation {
		t.Fatalf("candidate = %+v", v.Available)
	}
	if _, err := n.m.Install(context.Background(), InstallRequest{}); err == nil {
		t.Fatal("an unsigned build installed without confirmation")
	}
	if _, err := n.m.Install(context.Background(), InstallRequest{Confirm: true}); err != nil {
		t.Fatal(err)
	}
	<-n.quit
}

func TestNightlyWithoutABuild(t *testing.T) {
	t.Parallel()
	n := newNightlyHarness(t)
	_, err := n.m.Check(context.Background())
	if err == nil || !strings.Contains(err.Error(), "no desktop build exists") {
		t.Errorf("err = %v, want 'no desktop build exists'", err)
	}
}

func TestNightlyWithoutGh(t *testing.T) {
	t.Parallel()
	n := newNightlyHarness(t)
	n.m.opts.Token = func(context.Context) (string, error) { return "", errors.New("gh is not logged in") }
	if _, err := n.m.Check(context.Background()); err == nil || !strings.Contains(err.Error(), "gh is not logged in") {
		t.Errorf("err = %v, want gh's reason", err)
	}
}

func TestResolveCommit(t *testing.T) {
	t.Parallel()
	n := newNightlyHarness(t)
	got, err := n.m.ResolveCommit(context.Background(), " 0123456 ")
	if err != nil || got != nightSHA {
		t.Errorf("ResolveCommit = %q, %v; want %s", got, err, nightSHA)
	}
	for _, bad := range []string{"abc", "not-a-hash", "fffffff"} {
		if _, err := n.m.ResolveCommit(context.Background(), bad); err == nil {
			t.Errorf("ResolveCommit(%q) succeeded", bad)
		}
	}
}
