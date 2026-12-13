package cmd_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const sampleContext = `title: Billing overview
nodes:
  first: Start | private note
  mid: Work | inspect this
  last: Done
  other: Detached
edges:
  - first -> mid -> last
`

func TestBoardContext(t *testing.T) {
	e := newEnv(t)
	e.ok(sampleContext, "set", "sample")
	require.Equal(t, sampleContext, e.ok("", "cat", "sample"))
	require.Contains(t, e.ok("", "ls", "--filter", "BILLING"), "Billing overview")
	require.JSONEq(t, "[]", e.ok("", "ls", "--filter", "missing", "--json"))
	require.NoError(t, os.WriteFile(filepath.Join(e.dir, "broken.yaml"), []byte("["), 0600))
	var list []struct {
		Name, Revision string
		Valid          bool
		Cards, Edges   int
	}
	require.NoError(t, json.Unmarshal([]byte(e.ok("", "ls", "--json")), &list))
	require.Len(t, list, 2)
	require.False(t, list[0].Valid)
	require.True(t, list[1].Valid)
	require.Equal(t, 4, list[1].Cards)
	require.Equal(t, 2, list[1].Edges)
	require.Len(t, list[1].Revision, 64)
	summary := e.ok("", "cat", "sample", "--summary")
	require.Contains(t, summary, list[1].Revision)
	require.Contains(t, summary, "Detached")
	require.NotContains(t, summary, "private note")
	require.NotContains(t, summary, "inspect this")
	for _, test := range []struct {
		id           string
		depth        string
		count, links int
	}{{"first", "0", 1, 0}, {"first", "1", 2, 1}, {"first", "2", 3, 2}, {"mid", "1", 3, 2}} {
		text := e.ok("", "cat", "sample", "--focus", test.id, "--depth", test.depth)
		var view struct{ Nodes, Links []json.RawMessage }
		require.NoError(t, json.Unmarshal([]byte(text), &view))
		require.Len(t, view.Nodes, test.count)
		require.Len(t, view.Links, test.links)
		require.NotContains(t, text, "Detached")
		if test.id == "mid" {
			require.Contains(t, text, "inspect this")
			require.NotContains(t, text, "private note")
		}
	}
	for _, args := range [][]string{{"--depth", "0"}, {"--focus", "unknown"}, {"--focus", "first", "--depth", "-1"}, {"--summary", "--focus", "mid"}, {"--focus="}} {
		e.fail("", append([]string{"cat", "sample"}, args...)...)
	}
}

func TestCheckedSet(t *testing.T) {
	e := newEnv(t)
	preview := e.ok(sampleContext, "set", "b", "--dry-run")
	require.Contains(t, preview, `"changed":true`)
	require.NoFileExists(t, filepath.Join(e.dir, "b.yaml"))
	e.ok(sampleContext, "set", "b")
	var summary struct{ Revision string }
	require.NoError(t, json.Unmarshal([]byte(e.ok("", "cat", "b", "--summary")), &summary))
	require.Len(t, summary.Revision, 64)
	v2 := strings.NewReplacer("Work |", "Review |", "other: Detached", "fresh: New").Replace(sampleContext)
	v2 = strings.TrimSuffix(v2, "\n")
	opts := []string{"set", "b", "--if-match", summary.Revision}
	prior := e.ok("", "history", "b")
	var diff struct {
		Added, Removed, Updated []string
		Previous, Revision      string
		Changed                 bool
	}
	require.NoError(t, json.Unmarshal([]byte(e.ok(v2, append(opts, "--dry-run")...)), &diff))
	require.Equal(t, summary.Revision, diff.Previous)
	require.True(t, diff.Changed)
	require.Equal(t, []string{"other"}, diff.Removed)
	require.Equal(t, []string{"fresh"}, diff.Added)
	require.Equal(t, []string{"mid"}, diff.Updated)
	require.Equal(t, sampleContext, e.board("b"))
	require.Equal(t, prior, e.ok("", "history", "b"))
	e.fail("[", "set", "b", "--dry-run")
	e.fail(v2, "set", "b", "--if-match=")
	e.ok(v2, opts...)
	require.Contains(t, e.ok("", "cat", "b", "--summary"), diff.Revision)
	require.Contains(t, e.fail(sampleContext, opts...), "revision mismatch")
	require.Equal(t, v2+"\n", e.board("b"))
	require.Contains(t, e.ok(v2, "set", "b", "--dry-run"), `"changed":false`)
	e.ok("", "undo", "b")
	require.Equal(t, sampleContext, e.board("b"))
}
