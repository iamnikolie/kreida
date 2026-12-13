package views

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestWorkspaceTemplates(t *testing.T) {
	for _, name := range []string{"review", "compare", "plan", "analytics"} {
		raw, e := Template(name)
		if e != nil {
			t.Fatal(e)
		}
		w, e := ParseWorkspace(strings.NewReader(raw), "file", "test")
		if e != nil {
			t.Fatal(name, e)
		}
		out, e := w.HTML()
		if e != nil || len(out) < 10000 {
			t.Fatal(e)
		}
	}
}
func TestWorkspaceReply(t *testing.T) {
	src, _ := Template("plan")
	w, e := ParseWorkspace(strings.NewReader(src), "file", "")
	if e != nil {
		t.Fatal(e)
	}
	data := fmt.Sprintf(`{"revision":"%s","action":"plan","edits":[{"id":"tasks","index":0,"values":{"lane":"Active"}}],"selected":{"tasks":[0]},"answers":{}}`, w.Revision)
	if result, e := w.Reply([]byte(data)); e != nil || !json.Valid(result) {
		t.Fatal(e)
	}
	for _, change := range [][2]string{{"Active", "Other"}, {"lane", "title"}, {"[0]", "[0,0]"}, {"[0]", "[null]"}, {"[0]", "[99]"}, {"plan", "delete"}, {w.Revision, "stale"}, {`"answers":{}`, `"answers":{"x":{}}`}} {
		if _, e := w.Reply([]byte(strings.Replace(data, change[0], change[1], 1))); e == nil {
			t.Fatal(change)
		}
	}
	if w.find("tasks").Rows[0]["lane"] != "Ready" {
		t.Fatal("source mutated")
	}
}
func TestWorkspaceAmbiguity(t *testing.T) {
	src, _ := Template("compare")
	for _, s := range []string{src + "\n---\n{}\n", src + "\nversion: 1", src + "\nextra: bad", strings.Replace(src, "version: 1", "version: &foo 1", 1), strings.Replace(src, "id: choices", "id: options", 1), strings.Replace(src, "rating: 3", "rating: 9007199254740993", 1)} {
		if _, e := ParseWorkspace(strings.NewReader(s), "file", ""); e == nil {
			t.Fatal("accepted invalid document")
		}
	}
}

func TestPivotContract(t *testing.T) {
	source, e := Template("report")
	if e != nil {
		t.Fatal(e)
	}
	w, e := ParseWorkspace(strings.NewReader(source), "file", "")
	if e != nil {
		t.Fatal(e)
	}
	if w.find("counts").Aggregate != "count" {
		t.Fatal("missing count default")
	}
	for _, op := range []string{"sum", "avg", "min", "max"} {
		if _, e := ParseWorkspace(strings.NewReader(strings.Replace(source, "aggregate: sum", "aggregate: "+op, 1)), "file", ""); e != nil {
			t.Fatalf("%s: %v", op, e)
		}
	}
	for _, change := range [][2]string{
		{"link: tasks", "link: counts"},
		{"link: tasks", "link: missing"},
		{"link: tasks", ""},
		{"match: team", "match: absent"},
		{"group: state", "group: team"},
		{"group: state", "group: unknown"},
		{"aggregate: sum", "aggregate: count"},
		{"aggregate: sum", "aggregate: run"},
		{"value: hours", "value: missing"},
		{"value: hours", ""},
		{"value: hours", "value: hours\n        rows: [{a: b}]"},
		{"kind: table", "kind: table\n        aggregate: count"},
	} {
		if _, e := ParseWorkspace(strings.NewReader(strings.Replace(source, change[0], change[1], 1)), "file", ""); e == nil {
			t.Errorf("accepted invalid pivot %#v", change)
		}
	}
	if _, e := w.Reply([]byte(fmt.Sprintf(`{"revision":"%s","action":"save","selected":{"totals":[0]},"answers":{},"edits":[]}`, w.Revision))); e == nil {
		t.Fatal("pivot cannot accept row selection")
	}
}
