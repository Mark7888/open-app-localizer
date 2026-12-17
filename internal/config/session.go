package config

import (
	"errors"
	"io/fs"
	"slices"

	"github.com/Mark7888/open-app-localizer/internal/ai"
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

// TokenRef names one token of a project: its namespace ("" in a flat
// project) and its path as an i18n.Path ID. Lang is "" where the token is
// the same in every language.
type TokenRef struct {
	Lang string `json:"lang,omitempty"`
	NS   string `json:"ns"`
	Path string `json:"path"`
}

// RenamePair is a removed primary token and an added one that may be its
// new name (SPEC §12.3).
type RenamePair struct {
	From TokenRef `json:"from"`
	To   TokenRef `json:"to"`
}

// SessionState is state/<repo>/session/<branch>/<project-id>.json (SPEC
// §10.9).
type SessionState struct {
	Version int `json:"version"`
	// Declined are rename suggestions the user said are not renames; they
	// are not suggested again (SPEC §12.3).
	Declined []RenamePair `json:"declined"`
	// Renamed are the renames confirmed since the last Apply, for the
	// commit message (SPEC §17.2).
	Renamed []RenamePair `json:"renamed"`
	// Filled are translations OAL wrote into a missing (null) token. They
	// are reviewed in step 4, not step 1 (SPEC §12.2).
	Filled []TokenRef `json:"filled"`
	// AI is the AI history of every token an AI run touched (SPEC
	// §14.5).
	AI []ai.TokenHistory `json:"ai"`
	UI UIState           `json:"ui"`
}

// AIHistory returns the history of a token, if it has one.
func (s SessionState) AIHistory(r ai.Ref) (ai.TokenHistory, bool) {
	for _, h := range s.AI {
		if h.Ref == r {
			return h, true
		}
	}
	return ai.TokenHistory{}, false
}

// AddAIHistory merges a run's history of a token into the session.
func (s *SessionState) AddAIHistory(h ai.TokenHistory) {
	for i, old := range s.AI {
		if old.Ref == h.Ref {
			s.AI[i] = old.Merge(h)
			return
		}
	}
	s.AI = append(s.AI, h)
}

// IsFilled reports whether t was filled in from missing.
func (s SessionState) IsFilled(t TokenRef) bool { return slices.Contains(s.Filled, t) }

// AddFilled remembers that t was filled in from missing.
func (s *SessionState) AddFilled(t TokenRef) {
	if !s.IsFilled(t) {
		s.Filled = append(s.Filled, t)
	}
}

// IsDeclined reports whether a rename pair was declined.
func (s SessionState) IsDeclined(p RenamePair) bool { return slices.Contains(s.Declined, p) }

// ClearResolve forgets everything but the UI state: what Apply does (SPEC
// §10.9).
func (s *SessionState) ClearResolve() {
	s.Declined, s.Renamed, s.Filled, s.AI = []RenamePair{}, []RenamePair{}, []TokenRef{}, []ai.TokenHistory{}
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
	if s.Declined == nil {
		s.Declined = []RenamePair{}
	}
	if s.Renamed == nil {
		s.Renamed = []RenamePair{}
	}
	if s.Filled == nil {
		s.Filled = []TokenRef{}
	}
	if s.AI == nil {
		s.AI = []ai.TokenHistory{}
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
