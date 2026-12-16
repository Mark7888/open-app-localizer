package tools

import (
	"path/filepath"
	"slices"
	"strings"
)

// ExtendedPath returns the PATH a GUI process should run its commands with.
//
// An app started from the macOS Finder or Dock gets launchd's minimal PATH
// (/usr/bin:/bin:/usr/sbin:/sbin), which does not hold Homebrew's gh, and
// desktop launchers on Linux often leave out ~/.local/bin. So the places the
// usual installers put git and gh are appended (never prepended: the user's own
// order wins). main sets the result as the process's PATH once at start, so
// git also finds gh when it runs gh as its credential helper.
//
// goos is runtime.GOOS; getenv reads the environment.
func ExtendedPath(goos string, getenv func(string) string) string {
	sep := ":"
	if goos == "windows" {
		sep = ";"
	}
	current := getenv("PATH")
	var dirs []string
	if current != "" {
		dirs = strings.Split(current, sep)
	}
	home := getenv("HOME")
	var extra []string
	switch goos {
	case "darwin":
		extra = []string{"/opt/homebrew/bin", "/usr/local/bin", "/opt/local/bin"}
		if home != "" {
			extra = append(extra, filepath.Join(home, ".local", "bin"))
		}
	case "windows":
		for _, v := range []string{"ProgramFiles", "ProgramFiles(x86)"} {
			if pf := getenv(v); pf != "" {
				extra = append(extra, pf+`\Git\cmd`, pf+`\GitHub CLI`)
			}
		}
		if local := getenv("LOCALAPPDATA"); local != "" {
			extra = append(extra, local+`\Programs\Git\cmd`)
		}
	default:
		extra = []string{"/usr/local/bin", "/usr/bin", "/snap/bin", "/home/linuxbrew/.linuxbrew/bin"}
		if home != "" {
			extra = append(extra, home+"/.local/bin", home+"/bin")
		}
	}
	for _, d := range extra {
		if !slices.Contains(dirs, d) {
			dirs = append(dirs, d)
		}
	}
	return strings.Join(dirs, sep)
}
