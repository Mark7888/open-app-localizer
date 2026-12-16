// Command OpenAppLocalizer is the Open App Localizer desktop app: a Wails v2
// window around the services in internal/app (SPEC §2).
//
// main is the only place that configures logging (CLAUDE.md) and the
// process's PATH (internal/tools.ExtendedPath).
package main

import (
	"context"
	"embed"
	"fmt"
	"io"
	"log/slog"
	"os"
	"runtime"
	"sync"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/Mark7888/open-app-localizer/internal/app"
	"github.com/Mark7888/open-app-localizer/internal/buildinfo"
	"github.com/Mark7888/open-app-localizer/internal/config"
	"github.com/Mark7888/open-app-localizer/internal/logfile"
	"github.com/Mark7888/open-app-localizer/internal/tools"
)

// assets is the built frontend (frontend/dist). Build it before the binary:
// `cd frontend && npm ci && npm run build`.
//
//go:embed all:frontend/dist
var assets embed.FS

// Log files: oal.log plus up to five older ones of 5 MB each (SPEC §21).
const (
	logMaxBytes = 5 << 20
	logKeep     = 5
)

func main() {
	if err := run(); err != nil {
		slog.Error("Open App Localizer stopped", "error", err)
		fmt.Fprintln(os.Stderr, "Open App Localizer:", err)
		os.Exit(1)
	}
}

func run() error {
	paths, err := config.DefaultPaths(runtime.GOOS)
	if err != nil {
		return fmt.Errorf("locate the app folder: %w", err)
	}
	logger, closeLog, err := newLogger(paths)
	if err != nil {
		return err
	}
	defer closeLog()
	slog.SetDefault(logger)

	if err := os.Setenv("PATH", tools.ExtendedPath(runtime.GOOS, os.Getenv)); err != nil {
		return fmt.Errorf("extend PATH: %w", err)
	}
	logger.Info("starting", "version", buildinfo.Version, "channel", buildinfo.Channel,
		"os", runtime.GOOS, "arch", runtime.GOARCH, "appDir", paths.Root)

	rt := &wailsRuntime{}
	a, err := app.New(app.Deps{
		Paths:             paths,
		Runner:            tools.ExecRunner{},
		Keychain:          config.OSKeychain{},
		Runtime:           rt,
		Logger:            logger,
		AllowLocalUpdates: os.Getenv("OAL_UPDATE_ALLOW_LOCAL") == "1",
	})
	if err != nil {
		return fmt.Errorf("start the services: %w", err)
	}

	err = wails.Run(&options.App{
		Title:     "Open App Localizer",
		Width:     1280,
		Height:    800,
		MinWidth:  1024,
		MinHeight: 640,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 23, G: 25, B: 35, A: 1},
		OnStartup:        rt.startup,
		OnShutdown:       func(context.Context) { a.Shutdown() },
		Bind:             a.Bind(),
		Mac: &mac.Options{
			About: &mac.AboutInfo{Title: "Open App Localizer", Message: buildinfo.Version},
		},
		Linux: &linux.Options{ProgramName: "open-app-localizer"},
	})
	if err != nil {
		return fmt.Errorf("run the window: %w", err)
	}
	return nil
}

// newLogger logs to the rotating file in the app folder and to stderr.
// OAL_DEBUG=1 adds debug messages (SPEC §21: translation text is only ever
// logged at debug level, which is opt-in).
func newLogger(paths config.Paths) (*slog.Logger, func(), error) {
	level := slog.LevelInfo
	if os.Getenv("OAL_DEBUG") == "1" {
		level = slog.LevelDebug
	}
	w, err := logfile.Open(paths.Logs(), "oal.log", logMaxBytes, logKeep)
	if err != nil {
		// Logging to stderr alone beats not starting at all.
		l := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))
		l.Warn("could not open the log file; logging to stderr only", "error", err)
		return l, func() {}, nil
	}
	h := slog.NewTextHandler(io.MultiWriter(os.Stderr, w), &slog.HandlerOptions{Level: level})
	return slog.New(h), func() { _ = w.Close() }, nil
}

// wailsRuntime is app.Runtime over the Wails runtime, which needs the context
// Wails hands to OnStartup. Calls made before that are dropped: the window
// cannot show anything yet.
type wailsRuntime struct {
	mu  sync.Mutex
	ctx context.Context //nolint:containedctx // Wails' runtime functions need its startup context.
}

func (w *wailsRuntime) startup(ctx context.Context) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.ctx = ctx
}

func (w *wailsRuntime) get() context.Context {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.ctx
}

func (w *wailsRuntime) Emit(name string, data ...any) {
	if ctx := w.get(); ctx != nil {
		wruntime.EventsEmit(ctx, name, data...)
	}
}

func (w *wailsRuntime) OpenURL(url string) {
	if ctx := w.get(); ctx != nil {
		wruntime.BrowserOpenURL(ctx, url)
	}
}

func (w *wailsRuntime) Quit() {
	if ctx := w.get(); ctx != nil {
		wruntime.Quit(ctx)
	}
}
