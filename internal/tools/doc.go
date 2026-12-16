// Package tools runs the external programs Open App Localizer depends on, git
// and gh (SPEC §3).
//
// Every command runs with a timeout, without a terminal or any input, and with
// GIT_TERMINAL_PROMPT=0 so that git fails instead of asking for a password.
// Captured stderr is scrubbed of anything that looks like a credential before
// it reaches an error message or a log (SPEC §21).
//
// Networked git commands first run with the user's own credentials and, on an
// authentication failure, are retried once with gh as the credential helper
// for that command only (SPEC §3.4). The user's git configuration is never
// modified.
package tools
