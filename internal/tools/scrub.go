package tools

import "regexp"

// secretPatterns match credentials that git, gh or a credential helper may
// print: GitHub tokens, OpenRouter keys, credentials inside a URL, and the
// password line of the git credential protocol.
var secretPatterns = []struct {
	re   *regexp.Regexp
	repl string
}{
	{regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{20,}`), "[REDACTED]"},
	{regexp.MustCompile(`\bgithub_pat_[A-Za-z0-9_]{20,}`), "[REDACTED]"},
	{regexp.MustCompile(`\bsk-or-[A-Za-z0-9_-]{10,}`), "[REDACTED]"},
	{regexp.MustCompile(`(?i)(https?://)[^/\s:@]+:[^/\s@]+@`), "${1}[REDACTED]@"},
	{regexp.MustCompile(`(?im)^(\s*password\s*=\s*).*$`), "${1}[REDACTED]"},
	{regexp.MustCompile(`(?i)(authorization:\s*(?:bearer|token|basic)\s+)\S+`), "${1}[REDACTED]"},
}

// Scrub removes anything that looks like a credential from s. Every captured
// stderr passes through it before it reaches an error message or a log.
func Scrub(s string) string {
	for _, p := range secretPatterns {
		s = p.re.ReplaceAllString(s, p.repl)
	}
	return s
}
