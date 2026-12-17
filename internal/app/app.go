// Package app holds the services the frontend calls through Wails bindings,
// and the names of the events Go pushes to it (SPEC §2). The services are
// thin: they wire the other internal packages together and contain no logic
// of their own beyond that.
package app

import (
	"context"
	"fmt"
	"log/slog"
	"runtime"
	"sync"
	"time"

	"github.com/Mark7888/open-app-localizer/internal/ai"
	"github.com/Mark7888/open-app-localizer/internal/config"
	"github.com/Mark7888/open-app-localizer/internal/github"
	"github.com/Mark7888/open-app-localizer/internal/tools"
	"github.com/Mark7888/open-app-localizer/internal/update"
)

// Runtime is the part of the Wails runtime the services use. The real one
// needs the context Wails hands to OnStartup; tests use a fake.
type Runtime interface {
	Emit(name string, data ...any)
	OpenURL(url string)
	Quit()
}

// Deps is what the services are built from.
type Deps struct {
	Paths    config.Paths
	Runner   tools.Runner
	Keychain config.Keychain
	Runtime  Runtime
	Logger   *slog.Logger
	Now      func() time.Time
	// After waits like time.After; the fetch loop uses it so tests can
	// drive time (SPEC §7.1). Nil means time.After.
	After func(time.Duration) <-chan time.Time
	// WatchAfter waits like time.After for the file watcher's debounce
	// (SPEC §10.7), separately from After so tests can drive each on its
	// own. Nil means time.After.
	WatchAfter func(time.Duration) <-chan time.Time
	// CloneURL is where a repository is cloned from. Nil means
	// https://github.com/<owner>/<name>.git (SPEC §3.4); tests point it at a
	// local repository.
	CloneURL func(owner, name string) string
	// AllowLocalUpdates lets a development build install updates
	// (OAL_UPDATE_ALLOW_LOCAL=1).
	AllowLocalUpdates bool
	// NewAIClient makes the OpenRouter client for an API key. Nil means
	// ai.NewOpenRouter; tests use a fake (SPEC §14.1).
	NewAIClient func(key string) ai.Client
	// AISleep waits between retries of an AI request (SPEC §14.10). Nil
	// means a timer; tests return at once.
	AISleep func(ctx context.Context, d time.Duration) error
}

// App owns the services and their shared lifetime.
type App struct {
	System   *System
	Settings *Settings
	Repos    *Repos
	Session  *Session
	Editor   *Editor
	AI       *AI
	Updates  *Updates

	// base is the app's lifetime: every call the frontend makes derives its
	// context from it, so shutting down cancels whatever is still running.
	// Wails bound methods receive no context of their own, which is why this
	// one context is kept in a struct.
	base   context.Context
	cancel context.CancelFunc
}

// New builds the services. It reads settings.json and hands the update
// settings to the updater.
func New(d Deps) (*App, error) {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.After == nil {
		d.After = time.After
	}
	if d.WatchAfter == nil {
		d.WatchAfter = time.After
	}
	base, cancel := context.WithCancel(context.Background())
	a := &App{base: base, cancel: cancel}

	gh := tools.NewGH(d.Runner)
	updates := &Updates{app: a}
	mgr, err := update.New(update.Options{
		Quit:       d.Runtime.Quit,
		OnChange:   updates.changed,
		AllowLocal: d.AllowLocalUpdates,
		Token:      gh.Token,
		Logger:     d.Logger,
	})
	if err != nil {
		cancel()
		return nil, fmt.Errorf("start the updater: %w", err)
	}
	updates.mgr, updates.rt = mgr, d.Runtime

	a.System = &System{app: a, d: d}
	a.Settings = &Settings{app: a, d: d, updates: mgr}
	reposMu := &sync.Mutex{}
	a.Session = &Session{app: a, d: d, reposMu: reposMu}
	a.Editor = &Editor{s: a.Session}
	a.AI = &AI{s: a.Session, d: d}
	a.Repos = &Repos{app: a, d: d, gh: github.NewClient(gh), mu: reposMu}
	a.Updates = updates

	s, err := config.LoadSettings(d.Paths.Settings())
	if err != nil {
		d.Logger.Warn("settings.json could not be read; using the defaults", "error", err)
	}
	mgr.SetPreferences(update.Preferences{Channel: s.UpdateChannel, NightlyCommit: s.NightlyCommit})
	return a, nil
}

// Shutdown cancels everything still running.
func (a *App) Shutdown() {
	a.cancel()
	a.Session.Close()
}

// Bind is what main hands to Wails to generate bindings for.
func (a *App) Bind() []any {
	return []any{a.System, a.Settings, a.Repos, a.Session, a.Editor, a.AI, a.Updates}
}

// call returns a context for one frontend call, bounded by timeout.
func (a *App) call(timeout time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(a.base, timeout)
}

// goos is runtime.GOOS; a variable only so tests can pretend.
var goos = runtime.GOOS
