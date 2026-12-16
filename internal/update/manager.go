package update

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/Mark7888/open-app-localizer/internal/buildinfo"
)

// httpTimeout bounds one API request or manifest read. A download has no
// overall deadline, only a stall guard (stallTimeout); installTimeout bounds
// putting a downloaded build in place.
const (
	httpTimeout    = 30 * time.Second
	installTimeout = 15 * time.Minute
)

// progressInterval is the least time between two progress reports to the UI.
var progressInterval = 250 * time.Millisecond

// quitDelay is how long the old process keeps running after starting the new
// one, so the UI can show "restarting" first. A variable so tests need not
// wait for it.
var quitDelay = time.Second

// Errors a request to the manager can end in.
var (
	ErrBusy        = errors.New("an update is already in progress")
	ErrNothingToDo = errors.New("there is no update to install; check for one first")
)

// Applier replaces the running build. Each platform has its own
// (applier_*.go); everywhere else nothing can be applied.
type Applier interface {
	// Ready returns nil if this installation can replace itself, or an error
	// saying why not, in words for a person.
	Ready() error
	// Install swaps the verified download at path in for the running build.
	Install(ctx context.Context, path string) error
	// Relaunch starts the installed build as a new process.
	Relaunch() error
}

// TokenFunc returns a GitHub token for the Nightly channel. It is called for
// every check and download and its result is never kept (SPEC §3.3); in the
// app it runs `gh auth token`.
type TokenFunc func(ctx context.Context) (string, error)

// Options configures a Manager.
type Options struct {
	// CacheDir holds downloads. Empty means <user cache>/<app>/update.
	CacheDir string
	// Applier swaps a download in. Nil means this platform's own.
	Applier Applier
	// Quit stops this process after the new build has started. Required to
	// install.
	Quit func()
	// OnChange is called whenever the state the UI shows changes.
	OnChange func()
	// Current is the running build. Zero means buildinfo's.
	Current BuildView
	// AllowLocal lets a build from a checkout install updates, which it
	// otherwise refuses: a developer's binary is not swapped out from under
	// them (OAL_UPDATE_ALLOW_LOCAL=1).
	AllowLocal bool
	// Token supplies the Nightly channel's GitHub token.
	Token TokenFunc

	// Tests replace the endpoints, the key, the HTTP client, the clock and
	// the file this platform installs.
	Asset       string
	ReleaseBase string
	APIBase     string
	Key         ed25519.PublicKey
	Client      *http.Client
	Now         func() time.Time
	Logger      *slog.Logger
}

// Manager checks for and installs updates when the user asks (SPEC §20.4).
type Manager struct {
	opts    Options
	release releaseSource
	asset   string

	mu          sync.Mutex
	prefs       Preferences
	state       string
	message     string
	avail       *candidate
	lastChecked time.Time
	busy        bool
	failedRun   string

	// The download in progress: bytes so far, bytes in all (0 when not
	// known), and when the UI was last told.
	progressDone  int64
	progressTotal int64
	progressAt    time.Time

	// notReady is the applier's last answer to Ready. Asking means creating
	// a file in the install folder, so the status reads this and only a
	// check or an install asks again.
	notReady error
}

// candidate is an offered build and how to fetch it.
type candidate struct {
	view Candidate
	// fetch downloads the build into dir and verifies it, returning the path
	// of the file to install. It reports progress as bytes arrive.
	fetch func(ctx context.Context, dir string, progress progressFunc) (string, error)
}

// New builds a Manager. It does no I/O beyond asking the applier whether it
// can install.
func New(opts Options) (*Manager, error) {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.Now == nil {
		opts.Now = func() time.Time { return time.Now().UTC() }
	}
	if opts.Client == nil {
		opts.Client = &http.Client{Timeout: httpTimeout}
	}
	if opts.ReleaseBase == "" {
		opts.ReleaseBase = DefaultReleaseBase
	}
	if opts.APIBase == "" {
		opts.APIBase = DefaultAPIBase
	}
	if opts.Key == nil {
		key, err := SigningKey()
		if err != nil {
			return nil, err
		}
		opts.Key = key
	}
	if opts.Current == (BuildView{}) {
		opts.Current = BuildView{
			Version: buildinfo.Version,
			Channel: buildinfo.Channel,
			Commit:  buildinfo.Commit,
			Stamp:   buildinfo.StampValue(),
		}
	}
	if opts.CacheDir == "" {
		base, err := os.UserCacheDir()
		if err != nil {
			return nil, fmt.Errorf("update: locate the user cache directory: %w", err)
		}
		opts.CacheDir = filepath.Join(base, "open-app-localizer", "update")
	}
	if opts.Applier == nil {
		opts.Applier = platformApplier()
	}
	m := &Manager{
		opts:    opts,
		release: releaseSource{client: opts.Client, base: opts.ReleaseBase, key: opts.Key},
		state:   StateIdle,
		prefs:   Preferences{Channel: "stable"},
	}
	m.asset = opts.Asset
	if m.asset == "" {
		m.asset, _ = AssetName()
	}
	m.notReady = opts.Applier.Ready()
	return m, nil
}

