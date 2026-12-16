package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/Mark7888/open-app-localizer/internal/buildinfo"
	"github.com/Mark7888/open-app-localizer/internal/tools"
)

// Links shown in the app.
const (
	DocsURL = "https://mark7888.github.io/open-app-localizer/"
	RepoURL = "https://github.com/Mark7888/open-app-localizer"
)

// System is about the app and its environment: the dependency checks, build
// information, and opening things outside the app.
type System struct {
	app *App
	d   Deps
}

// BuildInfo is what Settings → About shows.
type BuildInfo struct {
	Version string `json:"version"`
	Channel string `json:"channel"`
	Commit  string `json:"commit"`
	OS      string `json:"os"`
	Arch    string `json:"arch"`
	AppDir  string `json:"appDir"`
	LogsDir string `json:"logsDir"`
	License string `json:"license"`
	DocsURL string `json:"docsUrl"`
	RepoURL string `json:"repoUrl"`
}

// Info returns the build and environment.
func (s *System) Info() BuildInfo {
	return BuildInfo{
		Version: buildinfo.Version, Channel: buildinfo.Channel, Commit: buildinfo.Commit,
		OS: goos, Arch: runtime.GOARCH,
		AppDir: s.d.Paths.Root, LogsDir: s.d.Paths.Logs(),
		License: "MPL-2.0", DocsURL: DocsURL, RepoURL: RepoURL,
	}
}

// depsTimeout bounds the whole dependency check.
const depsTimeout = 45 * time.Second

// CheckDependencies runs the start-up checks for git and gh (SPEC §3.2).
func (s *System) CheckDependencies() tools.DepReport {
	ctx, cancel := s.app.call(depsTimeout)
	defer cancel()
	rep := tools.CheckDependencies(ctx, s.d.Runner)
	s.d.Logger.Info("dependency check", "ok", rep.OK, "items", rep.Items)
	return rep
}

// OpenURL opens an https link in the user's browser. Only https is allowed:
// the frontend never needs anything else, and nothing it shows can make the
// app open a local file or another scheme.
func (s *System) OpenURL(url string) error {
	if !strings.HasPrefix(url, "https://") {
		return fmt.Errorf("refusing to open %q: only https links are opened", url)
	}
	s.d.Runtime.OpenURL(url)
	return nil
}

// OpenLogsFolder shows the log folder in the file manager (SPEC §21).
func (s *System) OpenLogsFolder() error {
	dir := s.d.Paths.Logs()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create the log folder: %w", err)
	}
	ctx, cancel := s.app.call(10 * time.Second)
	defer cancel()
	return openFolder(ctx, dir)
}

// openFolder shows dir in the OS file manager.
func openFolder(ctx context.Context, dir string) error {
	var cmd *exec.Cmd
	switch goos {
	case "darwin":
		cmd = exec.CommandContext(ctx, "open", dir)
	case "windows":
		cmd = exec.CommandContext(ctx, "explorer", dir)
	default:
		cmd = exec.CommandContext(ctx, "xdg-open", dir)
	}
	err := cmd.Run()
	var exit *exec.ExitError
	// explorer.exe exits with 1 even when it opened the folder.
	if goos == "windows" && errors.As(err, &exit) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("open %s: %w", dir, err)
	}
	return nil
}
