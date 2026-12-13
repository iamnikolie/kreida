package views

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestLiveResponses(t *testing.T) {
	v, err := Prepare(strings.NewReader(`[{"id":"9007199254740993","lane":"A"},{"id":"2","lane":"B"}]`), Options{Mode: "kanban"})
	if err != nil {
		t.Fatal(err)
	}
	input := `{"version":1,"mode":"table","answers":{"note":"check"},"indices":[0],"edits":[{"index":0,"updates":{"lane":"B"}}]}`
	got, err := v.Reply([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	var result response
	if err = json.Unmarshal(got, &result); err != nil || len(result.Changes) != 1 || result.Rows[0]["id"] != "9007199254740993" || result.Rows[0]["lane"] != "B" || v.Rows[0]["lane"] != "A" {
		t.Fatal(string(got), err)
	}
	for _, bad := range []string{
		strings.Replace(input, `"B"`, `"unseen"`, 1),
		strings.Replace(input, "[0]", "[0,0]", 1),
		strings.Replace(input, "[0]", "[2]", 1),
		strings.Replace(input, "[0]", "[null]", 1),
		strings.Replace(input, "table", "form", 1),
		strings.Replace(input, "note", "other", 1),
		strings.Replace(input, `"version":1`, `"version":1,"version":2`, 1),
		input + input,
	} {
		if _, e := v.Reply([]byte(bad)); e == nil {
			t.Fatal("accepted", bad)
		}
	}
}
func TestLiveForm(t *testing.T) {
	v, err := Prepare(strings.NewReader(`[{"name":"n","type":"number","required":true},{"name":"decision","type":"select","options":["Go","Hold"],"required":true}]`), Options{Mode: "form"})
	if err != nil {
		t.Fatal(err)
	}
	answer := `{"version":1,"mode":"form","indices":[],"edits":[],"answers":{"n":0.2,"decision":"Hold"}}`
	if _, e := v.Reply([]byte(answer)); e != nil {
		t.Fatal(e)
	}
	for _, bad := range []string{strings.Replace(answer, "0.2", "null", 1), strings.Replace(answer, "Hold", "No", 1), strings.Replace(answer, "Hold", "", 1), strings.Replace(answer, "0.2", "99999999999999999", 1)} {
		if _, e := v.Reply([]byte(bad)); e == nil {
			t.Fatal("accepted", bad)
		}
	}
}
func TestDataIntegrity(t *testing.T) {
	for _, s := range []string{`{"id":9007199254740993}`, `{"value":0.1234567890123456789}`, `{"price":1e9999}`, `{"a":2,"a":3}`, `{"id":2} {"id":`} {
		if _, e := Render(strings.NewReader(s), Options{Mode: "table"}); e == nil {
			t.Fatal("accepted", s)
		}
	}
	for _, s := range []string{`{"id":"9007199254740993"}`, `{"value":0.2}`, `{"price":1.2e-2}`, `{"a":0.01230000}`} {
		if _, e := Render(strings.NewReader(s), Options{Mode: "table"}); e != nil {
			t.Fatal(s, e)
		}
	}
}
