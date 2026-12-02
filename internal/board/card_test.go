package board

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// cardBoard has comments, an odd indent (four spaces under nodes:), a block scalar and cards of every shape.
const cardBoard = `title: Demo   # the title
# the cards
nodes:
    a1: { title: A, kind: src }   # first
    # about c3
    c3:
        title: "Old title"
        text: |
          line one
          line two
        # inside c3
        kind: core
    # a comment at the cards' level
    d4: D | short
  # a shallower comment
edges:
  - a1 -> c3 -> d4
steps:
  - { title: One, show: [a1] }
`

func TestCardPrintsACardAsItIsWritten(t *testing.T) {
	for id, want := range map[string]string{
		"c3": "c3:\n    title: \"Old title\"\n    text: |\n      line one\n      line two\n    # inside c3\n    kind: core\n",
		"d4": "d4: D | short\n",
		"a1": "a1: { title: A, kind: src }   # first\n",
	} {
		got, err := Card(cardBoard, id)
		require.NoError(t, err, id)
		assert.Equal(t, want, got, id)
	}

	got, err := Card("nodes: { a1: A, c3: { title: \"C, three\" }, d4: D }\n", "c3")
	require.NoError(t, err)
	assert.Equal(t, "c3: { title: \"C, three\" }\n", got, "a card in a flow map")

	got, err = Card("nodes:\n  k: { id: real, title: R }\n", "real")
	require.NoError(t, err)
	assert.Equal(t, "k: { id: real, title: R }\n", got, "found by the id it carries")

	_, err = Card(cardBoard, "zz")
	assert.EqualError(t, err, "no card zz on this board")
}

// spliced checks that after differs from before only in before[start:end], which became mid.
func spliced(t *testing.T, before, after string, start, end int, mid string) {
	t.Helper()

	require.GreaterOrEqual(t, len(after), start+len(before)-end)
	assert.Equal(t, before[:start], after[:start], "every byte before the card")
	assert.Equal(t, before[end:], after[len(after)-(len(before)-end):], "every byte after the card")
	assert.Equal(t, mid, after[start:len(after)-(len(before)-end)], "the card itself")
}

func TestReplaceCardChangesOnlyTheCardsBytes(t *testing.T) {
	c3 := strings.Index(cardBoard, "    c3:")
	d4 := strings.Index(cardBoard, "    d4:")
	afterC3 := strings.Index(cardBoard, "    # a comment at the cards' level")
	afterD4 := strings.Index(cardBoard, "  # a shallower comment")

	out, err := ReplaceCard(cardBoard, "c3", "c3: New title | new text\n")
	require.NoError(t, err)
	spliced(t, cardBoard, out, c3, afterC3, "    c3: New title | new text\n")

	// a shorthand becomes a map; the new card keeps its own comments and indentation, shifted to the cards' indent
	out, err = ReplaceCard(cardBoard, "d4", "# replaced\nd4:\n  title: D map\n  kind: out   # now a map\n")
	require.NoError(t, err)
	spliced(t, cardBoard, out, d4, afterD4, "    # replaced\n    d4:\n      title: D map\n      kind: out   # now a map\n")

	b, err := Parse(out)
	require.NoError(t, err)
	assert.Equal(t, "D map", b.Nodes[2].Title)
	assert.Equal(t, "out", b.Nodes[2].Kind)

	// the first card, written as a flow map on its line
	a1 := strings.Index(cardBoard, "    a1:")
	out, err = ReplaceCard(cardBoard, "a1", "a1:\n  title: A2\n  kind: src\n")
	require.NoError(t, err)
	spliced(t, cardBoard, out, a1, strings.Index(cardBoard, "    # about c3"), "    a1:\n      title: A2\n      kind: src\n")
}

func TestReplaceCardInAFlowMapWritesItOnOneLine(t *testing.T) {
	before := "title: Flow\nnodes: { a1: A, c3: { title: \"C, three\", kind: core }, d4: D }   # cards\nedges: [ a1 -> c3 ]\n"
	start := strings.Index(before, "c3:")
	end := strings.Index(before, ", d4")

	out, err := ReplaceCard(before, "c3", "c3:\n  title: \"New: title\"\n  text: |\n    two\n    lines\n  width: 320\n  kind: out\n")
	require.NoError(t, err)
	spliced(t, before, out, start, end, `c3: { title: "New: title", text: "two\nlines\n", width: 320, kind: out }`)

	out, err = ReplaceCard(before, "c3", "c3: Plain\n")
	require.NoError(t, err)
	spliced(t, before, out, start, end, "c3: Plain")
}

func TestReplaceCardKeepsTheBoardsLineEndings(t *testing.T) {
	before := "nodes:\r\n  a: A\r\n  b: B\r\nedges: [ a -> b ]\r\n"
	out, err := ReplaceCard(before, "a", "a:\n  title: A2\n")
	require.NoError(t, err)
	assert.Equal(t, "nodes:\r\n  a:\r\n    title: A2\r\n  b: B\r\nedges: [ a -> b ]\r\n", out)

	// the last card of a file with no line break at its end
	out, err = ReplaceCard("nodes:\n  a: A\n  b: B", "b", "b: B2\n")
	require.NoError(t, err)
	assert.Equal(t, "nodes:\n  a: A\n  b: B2", out)
}

