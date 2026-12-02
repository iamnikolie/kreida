package cmd_test

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/iamnikolie/kreida/cmd"
	"github.com/iamnikolie/kreida/internal/notes"
	"github.com/iamnikolie/kreida/internal/paths"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// patience is how long a test waits for an event it is owed; a pass takes a fraction of it.
const patience = 10 * time.Second

type waiting struct {
	out    *lockedBuffer
	done   chan error
	cancel context.CancelFunc
}

// startWait runs `kreida <args>` in the background and returns once it says it is waiting (on stderr), so whatever the
// test writes next is new to it.
func (e *env) startWait(args ...string) *waiting {
	e.t.Helper()

	errR, errW := io.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	w := &waiting{out: &lockedBuffer{}, done: make(chan error, 1), cancel: cancel}

	go func() {
		root := cmd.NewRoot(&cmd.App{Out: w.out, Err: errW, In: strings.NewReader(""), Dist: testDist, Thumb: e.thumbs()})
		root.SetArgs(args)
		w.done <- root.ExecuteContext(ctx)

		_ = errW.Close()
	}()

	said := make(chan string, 1)

	go func() {
		line, _ := bufio.NewReader(errR).ReadString('\n')
		said <- line

		_, _ = io.Copy(io.Discard, errR)
	}()

	e.t.Cleanup(cancel)

	select {
	case line := <-said:
		require.Contains(e.t, line, "waiting for a new note on")
	case err := <-w.done:
		e.t.Fatalf("returned before it waited: %v, stdout %q", err, w.out.String())
	case <-time.After(patience):
		e.t.Fatal("never said it was waiting")
	}

	return w
}

// end waits for the command to return and gives its stdout.
func (w *waiting) end(t *testing.T) string {
	t.Helper()

	select {
	case err := <-w.done:
		require.NoError(t, err)
	case <-time.After(patience):
		t.Fatalf("still waiting; stdout so far %q", w.out.String())
	}

	return w.out.String()
}

func TestInboxWaitIgnoresTheOpenNoteAndReturnsWithTheNewOne(t *testing.T) {
	e := newEnv(t)
	e.ok("title: Demo\nnodes: { a1: A, c3: C }\n", "set", "demo")
	e.note("demo", "a1", "Seen already", at1)

	w := e.startWait("inbox", "demo", "--wait")

	_, err := notes.AddOnStep(paths.Paths{Home: e.home, Dir: e.dir}, "demo", "c3", "Shorter title", 2, at2)
	require.NoError(t, err)

	assert.Equal(t, "demo n2 on c3 · step 2 · you · "+when(at2)+"\n  Shorter title\n\n", w.end(t),
		"the new note, printed as the plain inbox prints it; never the one open at the start")
}

func TestInboxWaitJSONCarriesTheFieldsOfThePlainJSON(t *testing.T) {
	e := newEnv(t)
	e.ok("title: Demo\nnodes: { c3: C }\n", "set", "demo")

	w := e.startWait("inbox", "demo", "--wait", "--json")

	_, err := notes.AddOnStep(paths.Paths{Home: e.home, Dir: e.dir}, "demo", "c3", "Shorter title", 2, at2)
	require.NoError(t, err)

	got := w.end(t)

	var waited []map[string]any
	require.NoError(t, json.Unmarshal([]byte(got), &waited))

	var plain []map[string]any
	require.NoError(t, json.Unmarshal([]byte(e.ok("", "inbox", "demo", "--json")), &plain))

	assert.Equal(t, plain, waited)
	assert.Equal(t, "demo", waited[0]["board"])
	assert.EqualValues(t, 2, waited[0]["step"])
}

func TestInboxWaitTimesOutWithNoNewNotes(t *testing.T) {
	e := newEnv(t)
	e.ok("title: Demo\nnodes: { a1: A }\n", "set", "demo")

	start := time.Now()
	assert.Equal(t, "no new notes\n", e.ok("", "inbox", "demo", "--wait", "--timeout", "300ms"), "no notes file at all")
	assert.Less(t, time.Since(start), patience)

	e.note("demo", "a1", "Seen already", at1)
	assert.Equal(t, "no new notes\n", e.ok("", "inbox", "demo", "--wait", "--timeout", "300ms"), "only an old note")
}

func TestInboxWaitEndsQuietlyWhenStopped(t *testing.T) {
	e := newEnv(t)
	e.ok("title: Demo\n", "set", "demo")

	w := e.startWait("inbox", "demo", "--wait")
	w.cancel()

	assert.Empty(t, w.end(t), "a signal ends the wait without a word or an error")
}

func TestInboxWaitSurvivesAFileCutShort(t *testing.T) {
	e := newEnv(t)
	e.ok("title: Demo\nnodes: { a1: A }\n", "set", "demo")
	e.note("demo", "a1", "Seen already", at1)

	p := paths.Paths{Home: e.home, Dir: e.dir}

	// the file with the new note is made aside, so the wait can only ever see it cut or whole
	side := paths.Paths{Home: t.TempDir(), Dir: t.TempDir()}

	_, err := notes.Add(side, "demo", "a1", "Seen already", at1)
	require.NoError(t, err)
	_, err = notes.Add(side, "demo", "a1", "New", at2)
	require.NoError(t, err)

	whole, err := os.ReadFile(side.NotesFile("demo"))
	require.NoError(t, err)

	w := e.startWait("inbox", "demo", "--wait")

	require.NoError(t, os.WriteFile(p.NotesFile("demo"), whole[:len(whole)/2], 0o644))

	select {
	case err := <-w.done:
		t.Fatalf("returned on a half file: %v, stdout %q", err, w.out.String())
	default:
	}

	require.NoError(t, os.WriteFile(p.NotesFile("demo"), whole, 0o644))

	assert.Equal(t, "demo n2 on a1 · you · "+when(at2)+"\n  New\n\n", w.end(t))
}

func TestInboxWaitRefusesWhatItCannotDo(t *testing.T) {
	e := newEnv(t)
	e.ok("title: Demo\n", "set", "demo")

	assert.Contains(t, e.fail("", "inbox", "--wait"), "needs a board name")
	assert.Contains(t, e.fail("", "inbox", "demo", "--timeout", "5s"), "--timeout goes with --wait")
	assert.Contains(t, e.fail("", "inbox", "demo", "--wait", "--all"), "drop --all")
	assert.Contains(t, e.fail("", "inbox", "demo", "--wait", "--timeout", "-1s"), "bad --timeout")
	assert.Contains(t, e.fail("", "inbox", "nope", "--wait"), "nope")
}
