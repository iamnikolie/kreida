package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	dv "github.com/iamnikolie/kreida/internal/views"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const bindDoc = `{"version":1,"title":"Fixture","actions":[{"id":"run","label":"Run"}],"pages":[{"id":"work","title":"Tasks","blocks":[{"kind":"table","id":"data","columns":[{"key":"id","label":"ID"}]},{"kind":"text","id":"result"}]}]}`

func TestBindSources(t *testing.T) {
	dir := t.TempDir()
	manifest := filepath.Join(dir, "links.json")
	raw := `{"rows":[{"id":2}]}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "/", http.StatusTemporaryRedirect)
			return
		}
		_, _ = w.Write([]byte(raw))
	}))
	defer server.Close()
	if e := os.WriteFile(filepath.Join(dir, "rows.json"), []byte(raw), 0600); e != nil {
		t.Fatal(e)
	}
	for _, test := range []struct {
		source string
		pass   bool
	}{
		{`"file":"rows.json"`, true},
		{`"url":"` + server.URL + `"`, true},
		{`"url":"` + server.URL + `/redirect"`, false},
		{`"url":"http://example.org"`, false},
		{`"file":"rows.json","file":"x"`, false},
		{`"file":"rows.json","url":"` + server.URL + `"`, false},
		{`"command":["echo","[]"]`, false},
	} {
		body := `{"version":1,"sources":[{"block":"data","field":"rows",` + test.source + `}]}`
		if e := os.WriteFile(manifest, []byte(body), 0600); e != nil {
			t.Fatal(e)
		}
		m, e := loadBindings(manifest, false, false)
		w, err := dv.ParseWorkspace(strings.NewReader(bindDoc), "file", "")
		if err != nil {
			t.Fatal(err)
		}
		before := w.Revision
		if e == nil {
			w, e = m.attach(context.Background(), w)
		}
		if (e == nil) != test.pass {
			t.Errorf("%s unexpected %v", test.source, e)
		}
		if e == nil && (w.Revision == before || w.Pages[0].Blocks[0].Rows[0]["id"] != json.Number("2")) {
			t.Fatal("unbound source")
		}
	}
}

func TestBoundAction(t *testing.T) {
	dir := t.TempDir()
	manifest := filepath.Join(dir, "links.json")
	body := `{"version":1,"actions":[{"id":"run","target":"result","confirm":"Record this?","command":["echo","[{\"label\":\"Complete\"}]"]}]}`
	if e := os.WriteFile(manifest, []byte(body), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := loadBindings(manifest, false, true); e == nil {
		t.Fatal("implicit command")
	}
	if _, e := loadBindings(manifest, true, false); e == nil {
		t.Fatal("offline handler")
	}
	m, e := loadBindings(manifest, true, true)
	if e != nil {
		t.Fatal(e)
	}
	get := func() *dv.Workspace {
		w, e := dv.ParseWorkspace(strings.NewReader(bindDoc), "watch", "")
		if e != nil {
			t.Fatal(e)
		}
		w, e = m.attach(context.Background(), w)
		if e != nil {
			t.Fatal(e)
		}
		return w
	}
	w := get()
	if w.Actions[0].Confirm != "Record this?" {
		t.Fatal("confirmation missing")
	}
	for i := 0; i < 2; i++ {
		err := m.dispatch(context.Background(), w, []byte(`{"action":"run"}`))
		if err != nil {
			t.Fatal(err)
		}
		next := get()
		if w.Revision == next.Revision || next.Pages[0].Blocks[1].Rows[0]["label"] != "Complete" {
			t.Fatal("result or revision missing")
		}
		w = next
	}
}

func TestGenerateApp(t *testing.T) {
	const rows = `[{"name":"R","status":"Done","calls":2},{"name":"S","status":"Next","calls":4}]`
	for _, args := range [][]string{{}, {"--board", "status"}, {"--group", "status", "--metric", "calls"}} {
		var buf bytes.Buffer
		cmd := generateAppCommand(&App{Out: &buf, In: strings.NewReader(rows)})
		cmd.SetArgs(args)
		if e := cmd.Execute(); e != nil {
			t.Fatal(e)
		}
		w, e := dv.ParseWorkspace(&buf, "file", "")
		if e != nil {
			t.Fatal(e)
		}
		b := w.Pages[0].Blocks
		if len(args) == 2 {
			if len(b) != 1 || b[0].Kind != "board" {
				t.Fatal(b)
			}
		} else if len(b) != 3 || b[1].Kind != "pivot" || b[0].Link != "records" {
			t.Fatal(b)
		}
	}
}
