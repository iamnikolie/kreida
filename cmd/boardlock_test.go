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

// While the test holds the board's lock, card and set both wait for it; once it is released they run one after the
// other, never interleaved. A whole-board set that runs after card replaces the board by design, but then card's
// version is in the history: what must never happen is card's stale write over set's edit.
func TestCardAndSetShareTheBoardLock(t *testing.T) {
	e := newEnv(t)
	e.ok(lockDemo, "set", "b")

	unlock, err := boardlock.Lock(e.home, "b")
	require.NoError(t, err)

	cardDone, setDone := make(chan error, 1), make(chan error, 1)

	go func() { _, _, err := e.run("a: Edited A\n", "card", "b", "a"); cardDone <- err }()
	go func() {
		_, _, err := e.run(strings.Replace(lockDemo, "b: Original B", "b: Human edit", 1), "set", "b")
		setDone <- err
	}()

	// neither writes while the lock is held: whatever order they take, the board text read here is the one they meet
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
