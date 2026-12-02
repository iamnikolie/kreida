// Package boardlock is the one lock every writer of a board file takes (kreida set, card, undo, the page), so a
// read-modify-write of a board never interleaves with another write, in this process or another.
package boardlock

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// Lock takes the board's lock (an advisory flock on <home>/locks/<name>.lock, away from the watched boards directory)
// and returns its release. A second Lock of the same board blocks until the first is released, also within one
// process, so a holder must not call Lock again.
func Lock(home, name string) (func(), error) {
	dir := filepath.Join(home, "locks")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}

	f, err := os.OpenFile(filepath.Join(dir, name+".lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}

	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		f.Close()

		return nil, fmt.Errorf("lock board %s: %w", name, err)
	}

	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		f.Close()
	}, nil
}
