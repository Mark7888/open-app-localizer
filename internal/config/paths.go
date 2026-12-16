package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Paths is the layout of the app folder (SPEC §4.2).
type Paths struct {
	// Root is the app folder.
	Root string
}

// DirName is the app folder's name inside the OS config directory: a
// readable name on macOS and Windows, the XDG convention on Linux (SPEC §4.1).
func DirName(goos string) string {
	if goos == "darwin" || goos == "windows" {
		return "Open App Localizer"
	}
	return "open-app-localizer"
}

// DefaultPaths returns the layout under the OS-standard config directory
// (os.UserConfigDir).
func DefaultPaths(goos string) (Paths, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return Paths{}, fmt.Errorf("locate the user config directory: %w", err)
	}
	return Paths{Root: filepath.Join(base, DirName(goos))}, nil
}

// Settings is settings.json.
func (p Paths) Settings() string { return filepath.Join(p.Root, "settings.json") }

// Repos is repos.json.
func (p Paths) Repos() string { return filepath.Join(p.Root, "repos.json") }

// Logs is the log folder (SPEC §21).
func (p Paths) Logs() string { return filepath.Join(p.Root, "logs") }

// Clone is the folder a repository is cloned into (SPEC §6.4).
func (p Paths) Clone(owner, name string) (string, error) {
	if err := ValidateRepoName(owner, name); err != nil {
		return "", err
	}
	return filepath.Join(p.Root, "repos", owner, name), nil
}

// State is a repository's local state folder (local.json, sessions).
func (p Paths) State(owner, name string) (string, error) {
	if err := ValidateRepoName(owner, name); err != nil {
		return "", err
	}
	return filepath.Join(p.Root, "state", owner, name), nil
}

// Session is the file holding one project's session state on one branch
// (SPEC §10.9).
func (p Paths) Session(owner, name, branch, projectID string) (string, error) {
	state, err := p.State(owner, name)
	if err != nil {
		return "", err
	}
	if !projectIDRE.MatchString(projectID) {
		return "", fmt.Errorf("%q is not a project ID", projectID)
	}
	return filepath.Join(state, "session", EscapeBranch(branch), projectID+".json"), nil
}

// ErrInvalidRepoName reports an owner or repository name GitHub would not
// accept, which must never be used as a path.
var ErrInvalidRepoName = errors.New("invalid repository name")

var (
	// GitHub user and organisation names: letters, digits and single
	// hyphens, at most 39 characters.
	ownerRE = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})$`)
	// GitHub repository names: letters, digits, '.', '-' and '_'.
	repoRE      = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)
	projectIDRE = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
)

// ValidateRepoName checks owner and name are a GitHub owner and repository
// name, so they are safe as path segments.
func ValidateRepoName(owner, name string) error {
	if !ownerRE.MatchString(owner) || !repoRE.MatchString(name) || name == "." || name == ".." {
		return fmt.Errorf("%w: %q/%q", ErrInvalidRepoName, owner, name)
	}
	return nil
}

// EscapeBranch turns a branch name into a single safe path segment: every
// byte that is not a letter, digit, '-' or '_' becomes %XX, so "feature/x"
// is "feature%2Fx" and no branch can name "." or "..". Different branches
// always get different segments. (On a case-insensitive file system two
// branches differing only in case share one; git itself has the same
// problem with such branches there.)
func EscapeBranch(branch string) string {
	var b strings.Builder
	for i := 0; i < len(branch); i++ {
		c := branch[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' {
			b.WriteByte(c)
			continue
		}
		fmt.Fprintf(&b, "%%%02X", c)
	}
	return b.String()
}
