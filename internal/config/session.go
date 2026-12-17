package config

import (
	"errors"
	"io/fs"
)

// sessionVersion is the schema version session files are written with.
const sessionVersion = 1

// UIState is the editor's remembered view of a project on a branch (SPEC
// §10.9): kept across restarts, and kept when Apply clears the rest of the
// session.
type UIState struct {
	// Language is the selected language.
	Language string `json:"language"`
	// Collapsed are the IDs of collapsed tree rows; everything else is
	// expanded.
	Collapsed []string `json:"collapsed"`
	// Filters are the active editor filters ("changed", "missing",
	// "problems").
	Filters []string `json:"filters"`
	// ProblemsOpen is whether the problems panel is shown.
	ProblemsOpen bool `json:"problemsOpen"`
}

// SessionState is state/<repo>/session/<branch>/<project-id>.json (SPEC
// §10.9). Declined renames and AI history join it with the resolve flow
// and AI.
type SessionState struct {
	Version int     `json:"version"`
	UI      UIState `json:"ui"`
}

// LoadSession reads a session file. A missing or unreadable file gives an
// empty state: nothing in it is needed to work, so a broken file is not
// worth stopping for. The error is returned for logging.
func LoadSession(path string) (SessionState, error) {
	var s SessionState
	err := readJSON(path, &s)
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	if err != nil {
		s = SessionState{}
	}
	s.Version = sessionVersion
	if s.UI.Collapsed == nil {
		s.UI.Collapsed = []string{}
	}
	if s.UI.Filters == nil {
		s.UI.Filters = []string{}
	}
	return s, err
}

// SaveSession writes a session file.
func SaveSession(path string, s SessionState) error {
	s.Version = sessionVersion
	return writeJSON(path, s)
}
