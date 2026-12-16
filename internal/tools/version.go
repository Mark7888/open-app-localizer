package tools

import (
	"fmt"
	"regexp"
	"strconv"
)

// Version is a program's major.minor.patch version.
type Version struct {
	Major, Minor, Patch int
}

func (v Version) String() string { return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch) }

// AtLeast reports whether v is min or newer.
func (v Version) AtLeast(minimum Version) bool {
	if v.Major != minimum.Major {
		return v.Major > minimum.Major
	}
	if v.Minor != minimum.Minor {
		return v.Minor > minimum.Minor
	}
	return v.Patch >= minimum.Patch
}

// The minimum versions (SPEC §3.1).
var (
	// MinGit: status --porcelain=v2, commit --only and -c credential.helper=
	// are all older than this.
	MinGit = Version{2, 20, 0}
	// MinGh: gh api --paginate --slurp arrived in 2.48.0.
	MinGh = Version{2, 48, 0}
)

var (
	// "git version 2.43.0", "git version 2.39.3 (Apple Git-146)",
	// "git version 2.45.1.windows.1".
	gitVersionRE = regexp.MustCompile(`git version (\d+)\.(\d+)(?:\.(\d+))?`)
	// "gh version 2.89.0 (2026-03-26)".
	ghVersionRE = regexp.MustCompile(`gh version (\d+)\.(\d+)(?:\.(\d+))?`)
)

// ParseGitVersion reads the output of `git --version`.
func ParseGitVersion(out string) (Version, error) { return parseVersion(gitVersionRE, "git", out) }

// ParseGhVersion reads the output of `gh --version`.
func ParseGhVersion(out string) (Version, error) { return parseVersion(ghVersionRE, "gh", out) }

func parseVersion(re *regexp.Regexp, name, out string) (Version, error) {
	m := re.FindStringSubmatch(out)
	if m == nil {
		return Version{}, fmt.Errorf("read the %s version from %q", name, firstLine(out))
	}
	var v Version
	v.Major, _ = strconv.Atoi(m[1])
	v.Minor, _ = strconv.Atoi(m[2])
	if m[3] != "" {
		v.Patch, _ = strconv.Atoi(m[3])
	}
	return v, nil
}
