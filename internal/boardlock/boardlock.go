// Package boardlock is the one lock every writer of a board file takes (kreida set, card, undo, the page), so a
// read-modify-write of a board never interleaves with another write, in this process or another.
package boardlock

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// Waiting, when set, is called with the board's name each time a Lock finds the lock held by another holder, just
// before it waits. Tests set it to know a writer has reached the lock and is held there, with no sleep or timeout; it is
// set before the writers start and cleared after they are done.
var Waiting func(name string)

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

	err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		if Waiting != nil {
			Waiting(name)
		}

		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
	}

	if err != nil {
		f.Close()

		return nil, fmt.Errorf("lock board %s: %w", name, err)
	}

	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		f.Close()
	}, nil
}