func TestReplaceCardRefusesWhatWouldChangeMoreThanTheCard(t *testing.T) {
	for _, c := range []struct{ id, card, err string }{
		{"zz", "zz: X\n", "no card zz on this board"},
		{"c3", "c4: X\n", "the card YAML is c4:, not c3: (a card keeps its id)"},
		{"c3", "c3: { id: other, title: X }\n", "the card YAML changes the id of c3 to other (a card keeps its id)"},
		{"c3", "c3: X\nd4: Y\n", "card YAML must be one key, the card's id, with the card under it (as kreida card prints it)"},
		{"c3", "- c3\n", "card YAML must be one key, the card's id, with the card under it (as kreida card prints it)"},
		{"c3", "  \n", "no card YAML on stdin"},
		{"c3", "c3: [unclosed\n", "card YAML: yaml: line 1: did not find expected ',' or ']'"},
	} {
		_, err := ReplaceCard(cardBoard, c.id, c.card)
		assert.EqualError(t, err, c.err, c.card)
	}

	_, err := ReplaceCard("nodes:\n  - { id: a, title: A }\n", "a", "a: B\n")
	assert.EqualError(t, err, "nodes: is not a map (id: card) in this board; use kreida set")

	// another card reads this one through an alias: changing it would change that card too
	_, err = ReplaceCard("nodes:\n  a: &x A\n  b: *x\n", "a", "a: B\n")
	assert.EqualError(t, err, "the board with this card does not read: yaml: unknown anchor 'x' referenced")

	_, err = ReplaceCard("nodes:\n  a: &x A\n  b: *x\n", "a", "a: &x B\n")
	assert.EqualError(t, err, "the card YAML would change more than this card (check its indentation and anchors)")
}

func TestCardGoesByTheIDTheBoardShows(t *testing.T) {
	// key a is card b, key b is card c: a note on card b means the first one
	board := "nodes:\n  a: { id: b, title: Card B }\n  b: { id: c, title: Card C }\n"

	got, err := Card(board, "b")
	require.NoError(t, err)
	assert.Equal(t, "a: { id: b, title: Card B }\n", got)

	out, err := ReplaceCard(board, "b", "a: { id: b, title: New B }\n")
	require.NoError(t, err)
	assert.Equal(t, "nodes:\n  a: { id: b, title: New B }\n  b: { id: c, title: Card C }\n", out)

	_, err = Card(board, "a")
	assert.EqualError(t, err, "no card a on this board", "no card goes by its key a")

	_, err = Card("nodes:\n  a: { id: x }\n  x: { id: x }\n", "x")
	assert.EqualError(t, err, "two cards go by id x on this board; use kreida set")
}

func TestANullIDIsNoIDAndCannotBecomeOne(t *testing.T) {
	board := "nodes:\n  c3: { id: null, title: Old }\n"

	got, err := Card(board, "c3")
	require.NoError(t, err)
	assert.Equal(t, "c3: { id: null, title: Old }\n", got)

	for _, in := range []string{"c3: { id: 'null', title: New }\n", "c3: { id: \"~\", title: New }\n"} {
		_, err = ReplaceCard(board, "c3", in)
		assert.ErrorContains(t, err, "the card YAML changes the id of c3", in)
	}

	out, err := ReplaceCard(board, "c3", "c3: { id: ~, title: New }\n")
	require.NoError(t, err)
	assert.Equal(t, "nodes:\n  c3: { id: ~, title: New }\n", out)
}

func TestKeepChompingScalarsKeepTheirBlankLines(t *testing.T) {
	board := "nodes:\n  c3: Old\n  d4: Untouched\n"
	in := "c3:\n  title: New\n  text: |+\n    body\n\n\n"

	out, err := ReplaceCard(board, "c3", in)
	require.NoError(t, err)
	assert.Equal(t, "nodes:\n  c3:\n    title: New\n    text: |+\n      body\n\n\n  d4: Untouched\n", out)

	// print and put back unchanged: the same bytes, for |+ and >+
	for _, text := range []string{out, strings.Replace(out, "|+", ">+", 1)} {
		got, err := Card(text, "c3")
		require.NoError(t, err)
		assert.Equal(t, in, strings.Replace(got, ">+", "|+", 1))

		back, err := ReplaceCard(text, "c3", got)
		require.NoError(t, err)
		assert.Equal(t, text, back)
	}

	// a card that keeps nothing loses the blank lines an editor left after it
	out, err = ReplaceCard(board, "c3", "c3: New\n\n\n")
	require.NoError(t, err)
	assert.Equal(t, "nodes:\n  c3: New\n  d4: Untouched\n", out)
}

func TestADocumentMarkerIsNoPartOfTheLastCard(t *testing.T) {
	board := "nodes:\n  c3: Old\n...\n"

	got, err := Card(board, "c3")
	require.NoError(t, err)
	assert.Equal(t, "c3: Old\n", got)

	out, err := ReplaceCard(board, "c3", "c3: New\n...\n")
	require.NoError(t, err)
	assert.Equal(t, "nodes:\n  c3: New\n...\n", out)
}
