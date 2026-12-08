package cmd_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/iamnikolie/kreida/internal/boardlock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const lockDemo = "title: Lock\nnodes:\n  a: Original A\n  b: Original B\n"

// waitingAtLock makes every boardlock.Lock that finds a board's lock held say so on the channel it returns.
func waitingAtLock(t *testing.T) <-chan string {
	t.Helper()

	waiting := make(chan string, 16)
	boardlock.Waiting = func(name string) {
		select {
		case waiting <- name:
		default:
		}
	}

	t.Cleanup(func() { boardlock.Waiting = nil })

	return waiting
}

// heldAtLock returns once the writer that is to finish on done is held at the board's lock; a writer that finishes
// first wrote while the test held the lock, and fails the test.
func heldAtLock(t *testing.T, writer string, waiting <-chan string, done <-chan error) {
	t.Helper()

	select {
	case name := <-waiting:
		require.Equal(t, "b", name)
	case err := <-done:
		t.Fatalf("%s finished while the test held the board's lock (err %v): it did not wait for the lock", writer, err)
	}
}

// While the test holds the board's lock, card and set both reach it and wait there; once it is released they run one
// after the other, never interleaved. A whole-board set that runs after card replaces the board by design, but then
// card's version is in the history: what must never happen is card's stale write over set's edit. A writer that skips
// the lock finishes before it is seen waiting, which fails the test on every run.
func TestCardAndSetShareTheBoardLock(t *testing.T) {
	e := newEnv(t)
	e.ok(lockDemo, "set", "b")

	waiting := waitingAtLock(t)

	unlock, err := boardlock.Lock(e.home, "b")
	require.NoError(t, err)

	cardDone, setDone := make(chan error, 1), make(chan error, 1)

	go func() { _, _, err := e.run("a: Edited A\n", "card", "b", "a"); cardDone <- err }()
	heldAtLock(t, "card", waiting, cardDone)

	go func() {
		_, _, err := e.run(strings.Replace(lockDemo, "b: Original B", "b: Human edit", 1), "set", "b")
		setDone <- err
	}()
	heldAtLock(t, "set", waiting, setDone)

	// both are held at the lock, so the board is the one they meet
	assert.Equal(t, lockDemo, e.board("b"))
	unlock()

	require.NoError(t, <-cardDone)
	require.NoError(t, <-setDone)

	after := e.board("b")
	require.Contains(t, after, "b: Human edit", "set's edit is never overwritten by card")

	if !strings.Contains(after, "a: Edited A") {
		// set ran last and replaced the whole board: card's write landed first and is kept in the history
		assert.True(t, historyHas(t, e.home, "b", "a: Edited A\n  b: Original B"), "card's version is in the history")
	}
}

func historyHas(t *testing.T, home, name, text string) bool {
	t.Helper()

	files, err := filepath.Glob(filepath.Join(home, "history", name, "*.yaml"))
	require.NoError(t, err)

	for _, f := range files {
		b, err := os.ReadFile(f)
		require.NoError(t, err)

		if strings.Contains(string(b), text) {
			return true
		}
	}

	return false
}
