package update

import "time"

// The states the Updates section shows.
const (
	StateIdle        = "idle"
	StateChecking    = "checking"
	StateUpToDate    = "up_to_date"
	StateAvailable   = "available"
	StateBuilding    = "building"
	StateDownloading = "downloading"
	StateInstalling  = "installing"
	StateRestarting  = "restarting"
	StateError       = "error"
)

// BuildView names one build.
type BuildView struct {
	Version string `json:"version"`
	Channel string `json:"channel"`
	Commit  string `json:"commit"`
	Stamp   int64  `json:"stamp"`
}

// BuildOrigin is where a Nightly build's commit came from, shown before it
// is installed (SPEC §20.3).
type BuildOrigin struct {
	Repository       string `json:"repository"`
	Branch           string `json:"branch"`
	Fork             bool   `json:"fork"`
	PullRequest      int    `json:"pullRequest,omitempty"`
	PullRequestTitle string `json:"pullRequestTitle,omitempty"`
	ChangesWorkflows bool   `json:"changesWorkflows"`
	CommitMessage    string `json:"commitMessage"`
	Author           string `json:"author"`
	URL              string `json:"url"`
	RunURL           string `json:"runUrl"`
}

// Candidate is a build on offer.
type Candidate struct {
	BuildView
	// Older is a build behind the running one (switching to a channel
	// whose newest is older); installing it needs AllowOlder.
	Older bool `json:"older"`
	// Signed is a build whose manifest verified against the compiled-in key.
	Signed bool `json:"signed"`
	// NeedsConfirmation is an unsigned Nightly build; installing it needs
	// Confirm after the user has seen its origin.
	NeedsConfirmation bool `json:"needsConfirmation"`
	// Building is a Nightly commit whose build has not finished.
	Building bool         `json:"building"`
	Origin   *BuildOrigin `json:"origin,omitempty"`
}

// DownloadProgress is a download's progress; Total is 0 when not known.
type DownloadProgress struct {
	Done  int64 `json:"done"`
	Total int64 `json:"total"`
}

// View is everything the Updates section shows.
type View struct {
	Current       BuildView         `json:"current"`
	Channel       string            `json:"channel"`
	NightlyCommit string            `json:"nightlyCommit"`
	State         string            `json:"state"`
	Message       string            `json:"message"`
	FailedRun     string            `json:"failedRun,omitempty"`
	Available     *Candidate        `json:"available,omitempty"`
	Progress      *DownloadProgress `json:"progress,omitempty"`
	LastChecked   *time.Time        `json:"lastChecked,omitempty"`
	// CanInstall is false when this installation cannot replace itself;
	// CannotInstall says why. The user can still download the build by hand
	// from DownloadPage (SPEC §20.4, Linux).
	CanInstall    bool   `json:"canInstall"`
	CannotInstall string `json:"cannotInstall,omitempty"`
	DownloadPage  string `json:"downloadPage"`
}

// InstallRequest is what the user confirmed when asking for an install.
type InstallRequest struct {
	// Confirm accepts an unsigned Nightly build after seeing its origin.
	Confirm bool `json:"confirm"`
	// AllowOlder accepts a build older than the running one.
	AllowOlder bool `json:"allowOlder"`
}

// Preferences are the user's update settings.
type Preferences struct {
	Channel       string
	NightlyCommit string
}
