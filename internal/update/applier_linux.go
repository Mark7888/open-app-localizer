package update

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// linuxApplier replaces the running binary in place when its folder is
// writable (SPEC §20.4). A binary installed somewhere this account cannot
// write, such as /usr/bin by a package manager, is not touched: Ready says
// so and the Updates section offers the download page instead.
type linuxApplier struct {
	exe string
	err error
}

func platformApplier() Applier {
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	return &linuxApplier{exe: exe, err: err}
}

func (a *linuxApplier) Ready() error {
	if a.err != nil {
		return fmt.Errorf("the running program could not be located: %w", a.err)
	}
	if err := writable(filepath.Dir(a.exe)); err != nil {
		return fmt.Errorf("the app is in %s, which this account cannot write to; download the new version and replace it by hand", filepath.Dir(a.exe))
	}
	return nil
}

// Install unpacks the binary from the verified .tar.gz next to the running
// one and renames it into place. Linux lets a running binary be replaced
// this way: the old process keeps the old file open until it exits.
func (a *linuxApplier) Install(_ context.Context, path string) error {
	if err := a.Ready(); err != nil {
		return err
	}
	next := a.exe + ".new"
	if err := extractBinary(path, next); err != nil {
		return err
	}
	if err := swapIn(a.exe, next, a.exe+".old"); err != nil {
		_ = os.Remove(next)
		return err
	}
	return nil
}

// Relaunch starts the installed binary in a new session, so it outlives this
// process.
func (a *linuxApplier) Relaunch() error {
	cmd := exec.CommandContext(context.Background(), a.exe)
	cmd.Dir = filepath.Dir(a.exe)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start %s: %w", a.exe, err)
	}
	if err := cmd.Process.Release(); err != nil {
		return fmt.Errorf("release %s: %w", a.exe, err)
	}
	return nil
}
