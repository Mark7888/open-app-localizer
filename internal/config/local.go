package config

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/Mark7888/open-app-localizer/internal/ai"
)

// localVersion is the schema version local.json is written with.
const localVersion = 1

// Local is state/<repo>/local.json: the repo-wide settings that are kept
// on this computer and never committed (SPEC §4.4, §14.6).
type Local struct {
	Version int `json:"version"`
	// Context is the project context sent to the models: what the app is,
	// its audience and tone, style rules per language.
	Context  string             `json:"context"`
	Glossary []ai.GlossaryEntry `json:"glossary"`
}

// Local is a repository's local.json.
func (p Paths) Local(owner, name string) (string, error) {
	state, err := p.State(owner, name)
	if err != nil {
		return "", err
	}
	return filepath.Join(state, "local.json"), nil
}

// Normalize trims the glossary and drops entries without a term.
func (l Local) Normalize() Local {
	l.Version = localVersion
	out := make([]ai.GlossaryEntry, 0, len(l.Glossary))
	for _, g := range l.Glossary {
		g.Term = strings.TrimSpace(g.Term)
		if g.Term == "" {
			continue
		}
		tr := map[string]string{}
		for lang, v := range g.Translations {
			if v = strings.TrimSpace(v); v != "" && !g.NeverTranslate {
				tr[lang] = v
			}
		}
		g.Translations = tr
		g.Note = strings.TrimSpace(g.Note)
		out = append(out, g)
	}
	l.Glossary = out
	return l
}

// LoadLocal reads local.json; a missing file is empty settings.
func LoadLocal(path string) (Local, error) {
	var l Local
	err := readJSON(path, &l)
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	if err != nil {
		l = Local{}
	}
	return l.Normalize(), err
}

// SaveLocal writes local.json.
func SaveLocal(path string, l Local) error {
	return writeJSON(path, l.Normalize())
}
