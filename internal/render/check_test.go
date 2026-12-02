package render_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/iamnikolie/kreida/internal/render"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// domChrome is a Chrome that prints dom for --dump-dom and writes its arguments to args.
func domChrome(t *testing.T, dom string) (chrome, args string) {
	t.Helper()

	dir := t.TempDir()
	chrome, args = filepath.Join(dir, "chrome"), filepath.Join(dir, "args")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "dom"), []byte(dom), 0o600))
	require.NoError(t, os.WriteFile(chrome, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > '"+args+"'\ncat '"+dir+"/dom'\n"), 0o755))

	return chrome, args
}

func TestCheckReadsTheReportThePageWroteIntoItself(t *testing.T) {
	chrome, args := domChrome(t, `<html><body><div id="root"></div><script type="application/json" id="kreida-check">`+
		`{"views":3,"problems":[{"card":"c","title":"<b>","step":2,"clip":37},{"card":"p","title":"P","step":null,"image":"missing"}],`+
		`"small":[{"step":1,"title":"All","scale":0.15,"text":1.9}]}`+
		`</script></body></html>`)

	r, err := render.Check(chrome, "http://127.0.0.1:1/?b=x&check=1", 2)
	require.NoError(t, err)
	assert.Equal(t, &render.CheckReport{Views: 3, Problems: []render.CheckProblem{
		{Card: "c", Title: "<b>", Step: 2, Clip: 37}, {Card: "p", Title: "P", Image: "missing"},
	}, Small: []render.CheckStep{{Step: 1, Title: "All", Scale: 0.15, Text: 1.9}}}, r)

	got, err := os.ReadFile(args)
	require.NoError(t, err)
	assert.Contains(t, string(got), "--window-size=1920,1200\n--dump-dom\nhttp://127.0.0.1:1/?b=x&check=1\n")
	assert.Contains(t, string(got), "--virtual-time-budget=10000\n", "two steps get their share of virtual time")
}

func TestCheckSaysSoWhenThePageWroteNoReport(t *testing.T) {
	chrome, _ := domChrome(t, `<html><body><div id="root"></div></body></html>`)

	_, err := render.Check(chrome, "http://127.0.0.1:1/", 0)
	require.ErrorContains(t, err, "the page wrote no check report")
}
