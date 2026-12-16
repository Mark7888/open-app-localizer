package tools

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// GH runs gh commands.
type GH struct {
	r Runner
}

// NewGH returns a GH that runs its commands through r.
func NewGH(r Runner) *GH { return &GH{r: r} }

// apiTimeout bounds one gh api call; a paginated repo list of several pages
// stays well inside it.
const apiTimeout = 2 * time.Minute

// ErrHTTPNotFound is a gh api call GitHub answered with 404.
var ErrHTTPNotFound = errors.New("not found on GitHub")

// API runs `gh api` with args and returns what it printed.
func (g *GH) API(ctx context.Context, args ...string) ([]byte, error) {
	res, err := g.r.Run(ctx, Cmd{Name: "gh", Args: append([]string{"api"}, args...), Timeout: apiTimeout})
	var exit *ExitError
	if errors.As(err, &exit) && strings.Contains(exit.Stderr, "(HTTP 404)") {
		return nil, fmt.Errorf("%w: %s", ErrHTTPNotFound, exit.Stderr)
	}
	if err != nil {
		return nil, fmt.Errorf("gh api %s: %w", strings.Join(args, " "), err)
	}
	return res.Stdout, nil
}

// Token returns the GitHub token gh holds for github.com. It runs
// `gh auth token` every time and the caller must not keep the result: gh may
// hand out short-lived tokens it refreshes itself (SPEC §3.3). The token is
// never logged.
func (g *GH) Token(ctx context.Context) (string, error) {
	res, err := g.r.Run(ctx, Cmd{Name: "gh", Args: []string{"auth", "token", "--hostname", "github.com"}, Timeout: versionTimeout})
	if err != nil {
		return "", fmt.Errorf("get the GitHub token from gh: %w", err)
	}
	token := strings.TrimSpace(string(res.Stdout))
	if token == "" {
		return "", errors.New("gh printed no token; run `gh auth login`")
	}
	return token, nil
}
