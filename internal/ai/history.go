package ai

import "slices"

// Kind is what a run does.
type Kind string

// The kinds of run (SPEC §14.11).
const (
	// Translate fills in tokens from the primary value.
	Translate Kind = "translate"
	// Review checks existing values and writes nothing (step 1's AI
	// review, Review with AI).
	Review Kind = "review"
	// Fix translates again with the reviewer's feedback (Fix with AI).
	Fix Kind = "fix"
)

// Ref names a token of a language (the shape of config.TokenRef).
type Ref struct {
	Lang string `json:"lang"`
	NS   string `json:"ns"`
	Path string `json:"path"`
}

// Verdict is the reviewer's judgement of one translation (SPEC §14.3).
type Verdict struct {
	Pass bool `json:"pass"`
	// Severity is "minor" or "major"; it matters only for a fail.
	Severity     string `json:"severity"`
	Reason       string `json:"reason"`
	SuggestedFix string `json:"suggestedFix,omitempty"`
}

// The severities.
const (
	Minor = "minor"
	Major = "major"
)

// Status is how an AI-touched token stands (SPEC §14.4).
type Status string

// The statuses.
const (
	// Passed is a reviewer's pass.
	Passed Status = "passed"
	// MinorIssues is a fail with minor severity: it ends the loop and is
	// shown, but is not "Reviewer rejected".
	MinorIssues Status = "minor"
	// Rejected is still a major fail after the last round, or a major
	// fail of a review: "Reviewer rejected" (SPEC §13).
	Rejected Status = "rejected"
	// Failed is a token the API could not handle; it can be retried
	// (SPEC §14.10).
	Failed Status = "failed"
)

// Caller names who made a call.
type Caller string

// The roles (SPEC §14.2), plus the code checks that run before review.
const (
	RoleTranslator Caller = "translator"
	RoleReviewer   Caller = "reviewer"
	RoleCheck      Caller = "check"
)

// Call is one exchange in a token's history (SPEC §14.5).
type Call struct {
	Role  Caller `json:"role"`
	Model string `json:"model,omitempty"`
	Round int    `json:"round"`
	// Input is what this token contributed to the request, as JSON: its
	// key, source value and context.
	Input string `json:"input,omitempty"`
	// Output is the translation (translator) or nothing (reviewer).
	Output  string   `json:"output,omitempty"`
	Verdict *Verdict `json:"verdict,omitempty"`
	// Usage is the whole request's, shared by Keys tokens.
	Usage Usage  `json:"usage"`
	Keys  int    `json:"keys"`
	Error string `json:"error,omitempty"`
}

// maxCalls bounds a token's history: older calls are dropped first.
const maxCalls = 60

// TokenHistory is the AI history of one token, kept in the session until
// Apply (SPEC §14.5).
type TokenHistory struct {
	Ref    Ref    `json:"ref"`
	Kind   Kind   `json:"kind"`
	Status Status `json:"status"`
	// Value is the value the run wrote ("" for a review): a "Reviewer
	// rejected" mark stands while the token still has it.
	Value   string   `json:"value"`
	Verdict *Verdict `json:"verdict,omitempty"`
	Error   string   `json:"error,omitempty"`
	Calls   []Call   `json:"calls"`
	// At is when the run finished with the token, in Unix milliseconds.
	At int64 `json:"at"`
}

// Merge adds a newer run's history to h: the status is the newer one's,
// the calls are appended.
func (h TokenHistory) Merge(newer TokenHistory) TokenHistory {
	calls := slices.Concat(h.Calls, newer.Calls)
	if len(calls) > maxCalls {
		calls = calls[len(calls)-maxCalls:]
	}
	newer.Calls = calls
	return newer
}
