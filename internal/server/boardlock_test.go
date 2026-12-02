package server_test

import (
	"os"
	"strings"
	"testing"

	"github.com/iamnikolie/kreida/internal/boardlock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The page's card edit takes the same board lock as kreida card and set. The test plays card: it holds the lock from
// its read to its write of another card while the page's edit is in flight, and both edits are on the board after.
func TestPageEditWaitsForTheBoardLock(t *testing.T) {
	h := start(t)
	h.put("b", "title: T\nnodes:\n  a: Original A\n  b: Original B\n")

	unlock, err := boardlock.Lock(h.paths.Home, "b")
	require.NoError(t, err)

	done := make(chan reply, 1)

	go func() { done <- h.do("PATCH", "/api/boards/b/node/a", `{"title":"Page edit"}`) }()

	text, err := os.ReadFile(h.paths.BoardFile("b"))
	require.NoError(t, err)

	edited := strings.Replace(string(text), "b: Original B", "b: Card edit", 1)
	require.NoError(t, os.WriteFile(h.paths.BoardFile("b"), []byte(edited), 0o644))
	unlock()

	r := <-done
	require.Equal(t, 200, r.status, r.body)

	got, err := os.ReadFile(h.paths.BoardFile("b"))
	require.NoError(t, err)
	assert.Equal(t, "title: T\nnodes:\n  a: Page edit\n  b: Card edit\n", string(got))
}
