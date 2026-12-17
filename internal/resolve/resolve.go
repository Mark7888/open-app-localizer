// Package resolve computes the resolve flow of a project (SPEC §12): which
// of the four steps (language changes, renames, deletions, translations)
// has work, which one is current, and what each step lists. Everything is
// worked out from the files on disk and the session state (SPEC §10.9), so
// the stepper falls back to an earlier step by itself when new changes
// arrive (SPEC §7.6).
package resolve

import (
	"slices"

	"github.com/Mark7888/open-app-localizer/internal/config"
	"github.com/Mark7888/open-app-localizer/internal/i18n"
	"github.com/Mark7888/open-app-localizer/internal/snapshot"
	"github.com/Mark7888/open-app-localizer/internal/validate"
)

// Step is one step of the stepper; StepApply follows the four.
type Step int

// The steps.
const (
	StepChanges      Step = 1
	StepRenames      Step = 2
	StepDeletions    Step = 3
	StepTranslations Step = 4
	StepApply        Step = 5
)

// Status is how a step stands.
type Status string

// The statuses.
const (
	// Done is a step with nothing (left) to do.
	Done Status = "done"
	// Current is the first step with work: the only one the user acts on.
	Current Status = "current"
	// Waiting is a later step that has work once the current one is done.
	Waiting Status = "waiting"
)

// StepInfo is one step as the stepper shows it.
type StepInfo struct {
	Step   Step   `json:"step"`
	Status Status `json:"status"`
	// Count is how much work is left in the step.
	Count int `json:"count"`
}

// LanguageChanges is how many step 1 changes a language has.
type LanguageChanges struct {
	Lang  string `json:"lang"`
	Count int    `json:"count"`
}

// Token is a primary token listed by step 3 or step 4.
type Token struct {
	NS   string `json:"ns"`
	Path string `json:"path"`
	// Key is the dotted key, for display.
	Key   string         `json:"key"`
	Value string         `json:"value"`
	State snapshot.State `json:"state"`
	// Previous is the approved value, when there is one.
	Previous *string `json:"previous"`
}

// Candidate is an added primary token that may be a removed one's new name.
type Candidate struct {
	NS    string `json:"ns"`
	Path  string `json:"path"`
	Key   string `json:"key"`
	Value string `json:"value"`
	// Exact is the same value; otherwise the values are similar ("rename
	// + change").
	Exact bool `json:"exact"`
	// Similarity of the values, 0–1.
	Similarity float64 `json:"similarity"`
	// Moved is a candidate in another namespace.
	Moved bool `json:"moved"`
}

// Rename is one row of the matching table (SPEC §12.3): a removed primary
// token and its candidates, best first.
type Rename struct {
	NS         string      `json:"ns"`
	Path       string      `json:"path"`
	Key        string      `json:"key"`
	Value      string      `json:"value"`
	Candidates []Candidate `json:"candidates"`
	// Suggested is the preselected candidate's index; -1 is "Not a
	// rename" (every candidate is taken by a better row).
	Suggested int `json:"suggested"`
}

// State is the stepper of a project.
type State struct {
	Current Step       `json:"current"`
	Steps   []StepInfo `json:"steps"`
	// Changes are step 1's changes per language.
	Changes []LanguageChanges `json:"changes"`
	// Renames are step 2's rows.
	Renames []Rename `json:"renames"`
	// Deletions are step 3's tokens.
	Deletions []Token `json:"deletions"`
	// Translations are the primary tokens step 4 needs a mode for.
	Translations []Token `json:"translations"`
	// Missing counts null tokens and tokens translations lack.
	Missing int `json:"missing"`
	// Absent counts the tokens translations lack (no key at all).
	Absent int `json:"absent"`
	// ToApprove counts filled-in translations waiting for approval.
	ToApprove int `json:"toApprove"`
	// Problems counts blocking problems other than missing tokens.
	Problems int `json:"problems"`
	// CanApply is no unfinished work (SPEC §10.6).
	CanApply bool `json:"canApply"`
}

// IsStep1 reports whether a translation's token counts as a step 1
// change: a change that OAL did not fill in from missing (SPEC §12.2).
func IsStep1(s config.SessionState, lang, ns string, t snapshot.Token) bool {
	return t.State.IsChange() && !s.IsFilled(config.TokenRef{Lang: lang, NS: ns, Path: t.Path.ID()})
}

type primaryToken struct {
	ref   config.TokenRef
	key   string
	value string
}

