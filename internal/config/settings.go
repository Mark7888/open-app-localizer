package config

import (
	"errors"
	"io/fs"

	"github.com/Mark7888/open-app-localizer/internal/ai"
)

// Theme is the UI theme (SPEC §19).
type Theme string

// The themes.
const (
	ThemeSystem Theme = "system"
	ThemeLight  Theme = "light"
	ThemeDark   Theme = "dark"
)

// The update channels (SPEC §20.3).
const (
	ChannelStable  = "stable"
	ChannelBeta    = "beta"
	ChannelNightly = "nightly"
)

// settingsVersion is the schema version settings.json is written with.
const settingsVersion = 1

// Settings is settings.json: the global settings (SPEC §18.1).
type Settings struct {
	Version int   `json:"version"`
	Theme   Theme `json:"theme"`
	// UpdateChannel is stable, beta or nightly.
	UpdateChannel string `json:"updateChannel"`
	// NightlyCommit is the full SHA of the commit whose build the Nightly
	// channel installs.
	NightlyCommit string `json:"nightlyCommit,omitempty"`
	// FirstRunDone is set when the user has finished the first-run screen
	// (SPEC §5); later starts only repeat its dependency checks.
	FirstRunDone bool `json:"firstRunDone"`
	// SingleLineCells turns off growing editor cells into multi-line text
	// areas; cells stay one line and show ↵ for line breaks (SPEC §11.6).
	SingleLineCells bool `json:"singleLineCells"`
	// AI holds the default models, their Advanced options and the default
	// max rounds (SPEC §14.2, §18.1). Repositories may override them.
	AI ai.Config `json:"ai"`
}

// DefaultSettings are the settings of a fresh install.
func DefaultSettings() Settings {
	return Settings{Version: settingsVersion, Theme: ThemeSystem, UpdateChannel: ChannelStable, AI: ai.Config{}.Normalize()}
}

// Normalize replaces values this build does not know with their defaults.
func (s Settings) Normalize() Settings {
	s.Version = settingsVersion
	switch s.Theme {
	case ThemeSystem, ThemeLight, ThemeDark:
	default:
		s.Theme = ThemeSystem
	}
	switch s.UpdateChannel {
	case ChannelStable, ChannelBeta, ChannelNightly:
	default:
		s.UpdateChannel = ChannelStable
	}
	s.AI = s.AI.Normalize()
	return s
}

// LoadSettings reads settings.json. A missing file gives the defaults. A file
// that cannot be parsed gives the defaults and the error, so the caller can
// report it; the file is left alone until the user saves new settings.
func LoadSettings(path string) (Settings, error) {
	s := DefaultSettings()
	err := readJSON(path, &s)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return DefaultSettings(), nil
	case err != nil:
		return DefaultSettings(), err
	}
	return s.Normalize(), nil
}

// SaveSettings writes settings.json.
func SaveSettings(path string, s Settings) error {
	return writeJSON(path, s.Normalize())
}
