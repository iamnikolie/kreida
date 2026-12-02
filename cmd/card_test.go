package cmd_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/iamnikolie/kreida/cmd"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// noStdin runs a command line the way a shell does with nothing on stdin (</dev/null, or a terminal).
func (e *env) noStdin(args ...string) (string, string, error) {
	e.t.Helper()

	null, err := os.Open(os.DevNull)
	require.NoError(e.t, err)

	defer null.Close()

	var out, errOut bytes.Buffer

	root := cmd.NewRoot(&cmd.App{Out: &out, Err: &errOut, In: null, Dist: testDist, Thumb: e.thumbs()})
	root.SetArgs(args)
	err = root.Execute()

	return out.String(), errOut.String(), err
}

const cardDemo = `title: Demo   # the title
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
    d4: D | short
  # after the cards
edges:
  - a1 -> c3 -> d4
`

func TestCardPrintsOneCardAsWritten(t *testing.T) {
	e := newEnv(t)
	e.ok(cardDemo, "set", "b")

	out, _, err := e.noStdin("card", "b", "c3")
	require.NoError(t, err)
	assert.Equal(t, "c3:\n    title: \"Old title\"\n    text: |\n      line one\n      line two\n    # inside c3\n    kind: core\n", out)

	out, _, err = e.noStdin("card", "b", "d4")
	require.NoError(t, err)
	assert.Equal(t, "d4: D | short\n", out, "a shorthand card")

	out, _, err = e.noStdin("card", "b", "zz")
	require.EqualError(t, err, "no card zz on this board")
	assert.Empty(t, out, "nothing on stdout")

	_, _, err = e.noStdin("card", "b")
	require.EqualError(t, err, "no card id (kreida card b <id>)")

	help, _, err := e.noStdin("help")
	require.NoError(t, err)
	assert.Contains(t, help, "kreida card <name> <id>")
}

func TestCardReplacesOnlyThatCardsLines(t *testing.T) {
	e := newEnv(t)
	e.ok(cardDemo, "set", "b")

	start, end := strings.Index(cardDemo, "    c3:"), strings.Index(cardDemo, "    d4:")

	assert.Equal(t, "http://127.0.0.1:17999/?b=b\n", e.ok("c3:\n  title: New title\n  kind: out   # done\n", "card", "b", "c3"))

	after := e.board("b")
	tail := len(cardDemo) - end
	assert.Equal(t, cardDemo[:start], after[:start], "every byte before c3")
	assert.Equal(t, cardDemo[end:], after[len(after)-tail:], "every byte after c3")
	assert.Equal(t, "    c3:\n      title: New title\n      kind: out   # done\n", after[start:len(after)-tail])

	// a map card becomes a shorthand, a shorthand a map
	e.ok("c3: Short | again\n", "card", "b", "c3")
	e.ok("d4:\n  title: D\n  kind: warn\n", "card", "b", "d4")
	assert.Equal(t, strings.Replace(strings.Replace(cardDemo, cardDemo[start:end], "    c3: Short | again\n", 1),
		"    d4: D | short\n", "    d4:\n      title: D\n      kind: warn\n", 1), e.board("b"))
}

func TestCardRefusesWithOneLineAndNoWrite(t *testing.T) {
	e := newEnv(t)
	e.ok(cardDemo, "set", "b")

	f := filepath.Join(e.dir, "b.yaml")
	old := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	require.NoError(t, os.Chtimes(f, old, old))

	for _, c := range []struct{ id, in, err string }{
		{"zz", "zz: X\n", "no card zz on this board"},
		{"c3", "c4: X\n", "the card YAML is c4:, not c3: (a card keeps its id)"},
		{"c3", "c3: { id: c9, title: X }\n", "the card YAML changes the id of c3 to c9 (a card keeps its id)"},
		{"c3", "c3: { title: X, colour: red }\n", `invalid board: node c3: unknown key "colour" — quote values that contain commas or colons`},
		{"c3", "c3: [a, b]\n", `invalid board: node c3 must be "Title | text" or a map`},
		{"c3", "", "no card YAML on stdin (to print the card, give it none: kreida card b c3 </dev/null)"},
		{"c3", "c3: [unclosed\n", "card YAML: yaml: line 1: did not find expected ',' or ']'"},
	} {
		out, _, err := e.run(c.in, "card", "b", c.id)
		require.Error(t, err, c.in)
		assert.Equal(t, c.err, err.Error(), c.in)
		assert.NotContains(t, err.Error(), "\n", "one line")
		assert.Empty(t, out, c.in)

		assert.Equal(t, cardDemo, e.board("b"), c.in)

		st, err := os.Stat(f)
		require.NoError(t, err)
		assert.True(t, st.ModTime().Equal(old), "mtime unchanged: %s", c.in)
	}
}

func TestCardKeepsAVersionLikeSetAndUndoBringsTheOldCardBack(t *testing.T) {
	e := newEnv(t)
	e.ok(cardDemo, "set", "b")

	e.ok("c3: Changed\n", "card", "b", "c3")
	assert.Contains(t, e.board("b"), "    c3: Changed\n")

	versions := regexp.MustCompile(`(?m)^\d{13}  `).FindAllString(e.ok("", "history", "b"), -1)
	assert.Len(t, versions, 2, "the set and the card")

	e.ok("", "undo", "b")
	assert.Equal(t, cardDemo, e.board("b"))
}

func TestCardLeavesAMissingLastLineBreakAlone(t *testing.T) {
	e := newEnv(t)
	e.ok("nodes:\n  c3: Old\n  d4: Untouched\n", "set", "b")

	f := filepath.Join(e.dir, "b.yaml")
	require.NoError(t, os.WriteFile(f, []byte("nodes:\n  c3: Old\n  d4: Untouched"), 0o644))

	e.ok("c3: New\n", "card", "b", "c3")
	assert.Equal(t, "nodes:\n  c3: New\n  d4: Untouched", e.board("b"), "d4's bytes, its missing line break too")
}

func TestCardEditsAtOnceAllLand(t *testing.T) {
	e := newEnv(t)

	// a big board makes each edit slow enough for the others to overlap it
	var b strings.Builder

	b.WriteString("title: Many\nnodes:\n")

	for i := range 3000 {
		fmt.Fprintf(&b, "  n%d: Card %d\n", i, i)
	}

	e.ok(b.String(), "set", "b")

	const edits = 8

	var wg sync.WaitGroup

	errs := make([]error, edits)

	for i := range edits {
		wg.Add(1)

		go func() {
			defer wg.Done()

			_, _, errs[i] = e.run(fmt.Sprintf("n%d: Edited %d\n", i, i), "card", "b", fmt.Sprintf("n%d", i))
		}()
	}

	wg.Wait()

	after := e.board("b")

	for i := range edits {
		require.NoError(t, errs[i], i)
		assert.True(t, strings.Contains(after, fmt.Sprintf("\n  n%d: Edited %d\n", i, i)), "edit %d is kept", i)
	}

	assert.True(t, strings.HasSuffix(after, "\n  n2999: Card 2999\n"), "the other cards stay")
}
