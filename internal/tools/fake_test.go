package tools

import (
	"context"
	"strings"
	"sync"
)

// fakeRunner answers commands from a table keyed by the command line.
type fakeRunner struct {
	mu      sync.Mutex
	answers map[string]fakeAnswer
	calls   []Cmd
}

type fakeAnswer struct {
	stdout string
	err    error
}

func (f *fakeRunner) Run(_ context.Context, cmd Cmd) (Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, cmd)
	a, ok := f.answers[cmd.String()]
	if !ok {
		return Result{}, &ExitError{Cmd: cmd.String(), Code: 127, Stderr: "unexpected command"}
	}
	return Result{Stdout: []byte(a.stdout)}, a.err
}

func (f *fakeRunner) commandLines() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, c := range f.calls {
		out = append(out, c.String())
	}
	return out
}

func joined(lines []string) string { return strings.Join(lines, "\n") }
