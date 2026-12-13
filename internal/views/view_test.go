package views

import (
	"strings"
	"testing"
)

func TestViews(t *testing.T) {
	for _, mode := range []string{"kanban", "dashboard", "table"} {
		page, e := Render(strings.NewReader("{\"title\":\"</script><img>\",\"calls\":3}\n{\"title\":\"A\",\"calls\":6}"), Options{Mode: mode, Label: "title", Metric: "calls"})
		if e != nil || strings.Contains(string(page), "</script><img>") || !strings.Contains(string(page), `"calls":6`) || strings.Contains(string(page), "__DATA__") {
			t.Fatal(mode, e)
		}
	}
}
func TestBadViews(t *testing.T) {
	for _, tt := range []struct {
		opt  Options
		data string
	}{
		{Options{Mode: "form"}, `[{"name":"x","type":"text"},{"name":"x","type":"text"}]`},
		{Options{Mode: "form"}, `[{"name":"x","type":"select"}]`},
		{Options{Mode: "dashboard", Metric: "n"}, `{"n":"3"}`},
		{Options{Mode: "table", Label: "name"}, `{"n":1}`},
		{Options{Mode: "kanban"}, `[null]`},
	} {
		if _, e := Render(strings.NewReader(tt.data), tt.opt); e == nil {
			t.Fatal(tt)
		}
	}
}
