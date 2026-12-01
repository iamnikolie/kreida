package cmd_test

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const stepsBoard = "title: Deck\nnodes:\n  a: A\n  b: B\n  c: C\nsteps:\n  - a\n  - b\n  - c\n"

func TestPdfRefusesABoardWithoutStepsAndAMissingChromeAndWritesNoFile(t *testing.T) {
	e := newEnv(t)
	out := filepath.Join(t.TempDir(), "deck.pdf")

	e.ok("nodes:\n  a: A\n", "set", "flat")
	assert.Equal(t, "board flat has no steps: (a PDF page is one step; see Steps in kreida skill)", e.fail("", "pdf", "flat", "-o", out))
	assert.NoFileExists(t, out)

	e.ok(stepsBoard, "set", "deck")
	t.Setenv("KREIDA_CHROME", "")
	t.Setenv("PATH", t.TempDir())
	if _, err := os.Stat("/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"); err == nil {
		t.Setenv("KREIDA_CHROME", filepath.Join(t.TempDir(), "none"))
	}

	assert.Contains(t, e.fail("", "pdf", "deck", "-o", out), "no Chrome found (macOS app or google-chrome/chromium on PATH)")
	assert.NoFileExists(t, out)

	assert.Equal(t, "no board nope (kreida ls)", e.fail("", "pdf", "nope"))
}

// TestBinaryWritesAPdfPageForEachStep runs the real binary with a Chrome that copies one picture for every shot and
// notes the address it was given, so the pages and their order are checked without a browser.
func TestBinaryWritesAPdfPageForEachStep(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and starts the binary")
	}

	exe := bin(t)
	home := t.TempDir()
	port := freePort(t)
	dir := t.TempDir()

	var pic bytes.Buffer
	require.NoError(t, png.Encode(&pic, image.NewNRGBA(image.Rect(0, 0, 3, 2))))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "shot.png"), pic.Bytes(), 0o600))

	chrome := filepath.Join(dir, "chrome")
	script := "#!/bin/sh\nfor a in \"$@\"; do case \"$a\" in --screenshot=*) cp '" + dir + "/shot.png' \"${a#--screenshot=}\";; http*) echo \"$a\" >> '" + dir + "/urls';; esac; done\n"
	require.NoError(t, os.WriteFile(chrome, []byte(script), 0o755))

	// umask "" leaves the test's own; a run under a umask goes through sh, which sets it before kreida starts
	umask := ""
	kreida := func(stdin string, args ...string) (string, error) {
		c := exec.Command(exe, args...)
		if umask != "" {
			c = exec.Command("/bin/sh", append([]string{"-c", "umask " + umask + " && exec \"$0\" \"$@\"", exe}, args...)...)
		}

		c.Env = append(os.Environ(), "KREIDA_HOME="+home, "KREIDA_DIR=", fmt.Sprintf("KREIDA_PORT=%d", port), "KREIDA_LAN=", "KREIDA_CHROME="+chrome)
		c.Stdin = strings.NewReader(stdin)
		out, err := c.CombinedOutput()

		return string(out), err
	}

	t.Cleanup(func() { _, _ = kreida("", "down") })

	_, err := kreida(stepsBoard, "set", "deck")
	require.NoError(t, err)

	out := filepath.Join(dir, "deck.pdf")
	got, err := kreida("", "pdf", "deck", "-o", out, "--theme", "dark")
	require.NoError(t, err, got)
	assert.Equal(t, out+"\n", got)

	pdf, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Contains(t, string(pdf), "/Type /Pages /Count 3 ")
	assert.Len(t, regexp.MustCompile(`/MediaBox \[0 0 1440 900\]`).FindAll(pdf, -1), 3)

	urls, err := os.ReadFile(filepath.Join(dir, "urls"))
	require.NoError(t, err)

	base := fmt.Sprintf("http://127.0.0.1:%d/?b=deck&present=1&static=1&theme=dark&step=", port)
	assert.Equal(t, base+"1\n"+base+"2\n"+base+"3\n", string(urls))

	left, err := filepath.Glob(filepath.Join(dir, ".kreida-*"))
	require.NoError(t, err)
	assert.Empty(t, left, "no temp file next to the PDF")

	mode := func(f string) os.FileMode {
		st, err := os.Stat(f)
		require.NoError(t, err)

		return st.Mode().Perm()
	}

	// a new PDF takes the umask, as a PNG does
	umask = "077"
	private := filepath.Join(dir, "private.pdf")
	got, err = kreida("", "pdf", "deck", "-o", private)
	require.NoError(t, err, got)
	assert.Equal(t, os.FileMode(0o600), mode(private))

	umask = "022"
	open := filepath.Join(dir, "open.pdf")
	got, err = kreida("", "pdf", "deck", "-o", open)
	require.NoError(t, err, got)
	assert.Equal(t, os.FileMode(0o644), mode(open))

	// writing over a private PDF keeps it private
	got, err = kreida("", "pdf", "deck", "-o", private)
	require.NoError(t, err, got)
	assert.Equal(t, os.FileMode(0o600), mode(private))
}
