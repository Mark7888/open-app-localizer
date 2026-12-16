package tools

import (
	"context"
	"errors"
	"strings"
	"time"
)

// DepStatus is the outcome of one dependency check.
type DepStatus string

// The outcomes the checklist screen shows (SPEC §3.2).
const (
	DepOK          DepStatus = "ok"
	DepMissing     DepStatus = "missing"
	DepTooOld      DepStatus = "too_old"
	DepNotLoggedIn DepStatus = "not_logged_in"
	// DepBlocked is a check that could not run because an earlier one failed
	// (gh's login cannot be checked without gh).
	DepBlocked DepStatus = "blocked"
	DepError   DepStatus = "error"
)

// The dependency checks, in the order they are shown.
const (
	DepGit    = "git"
	DepGh     = "gh"
	DepGhAuth = "gh_auth"
)

// Dep is one line of the dependency checklist.
type Dep struct {
	ID      string    `json:"id"`
	Status  DepStatus `json:"status"`
	Version string    `json:"version,omitempty"`
	Minimum string    `json:"minimum,omitempty"`
	// Detail is what went wrong, in the tool's own words, when that adds
	// something to the status (scrubbed of credentials).
	Detail string `json:"detail,omitempty"`
}

// DepReport is the whole checklist.
type DepReport struct {
	Items []Dep `json:"items"`
	// OK is true when every check passed and the app may be used.
	OK bool `json:"ok"`
}

// versionTimeout bounds `--version` and `gh auth status`, which answer at once
// (auth status may touch the network to validate the token).
const versionTimeout = 15 * time.Second

// CheckDependencies runs the start-up checks (SPEC §3.2): git and gh present
// and new enough, and gh logged in to github.com.
func CheckDependencies(ctx context.Context, r Runner) DepReport {
	git := checkVersion(ctx, r, DepGit, "git", MinGit, ParseGitVersion)
	gh := checkVersion(ctx, r, DepGh, "gh", MinGh, ParseGhVersion)
	auth := Dep{ID: DepGhAuth, Status: DepBlocked}
	if gh.Status == DepOK {
		auth = checkGhAuth(ctx, r)
	}
	items := []Dep{git, gh, auth}
	ok := true
	for _, d := range items {
		ok = ok && d.Status == DepOK
	}
	return DepReport{Items: items, OK: ok}
}

func checkVersion(ctx context.Context, r Runner, id, name string, minimum Version, parse func(string) (Version, error)) Dep {
	d := Dep{ID: id, Minimum: minimum.String()}
	res, err := r.Run(ctx, Cmd{Name: name, Args: []string{"--version"}, Timeout: versionTimeout})
	switch {
	case errors.Is(err, ErrNotFound):
		d.Status = DepMissing
		return d
	case err != nil:
		d.Status, d.Detail = DepError, err.Error()
		return d
	}
	v, err := parse(string(res.Stdout))
	if err != nil {
		d.Status, d.Detail = DepError, err.Error()
		return d
	}
	d.Version = v.String()
	if v.AtLeast(minimum) {
		d.Status = DepOK
	} else {
		d.Status = DepTooOld
	}
	return d
}

func checkGhAuth(ctx context.Context, r Runner) Dep {
	d := Dep{ID: DepGhAuth}
	_, err := r.Run(ctx, Cmd{Name: "gh", Args: []string{"auth", "status", "--hostname", "github.com"}, Timeout: versionTimeout})
	var exit *ExitError
	switch {
	case err == nil:
		d.Status = DepOK
	case errors.As(err, &exit):
		// gh exits 1 when no account is logged in, or the stored token no
		// longer works; its stderr says which.
		d.Status, d.Detail = DepNotLoggedIn, exit.Stderr
	default:
		d.Status, d.Detail = DepError, err.Error()
	}
	return d
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return line
}
