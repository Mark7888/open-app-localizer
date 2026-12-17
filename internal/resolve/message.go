package resolve

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Mark7888/open-app-localizer/internal/config"
)

// Summary is what an Apply commits, for the commit message (SPEC §17.2).
type Summary struct {
	Added   int `json:"added"`
	Changed int `json:"changed"`
	Renamed int `json:"renamed"`
	Deleted int `json:"deleted"`
	// Languages are the translations whose files change, by code.
	Languages []string `json:"languages"`
}

// Key identifies a primary token in Summarize's maps: namespace and path
// ID.
func Key(ns, path string) string { return ns + "\x00" + path }

// Summarize compares the primary's approved tokens before (at HEAD) and
// after (the snapshots now), keyed with Key. A confirmed rename whose old
// key is gone and whose new key is new counts as a rename, not as an
// addition and a deletion.
func Summarize(before, after map[string]string, renames []config.RenamePair, languages []string) Summary {
	s := Summary{Languages: slices.Sorted(slices.Values(languages))}
	s.Languages = slices.Compact(s.Languages)
	for k, v := range after {
		old, ok := before[k]
		switch {
		case !ok:
			s.Added++
		case old != v:
			s.Changed++
		}
	}
	for k := range before {
		if _, ok := after[k]; !ok {
			s.Deleted++
		}
	}
	seen := map[config.RenamePair]bool{}
	for _, r := range renames {
		from, to := Key(r.From.NS, r.From.Path), Key(r.To.NS, r.To.Path)
		_, fromBefore := before[from]
		_, fromAfter := after[from]
		_, toBefore := before[to]
		_, toAfter := after[to]
		if seen[r] || !fromBefore || fromAfter || toBefore || !toAfter {
			continue
		}
		seen[r] = true
		s.Renamed++
		s.Added--
		s.Deleted--
	}
	return s
}

// CommitMessage is the pre-filled commit message (SPEC §17.2), e.g.
// "i18n(web): add 12 keys, rename 3, delete 1; update de, fr, ja". The
// project name is the scope only when the repository has several
// projects.
func CommitMessage(project string, scoped bool, s Summary) string {
	prefix := "i18n"
	if scoped && project != "" {
		prefix += "(" + project + ")"
	}
	var parts []string
	for _, p := range []struct {
		verb string
		n    int
	}{{"add", s.Added}, {"change", s.Changed}, {"rename", s.Renamed}, {"delete", s.Deleted}} {
		if p.n <= 0 {
			continue
		}
		part := fmt.Sprintf("%s %d", p.verb, p.n)
		if len(parts) == 0 {
			part += " key"
			if p.n != 1 {
				part += "s"
			}
		}
		parts = append(parts, part)
	}
	body := strings.Join(parts, ", ")
	if len(s.Languages) > 0 {
		update := "update " + strings.Join(s.Languages, ", ")
		if body != "" {
			body += "; " + update
		} else {
			body = update
		}
	}
	if body == "" {
		body = "update snapshots"
	}
	return prefix + ": " + body
}