// Compute works out the stepper of a loaded project.
func Compute(m *snapshot.Model, problems []validate.Problem, s config.SessionState) State {
	st := State{Changes: []LanguageChanges{}, Renames: []Rename{}, Deletions: []Token{}, Translations: []Token{}}
	step1 := 0
	for _, l := range m.Languages[1:] {
		n := 0
		for _, f := range l.Files {
			if f.Err != nil {
				continue
			}
			for _, t := range f.Tokens() {
				switch {
				case t.State == snapshot.Missing:
					st.Missing++
				case IsStep1(s, l.Code, f.NS, t):
					n++
				case t.State.IsChange():
					st.ToApprove++
				}
			}
		}
		if n > 0 {
			st.Changes = append(st.Changes, LanguageChanges{Lang: l.Code, Count: n})
			step1 += n
		}
	}
	st.Absent = m.Absent()
	st.Missing += st.Absent

	var removed, added []primaryToken
	for _, ns := range m.Namespaces {
		f := m.Primary().File(ns)
		if f == nil || f.Err != nil {
			continue
		}
		for _, t := range f.Tokens() {
			ref := config.TokenRef{NS: ns, Path: t.Path.ID()}
			switch {
			case t.State == snapshot.Missing:
				st.Missing++
			case t.State == snapshot.Deleted && t.Snap.Kind == i18n.KindString:
				removed = append(removed, primaryToken{ref, t.Path.Dotted(), t.Snap.Str})
			case (t.State == snapshot.Added || t.State == snapshot.Changed) && t.Value.Kind == i18n.KindString:
				if t.State == snapshot.Added {
					added = append(added, primaryToken{ref, t.Path.Dotted(), t.Value.Str})
				}
				tok := Token{NS: ns, Path: ref.Path, Key: t.Path.Dotted(), Value: t.Value.Str, State: t.State}
				if t.Snap != nil {
					prev := t.Snap.Str
					tok.Previous = &prev
				}
				st.Translations = append(st.Translations, tok)
			}
		}
	}
	st.Renames = renames(removed, added, s)
	for _, r := range removed {
		if slices.ContainsFunc(st.Renames, func(x Rename) bool { return x.NS == r.ref.NS && x.Path == r.ref.Path }) {
			continue
		}
		prev := r.value
		st.Deletions = append(st.Deletions, Token{NS: r.ref.NS, Path: r.ref.Path, Key: r.key, Value: r.value, State: snapshot.Deleted, Previous: &prev})
	}
	for _, p := range problems {
		if p.Blocks && p.Kind != validate.MissingToken {
			st.Problems++
		}
	}
	st.CanApply = !validate.Unfinished(m, problems)

	counts := []int{step1, len(st.Renames), len(st.Deletions), len(st.Translations) + st.Missing + st.ToApprove + st.Problems}
	st.Current = StepApply
	for i, n := range counts {
		if n > 0 {
			st.Current = Step(i + 1)
			break
		}
	}
	if st.Current == StepApply && !st.CanApply {
		// Unfinished work that fits no step (an invalid value in the
		// primary, say) is fixed in the editor at step 4.
		st.Current = StepTranslations
	}
	for i, n := range counts {
		info := StepInfo{Step: Step(i + 1), Count: n, Status: Done}
		switch {
		case info.Step == st.Current:
			info.Status = Current
		case info.Step > st.Current && n > 0:
			info.Status = Waiting
		}
		st.Steps = append(st.Steps, info)
	}
	return st
}

// renames builds the matching table: every removed token with at least
// one candidate that has not been declined.
func renames(removed, added []primaryToken, s config.SessionState) []Rename {
	type scored struct {
		row   int
		cand  int
		score float64
	}
	rows := []Rename{}
	var all []scored
	for _, r := range removed {
		row := Rename{NS: r.ref.NS, Path: r.ref.Path, Key: r.key, Value: r.value, Suggested: -1}
		type ranked struct {
			c    Candidate
			path float64
		}
		var cs []ranked
		for _, a := range added {
			if s.IsDeclined(config.RenamePair{From: r.ref, To: a.ref}) {
				continue
			}
			exact := r.value == a.value
			sim := 1.0
			if !exact {
				sim = Similarity(r.value, a.value)
				if sim < SimilarityThreshold {
					continue
				}
			}
			cs = append(cs, ranked{
				c:    Candidate{NS: a.ref.NS, Path: a.ref.Path, Key: a.key, Value: a.value, Exact: exact, Similarity: sim, Moved: a.ref.NS != r.ref.NS},
				path: Similarity(r.ref.NS+":"+r.key, a.ref.NS+":"+a.key),
			})
		}
		if len(cs) == 0 {
			continue
		}
		slices.SortStableFunc(cs, func(x, y ranked) int {
			switch {
			case x.c.Similarity != y.c.Similarity:
				return cmpDesc(x.c.Similarity, y.c.Similarity)
			case x.path != y.path:
				return cmpDesc(x.path, y.path)
			}
			return 0
		})
		for i, c := range cs {
			row.Candidates = append(row.Candidates, c.c)
			all = append(all, scored{row: len(rows), cand: i, score: c.c.Similarity*2 + c.path})
		}
		rows = append(rows, row)
	}
	// Preselect greedily, best pairs first, so two removed keys are not
	// both matched with the same new key.
	slices.SortStableFunc(all, func(x, y scored) int { return cmpDesc(x.score, y.score) })
	taken := map[string]bool{}
	for _, sc := range all {
		row := &rows[sc.row]
		c := row.Candidates[sc.cand]
		id := c.NS + "\x00" + c.Path
		if row.Suggested >= 0 || taken[id] {
			continue
		}
		row.Suggested, taken[id] = sc.cand, true
	}
	return rows
}

func cmpDesc(a, b float64) int {
	switch {
	case a > b:
		return -1
	case a < b:
		return 1
	}
	return 0
}