// SetPreferences gives the manager the user's update settings. The settings
// service calls it after loading settings.json and after every save.
func (m *Manager) SetPreferences(p Preferences) {
	m.mu.Lock()
	changed := p != m.prefs
	m.prefs = p
	if changed && !m.busy {
		// What was on offer belonged to the old channel or commit.
		m.avail = nil
		m.state = StateIdle
		m.message = ""
		m.failedRun = ""
	}
	m.mu.Unlock()
	if changed {
		m.changed()
	}
}

// Status is what the Updates section shows.
func (m *Manager) Status() View {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.viewLocked()
}

func (m *Manager) viewLocked() View {
	v := View{
		Current:       m.opts.Current,
		Channel:       m.prefs.Channel,
		NightlyCommit: m.prefs.NightlyCommit,
		State:         m.state,
		Message:       m.message,
		FailedRun:     m.failedRun,
		Progress:      m.progressLocked(),
		DownloadPage:  m.downloadPageLocked(),
	}
	if m.avail != nil {
		c := m.avail.view
		v.Available = &c
	}
	if !m.lastChecked.IsZero() {
		t := m.lastChecked
		v.LastChecked = &t
	}
	if err := m.readyLocked(); err != nil {
		v.CannotInstall = err.Error()
	} else {
		v.CanInstall = true
	}
	return v
}

// downloadPageLocked is where the user can download the offered build by
// hand when this installation cannot replace itself.
func (m *Manager) downloadPageLocked() string {
	switch {
	case m.prefs.Channel == "beta":
		return m.opts.ReleaseBase + "/tag/channel-beta"
	case m.prefs.Channel == channelNightly && m.avail != nil && m.avail.view.Origin != nil:
		return m.avail.view.Origin.RunURL
	}
	return m.opts.ReleaseBase + "/latest"
}

// readyLocked says why this installation cannot replace itself, if it cannot.
func (m *Manager) readyLocked() error {
	if m.opts.Current.Channel == buildinfo.LocalChannel && !m.opts.AllowLocal {
		return errors.New("this is a development build, which never replaces itself")
	}
	if m.asset == "" {
		return errors.New("no builds are published for this platform")
	}
	return m.notReady
}

// Check asks the channel for its newest build.
func (m *Manager) Check(ctx context.Context) (View, error) {
	m.mu.Lock()
	if m.busy {
		m.mu.Unlock()
		return View{}, ErrBusy
	}
	m.busy = true
	m.state, m.message, m.failedRun = StateChecking, "", ""
	prefs := m.prefs
	m.mu.Unlock()
	m.changed()

	// A check is rare enough to re-ask the applier too, so a folder that was
	// made writable shows up without a restart.
	notReady := m.opts.Applier.Ready()
	cand, err := m.find(ctx, prefs)

	m.mu.Lock()
	m.busy = false
	m.notReady = notReady
	m.lastChecked = m.opts.Now()
	var failed *buildFailedError
	switch {
	case errors.Is(err, ErrNoRelease):
		m.avail = nil
		m.state = StateUpToDate
		m.message = fmt.Sprintf("nothing has been published on the %s channel yet", prefs.Channel)
		err = nil
	case err != nil:
		m.avail = nil
		m.state = StateError
		m.message = err.Error()
		if errors.As(err, &failed) {
			m.failedRun = failed.run
		}
	case cand == nil:
		m.avail = nil
		m.state = StateUpToDate
	default:
		m.avail = cand
		m.state = StateAvailable
		if cand.view.Building {
			m.state = StateBuilding
		}
	}
	v := m.viewLocked()
	m.mu.Unlock()
	m.changed()

	if err != nil {
		m.opts.Logger.Warn("update check failed", "channel", prefs.Channel, "error", err)
		return v, fmt.Errorf("check for updates: %w", err)
	}
	if cand != nil && !cand.view.Building {
		m.opts.Logger.Info("update available", "channel", prefs.Channel, "version", cand.view.Version, "older", cand.view.Older)
	}
	return v, nil
}

// find returns the build the channel offers, or nil when that is the running
// one.
func (m *Manager) find(ctx context.Context, prefs Preferences) (*candidate, error) {
	if m.asset == "" {
		return nil, errors.New("no builds are published for this platform")
	}
	switch prefs.Channel {
	case "stable", "beta":
		return m.findRelease(ctx, prefs.Channel)
	case channelNightly:
		return m.findNightly(ctx, prefs.NightlyCommit)
	default:
		return nil, fmt.Errorf("unknown update channel %q", prefs.Channel)
	}
}

func (m *Manager) findRelease(ctx context.Context, channel string) (*candidate, error) {
	man, dir, err := m.release.latest(ctx, channel)
	if err != nil {
		return nil, err
	}
	file, ok := man.File(m.asset)
	if !ok {
		return nil, fmt.Errorf("the %s build %s has no %s", channel, man.Version, m.asset)
	}
	cur := m.opts.Current
	older := man.Stamp < cur.Stamp
	switch {
	case man.Stamp == cur.Stamp:
		return nil, nil
	case older && channel == cur.Channel:
		// The channel's newest is behind this build: a re-run of an older
		// commit. Nothing to do.
		return nil, nil
	}
	url := dir + "/" + file.Name
	return &candidate{
		view: Candidate{
			BuildView: BuildView{Version: man.Version, Channel: man.Channel, Commit: man.Commit, Stamp: man.Stamp},
			Older:     older,
			Signed:    true,
		},
		fetch: func(ctx context.Context, dir string, progress progressFunc) (string, error) {
			return download(ctx, m.downloadClient(), url, dir, file, progress)
		},
	}, nil
}

