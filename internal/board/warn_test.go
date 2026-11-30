package board_test

import (
	"testing"

	"github.com/iamnikolie/kreida/internal/board"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWarnings(t *testing.T) {
	warn := func(src string) []string {
		t.Helper()

		b, err := board.Parse(src)
		require.NoError(t, err)

		return board.Warnings(b)
	}

	flat := "groups:\n  a: { label: A, direction: TB }\n  b: { label: B, direction: TB }\nnodes:\n  x: { group: a }\n  y: { group: b }\n"

	got := warn(flat + "edges: [x -> y]\n")
	require.Len(t, got, 1)
	assert.Contains(t, got[0], "edge x -> y crosses groups")
	assert.Contains(t, got[0], "the direction of a, b is ignored")

	assert.Empty(t, warn(flat), "no edge across groups")
	assert.Empty(t, warn(flat+"edges: [a -> b]\n"), "an edge between top-level groups keeps their direction")
	assert.Empty(t, warn(flat+"edges: [x ~~~ y]\n"), "an invisible edge is not drawn")
	assert.Empty(t, warn("layout: columns\n"+flat+"edges: [x -> y]\n"), "columns never flatten")
	assert.Empty(t, warn("groups:\n  a: A\n  b: B\nnodes:\n  x: { group: a }\n  y: { group: b }\nedges: [x -> y]\n"),
		"no group asks for its own direction")
	assert.Empty(t, warn("groups:\n  a: { label: A, direction: TB }\n  p: { label: People, band: top }\n"+
		"nodes:\n  x: { group: a }\n  y: { group: p }\nedges: [y -> x]\n"), "a band is laid out apart")
}
