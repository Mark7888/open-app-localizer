package tools

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"
)

// Git runs git commands.
type Git struct {
	r Runner
}

// NewGit returns a Git that runs its commands through r.
func NewGit(r Runner) *Git { return &Git{r: r} }

// Run runs a local git command (one that never touches the network) in dir.
func (g *Git) Run(ctx context.Context, dir string, timeout time.Duration, args ...string) (Result, error) {
	return g.r.Run(ctx, Cmd{Name: "git", Args: args, Dir: dir, Timeout: timeout}) //nolint:wrapcheck // The runner's errors already name the command.
}

// ghCredentialArgs make gh git's only credential helper for one command
// (SPEC §3.4). The empty value first clears every helper the user configured,
// so theirs is not asked again; nothing is written to any git config.
var ghCredentialArgs = []string{"-c", "credential.helper=", "-c", "credential.helper=!gh auth git-credential"}

// RunNetwork runs a networked git command (clone, fetch, pull, push) in dir.
// It first runs with the user's own credentials (their credential helper or
// SSH); if git fails for want of authentication, it runs once more with gh as
// the credential helper (SPEC §3.4).
func (g *Git) RunNetwork(ctx context.Context, dir string, timeout time.Duration, args ...string) (Result, error) {
	return g.RunNetworkProgress(ctx, dir, timeout, nil, args...)
}

// RunNetworkProgress is RunNetwork with each line of git's standard error
// handed to progress as it is printed (see Cmd.Progress); progress may be nil.
func (g *Git) RunNetworkProgress(ctx context.Context, dir string, timeout time.Duration, progress func(string), args ...string) (Result, error) {
	cmd := Cmd{Name: "git", Args: args, Dir: dir, Timeout: timeout, Progress: progress}
	res, err := g.r.Run(ctx, cmd)
	var exit *ExitError
	if err == nil || !errors.As(err, &exit) || !IsAuthError(exit.Stderr) {
		return res, err //nolint:wrapcheck // The runner's errors already name the command.
	}
	slog.InfoContext(ctx, "git authentication failed; retrying with gh as the credential helper", "command", firstArg(args))
	cmd.Args = append(append([]string{}, ghCredentialArgs...), args...)
	return g.r.Run(ctx, cmd) //nolint:wrapcheck // As above.
}

// authFailures are what git prints when it could not authenticate. GitHub
// answers an unauthenticated request for a private repository with "not
// found", so that counts as well.
var authFailures = []string{
	"authentication failed",
	"could not read username",
	"could not read password",
	"terminal prompts disabled",
	"permission denied (publickey",
	"invalid username or password",
	"http basic: access denied",
	"repository not found",
	"the requested url returned error: 401",
	"the requested url returned error: 403",
	"support for password authentication was removed",
}

// IsAuthError reports whether git's stderr says it could not authenticate.
func IsAuthError(stderr string) bool {
	s := strings.ToLower(stderr)
	for _, f := range authFailures {
		if strings.Contains(s, f) {
			return true
		}
	}
	return false
}

func firstArg(args []string) string {
	if len(args) == 0 {
		return ""
	}
	return args[0]
}
