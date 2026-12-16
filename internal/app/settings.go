package app

import (
	"fmt"
	"time"

	"github.com/Mark7888/open-app-localizer/internal/config"
	"github.com/Mark7888/open-app-localizer/internal/update"
)

// Settings reads and saves the global settings (SPEC §18.1).
type Settings struct {
	app     *App
	d       Deps
	updates *update.Manager
}

// SettingsState is the settings and, when settings.json could not be read,
// why: the app then runs on the defaults and says so.
type SettingsState struct {
	Settings config.Settings `json:"settings"`
	Problem  string          `json:"problem,omitempty"`
}

// Get returns the current settings.
func (s *Settings) Get() SettingsState {
	st, err := config.LoadSettings(s.d.Paths.Settings())
	if err != nil {
		return SettingsState{Settings: st, Problem: err.Error()}
	}
	return SettingsState{Settings: st}
}

// Save stores new settings and returns them as stored. A Nightly commit given
// as a short hash is resolved to the full one first.
func (s *Settings) Save(next config.Settings) (config.Settings, error) {
	next = next.Normalize()
	if next.UpdateChannel == config.ChannelNightly && next.NightlyCommit != "" && len(next.NightlyCommit) != 40 {
		ctx, cancel := s.app.call(30 * time.Second)
		defer cancel()
		full, err := s.updates.ResolveCommit(ctx, next.NightlyCommit)
		if err != nil {
			return config.Settings{}, fmt.Errorf("resolve the Nightly commit: %w", err)
		}
		next.NightlyCommit = full
	}
	if err := config.SaveSettings(s.d.Paths.Settings(), next); err != nil {
		return config.Settings{}, fmt.Errorf("save the settings: %w", err)
	}
	s.updates.SetPreferences(update.Preferences{Channel: next.UpdateChannel, NightlyCommit: next.NightlyCommit})
	return next, nil
}
