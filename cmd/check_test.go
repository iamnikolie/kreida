package cmd_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCheckNeedsABoardAndChrome(t *testing.T) {
	e := newEnv(t)

	assert.Equal(t, "no board nope (kreida ls)", e.fail("", "check", "nope"))

	e.ok("nodes:\n  a: A\n", "set", "b")
	t.Setenv("KREIDA_CHROME", filepath.Join(t.TempDir(), "none"))
	assert.Contains(t, e.fail("", "check", "b"), "no Chrome found (macOS app or google-chrome/chromium on PATH)")
}

// TestBinaryChecksABoardInOneChromeRun runs the real binary with a Chrome that prints a page holding the report the
// test gives it, so the lines and exit status are checked without a browser.
func TestBinaryChecksABoardInOneChromeRun(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and starts the binary")
	}

	exe := bin(t)
	home := t.TempDir()
	port := freePort(t)
	dir := t.TempDir()
	report := filepath.Join(dir, "report")

	chrome := filepath.Join(dir, "chrome")
	script := "#!/bin/sh\nfor a in \"$@\"; do case \"$a\" in http*) echo \"$a\" >> '" + dir + "/urls';; esac; done\n" +
		"printf '<html><body><script type=\"application/json\" id=\"kreida-check\">'; cat '" + report + "'; printf '</script></body></html>'\n"
	require.NoError(t, os.WriteFile(chrome, []byte(script), 0o755))

	kreida := func(stdin string, args ...string) (string, error) {
		c := exec.Command(exe, args...)
		c.Env = append(os.Environ(), "KREIDA_HOME="+home, "KREIDA_DIR=", fmt.Sprintf("KREIDA_PORT=%d", port), "KREIDA_LAN=", "KREIDA_CHROME="+chrome)
		c.Stdin = strings.NewReader(stdin)
		out, err := c.CombinedOutput()

		return string(out), err
	}

	t.Cleanup(func() { _, _ = kreida("", "down") })

	_, err := kreida("nodes:\n  t: T\n  p: P\n  late: Late\nsteps:\n  - t\n  - late\n", "set", "deck")
	require.NoError(t, err)

	require.NoError(t, os.WriteFile(report, []byte(`{"views":3,"problems":[`+
		`{"card":"t","title":"users","step":null,"clip":203},`+
		`{"card":"p","title":"Order screen","step":null,"image":"missing"},`+
		`{"card":"late","title":"Late","step":2,"clip":12,"image":"not-loaded"}]}`), 0o600))

	out, err := kreida("", "check", "deck")
	require.Error(t, err)
	assert.Equal(t, 1, err.(*exec.ExitError).ExitCode())
	assert.Equal(t, `t "users": text clipped by 203 px
p "Order screen": picture file missing
late "Late" (step 2): text clipped by 12 px, picture did not load
kreida: deck: 3 card(s) to fix
`, out)

	require.NoError(t, os.WriteFile(report, []byte(`{"views":3,"problems":[],"small":[`+
		`{"step":1,"title":"All forty","scale":0.15,"text":1.9},{"step":2,"title":"","scale":0.29,"text":3.8}]}`), 0o600))

	out, err = kreida("", "check", "deck")
	require.Error(t, err)
	assert.Equal(t, 1, err.(*exec.ExitError).ExitCode())
	assert.Equal(t, `step 1 "All forty": too small to read, cards at 15% (text 1.9 px); spread its cards over more steps
step 2: too small to read, cards at 29% (text 3.8 px); spread its cards over more steps
kreida: deck: 2 step(s) to fix
`, out)

	require.NoError(t, os.WriteFile(report, []byte(`{"views":3,"problems":[]}`), 0o600))

	out, err = kreida("", "check", "deck")
	require.NoError(t, err, out)
	assert.Equal(t, "ok deck: no clipped text or missing picture in the board and its 2 steps\n", out)

	urls, err := os.ReadFile(filepath.Join(dir, "urls"))
	require.NoError(t, err)

	page := fmt.Sprintf("http://127.0.0.1:%d/?b=deck&present=1&static=1&check=1\n", port)
	assert.Equal(t, page+page+page, string(urls), "one Chrome run per check")
}