// api is an authenticated GitHub client with a token fresh from gh.
func (m *Manager) api(ctx context.Context) (githubAPI, error) {
	if m.opts.Token == nil {
		return githubAPI{}, errors.New("the Nightly channel needs gh to be logged in")
	}
	token, err := m.opts.Token(ctx)
	if err != nil {
		return githubAPI{}, fmt.Errorf("the Nightly channel needs a GitHub token from gh: %w", err)
	}
	return githubAPI{client: m.opts.Client, base: m.opts.APIBase, token: token}, nil
}

// downloadClient is the HTTP client without the per-request timeout, which
// would bound the whole body: a download is bounded by its stall guard
// instead (stallTimeout).
func (m *Manager) downloadClient() *http.Client {
	c := *m.opts.Client
	c.Timeout = 0
	return &c
}

// progressLocked is the download's progress for the UI, or nil when nothing
// is downloading or nothing has arrived yet.
func (m *Manager) progressLocked() *DownloadProgress {
	if m.state != StateDownloading || m.progressDone == 0 {
		return nil
	}
	return &DownloadProgress{Done: m.progressDone, Total: m.progressTotal}
}

// reportProgress records a download's progress for the UI, telling it at
// most every progressInterval, and always at the end.
func (m *Manager) reportProgress(done, total int64) {
	now := time.Now()
	m.mu.Lock()
	m.progressDone, m.progressTotal = done, total
	due := now.Sub(m.progressAt) >= progressInterval || (total > 0 && done >= total)
	if due {
		m.progressAt = now
	}
	m.mu.Unlock()
	if due {
		m.changed()
	}
}

// Install downloads, verifies and installs the offered build, then starts it
// and quits this one.
func (m *Manager) Install(ctx context.Context, req InstallRequest) (View, error) {
	m.mu.Lock()
	cand, err := m.beginInstallLocked(req)
	if err != nil {
		m.mu.Unlock()
		return View{}, err
	}
	m.state, m.message = StateDownloading, ""
	m.progressDone, m.progressTotal, m.progressAt = 0, 0, time.Time{}
	m.mu.Unlock()
	m.changed()

	if err := m.install(ctx, cand); err != nil {
		m.mu.Lock()
		m.busy = false
		m.state = StateError
		m.message = err.Error()
		v := m.viewLocked()
		m.mu.Unlock()
		m.changed()
		m.opts.Logger.Error("update failed", "version", cand.view.Version, "error", err)
		return v, fmt.Errorf("install the update: %w", err)
	}
	return m.Status(), nil
}

func (m *Manager) beginInstallLocked(req InstallRequest) (*candidate, error) {
	switch {
	case m.busy:
		return nil, ErrBusy
	case m.avail == nil:
		return nil, ErrNothingToDo
	case m.avail.view.Building:
		return nil, errors.New("that commit's build has not finished yet")
	case m.avail.view.Older && !req.AllowOlder:
		return nil, fmt.Errorf("%s is older than the running build; confirm to install it anyway", m.avail.view.Version)
	case m.avail.view.NeedsConfirmation && !req.Confirm:
		return nil, errors.New("this build is unsigned; review where it came from and confirm to install it")
	case m.opts.Quit == nil:
		return nil, errors.New("this process cannot restart itself")
	}
	// Asked afresh: the folder may have changed since the last answer.
	m.notReady = m.opts.Applier.Ready()
	if err := m.readyLocked(); err != nil {
		return nil, err
	}
	m.busy = true
	return m.avail, nil
}

func (m *Manager) install(ctx context.Context, cand *candidate) error {
	path, err := cand.fetch(ctx, m.opts.CacheDir, m.reportProgress)
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(path) }()

	ctx, cancel := context.WithTimeout(ctx, installTimeout)
	defer cancel()
	m.setState(StateInstalling)
	if err := m.opts.Applier.Install(ctx, path); err != nil {
		return fmt.Errorf("install %s: %w", cand.view.Version, err)
	}
	m.opts.Logger.Info("update installed", "from", m.opts.Current.Version, "to", cand.view.Version)

	if err := m.opts.Applier.Relaunch(); err != nil {
		return fmt.Errorf("the new build is installed but could not be started; quit and reopen the app to finish: %w", err)
	}
	m.setState(StateRestarting)
	time.AfterFunc(quitDelay, m.opts.Quit)
	return nil
}

func (m *Manager) setState(state string) {
	m.mu.Lock()
	m.state = state
	m.mu.Unlock()
	m.changed()
}

func (m *Manager) changed() {
	if m.opts.OnChange != nil {
		m.opts.OnChange()
	}
}
