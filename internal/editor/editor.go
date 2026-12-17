// Package editor builds what the two-pane editor shows (SPEC §11): the
// file list with its counts, and one row model shared by both panes, so
// they scroll and expand together and line up row by row, with
// placeholder rows where one side lacks a key (SPEC §11.3).
//
// The alignment lives here, in Go, so it is worked out and tested once;
// the frontend only filters and draws the rows.
package editor

import (
	"slices"

	"github.com/Mark7888/open-app-localizer/internal/i18n"
	"github.com/Mark7888/open-app-localizer/internal/project"
	"github.com/Mark7888/open-app-localizer/internal/snapshot"
	"github.com/Mark7888/open-app-localizer/internal/validate"
)

// LanguageEntry is one entry of the file list (SPEC §11.2).
type LanguageEntry struct {
	Code string `json:"code"`
	// Name is the English name.
	Name string `json:"name"`
	// File is "de.json" (flat) or "de" (namespaced).
	File     string          `json:"file"`
	Primary  bool            `json:"primary"`
	Counts   snapshot.Counts `json:"counts"`
	Errors   int             `json:"errors"`
	Warnings int             `json:"warnings"`
}

// Stray is an unknown or misplaced file, listed with a warning icon and
// not selectable.
type Stray struct {
	File string `json:"file"`
	// UnknownLanguage is a name that is not a valid language code.
	UnknownLanguage bool `json:"unknownLanguage"`
}

// Overview is a project as the file list and problems panel show it.
type Overview struct {
	Languages []LanguageEntry    `json:"languages"`
	Strays    []Stray            `json:"strays"`
	Problems  []validate.Problem `json:"problems"`
	// Unfinished is unfinished work (SPEC §10.6).
	Unfinished bool `json:"unfinished"`
	// Collision is set when a dotted/nested key collision exists and the
	// project does not use literal dots: OAL asks whether it should
	// (SPEC §9.4).
	Collision bool `json:"collision"`
	// Namespaced is the project's layout.
	Namespaced bool `json:"namespaced"`
}

// BuildOverview sums up a loaded project.
func BuildOverview(m *snapshot.Model, problems []validate.Problem) Overview {
	o := Overview{
		Languages:  []LanguageEntry{},
		Strays:     []Stray{},
		Problems:   problems,
		Unfinished: validate.Unfinished(m, problems),
		Namespaced: m.Project.Layout == project.LayoutNamespaced,
	}
	if o.Problems == nil {
		o.Problems = []validate.Problem{}
	}
	for _, l := range m.Languages {
		e := LanguageEntry{
			Code: l.Code, Name: i18n.EnglishName(l.Code), File: l.Code,
			Primary: l.Code == m.Project.Primary, Counts: m.Counts(l.Code),
		}
		if !o.Namespaced {
			e.File += ".json"
		}
		for _, p := range problems {
			if p.Lang != l.Code {
				continue
			}
			if p.Level == validate.Error {
				e.Errors++
			} else {
				e.Warnings++
			}
		}
		o.Languages = append(o.Languages, e)
	}
	for _, s := range m.Strays {
		o.Strays = append(o.Strays, Stray{File: s.Rel, UnknownLanguage: s.UnknownLanguage})
	}
	o.Collision = !m.Project.LiteralDots && slices.ContainsFunc(problems, func(p validate.Problem) bool { return p.Kind == validate.KeyCollision })
	return o
}
