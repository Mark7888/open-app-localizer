package tools

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// DefaultTimeout bounds a command that names no timeout of its own.
const DefaultTimeout = 30 * time.Second

// ErrNotFound reports a program that is not installed (not on PATH).
var ErrNotFound = errors.New("program not found")

// ErrTimeout reports a command that did not finish within its timeout.
var ErrTimeout = errors.New("command timed out")

// Cmd is one external command.
type Cmd struct {
	// Name is the program, looked up on PATH: "git" or "gh".
	Name string
	Args []string
	// Dir is the working directory; empty means the current one.
	Dir string
	// Env holds extra KEY=VALUE pairs, added to the process environment.
	Env []string
	// Timeout bounds the command; zero means DefaultTimeout.
	Timeout time.Duration
}

// String is the command line, for error messages. Arguments are never
// secrets: OAL passes no credential on a command line.
func (c Cmd) String() string {
	return strings.TrimSpace(c.Name + " " + strings.Join(c.Args, " "))
}

// Result is what a finished command printed.
type Result struct {
	Stdout []byte
	// Stderr is already scrubbed of credentials (Scrub).
	Stderr []byte
}

// ExitError is a command that ran and exited with a non-zero status.
type ExitError struct {
	Cmd  string
	Code int
	// Stderr is the command's scrubbed standard error, trimmed.
	Stderr string
}

func (e *ExitError) Error() string {
	msg := fmt.Sprintf("%s exited with status %d", e.Cmd, e.Code)
	if e.Stderr != "" {
		msg += ": " + e.Stderr
	}
	return msg
}

// Runner runs external commands. ExecRunner is the real one; tests use fakes.
type Runner interface {
	// Run runs cmd to completion. A command that exits non-zero returns its
	// output together with an *ExitError.
	Run(ctx context.Context, cmd Cmd) (Result, error)
}

// ExecRunner runs commands with os/exec.
type ExecRunner struct{}

// baseEnv is set for every command: nothing may wait for input that a GUI
// app can never give.
var baseEnv = []string{
	"GIT_TERMINAL_PROMPT=0",
	"GCM_INTERACTIVE=never",
	"GH_PROMPT_DISABLED=1",
	"GH_NO_UPDATE_NOTIFIER=1",
	"NO_COLOR=1",
	"LC_ALL=C",
}

// Run implements Runner.
func (ExecRunner) Run(ctx context.Context, cmd Cmd) (Result, error) {
	timeout := cmd.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	path, err := exec.LookPath(cmd.Name)
	if err != nil {
		return Result{}, fmt.Errorf("%w: %s", ErrNotFound, cmd.Name)
	}
	c := exec.CommandContext(ctx, path, cmd.Args...)
	c.Dir = cmd.Dir
	c.Env = append(append(os.Environ(), baseEnv...), cmd.Env...)
	c.Stdin = nil // the null device: nothing can be typed in
	var stdout, stderr bytes.Buffer
	c.Stdout, c.Stderr = &stdout, &stderr
	hideWindow(c)

	err = c.Run()
	res := Result{Stdout: stdout.Bytes(), Stderr: []byte(Scrub(stderr.String()))}
	switch {
	case err == nil:
		return res, nil
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return res, fmt.Errorf("%w after %s: %s", ErrTimeout, timeout, cmd)
	case ctx.Err() != nil:
		return res, fmt.Errorf("%s: %w", cmd, ctx.Err())
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return res, &ExitError{Cmd: cmd.String(), Code: exitErr.ExitCode(), Stderr: strings.TrimSpace(string(res.Stderr))}
	}
	return res, fmt.Errorf("run %s: %w", cmd, err)
}
