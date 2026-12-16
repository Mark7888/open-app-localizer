package update

import (
	"errors"
	"fmt"
	"os"
)

// swapIn puts next in place of current and keeps current as previous,
// replacing whatever previous held. Every platform swaps this way: a running
// Windows .exe cannot be overwritten but can be renamed, a running Linux
// binary can be renamed and replaced, and a macOS bundle must be replaced
// whole, never edited in place, or the running process can be killed for an
// invalid code signature.
//
// Every step is a rename within one directory, so it is atomic, and a failure
// half way puts current back.
func swapIn(current, next, previous string) error {
	if err := os.RemoveAll(previous); err != nil {
		return fmt.Errorf("remove the build kept from the update before last (%s): %w", previous, err)
	}
	if err := os.Rename(current, previous); err != nil {
		return fmt.Errorf("move the running build aside: %w", err)
	}
	if err := os.Rename(next, current); err != nil {
		if rerr := os.Rename(previous, current); rerr != nil {
			return errors.Join(
				fmt.Errorf("move the new build into place: %w", err),
				fmt.Errorf("and then put the old one back (it is at %s): %w", previous, rerr))
		}
		return fmt.Errorf("move the new build into place: %w", err)
	}
	return nil
}

// writable reports whether files can be created and renamed in dir.
func writable(dir string) error {
	f, err := os.CreateTemp(dir, ".oal-write-test-*")
	if err != nil {
		return fmt.Errorf("create a file in %s: %w", dir, err)
	}
	name := f.Name()
	_ = f.Close()
	if err := os.Remove(name); err != nil {
		return fmt.Errorf("remove %s: %w", name, err)
	}
	return nil
}
