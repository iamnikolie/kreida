package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	dv "github.com/iamnikolie/kreida/internal/views"
	"github.com/spf13/cobra"
	"io"
	"os"
	"sort"
	"strings"
)

type appQuery struct {
	title, label, metric, group, board, unit string
}

func generateAppCommand(a *App) *cobra.Command {
	var q appQuery
	var out, library string
	var components bool
	c := &cobra.Command{Use: "generate [rows.jsonl|-]", Short: "Infer an interactive report or planning board from JSON rows", Args: cobra.MaximumNArgs(1), RunE: func(c *cobra.Command, args []string) error {
		var r io.Reader = a.In
		if len(args) > 0 && args[0] != "-" {
			f, e := os.Open(args[0])
			if e != nil {
				return e
			}
			defer f.Close()
			r = f
		}
		v, e := dv.Prepare(r, dv.Options{Mode: "table", Label: q.label, Metric: q.metric, Group: q.group})
		if e != nil {
			return e
		}
		d, e := q.compose(v.Rows)
		if e != nil {
			return e
		}
		if components && out != "" {
			return errors.New("use --components without --out")
		}
		if library != "" {
			data, e := readRegular(library, 1<<20)
			if e != nil {
				return e
			}
			defs := map[string]dv.Block{}
			if e = dv.DecodeJSON(data, &defs); e != nil {
				return e
			}
			if len(defs) == 0 {
				return errors.New("expected a nonempty component library")
			}
			for name, def := range defs {
				orig, ok := d.Widgets[name]
				if !ok || orig.Kind != def.Kind {
					return fmt.Errorf("component %q does not match the generated report", name)
				}
				d.Widgets[name] = def
			}
			if st, e := os.Stat(out); e == nil {
				if src, e := os.Stat(library); e == nil && os.SameFile(src, st) {
					return errors.New("preserve the input library")
				}
			}
		}
		spec, e := json.MarshalIndent(d, "", "  ")
		if e != nil {
			return e
		}
		w, e := dv.ParseWorkspace(bytes.NewReader(spec), "file", "")
		if e != nil {
			return e
		}
		if components {
			return json.NewEncoder(a.Out).Encode(d.Widgets)
		}
		if out == "" {
			_, e = a.Out.Write(append(spec, '\n'))
			return e
		}
		body, e := w.HTML()
		if e != nil {
			return e
		}
		return saveView(a, out, args, body)
	}}
	f := c.Flags()
	f.StringVar(&q.title, "title", "Data review", "workspace title")
	f.StringVar(&q.label, "label", "", "row name, timestamp or identifier")
	f.StringVar(&q.metric, "metric", "", "numeric column for a linked chart")
	f.StringVar(&q.group, "group", "", "dimension for a linked pivot")
	f.StringVar(&q.board, "board", "", "editable lane column instead of a report")
	f.StringVar(&q.unit, "unit", "", "display unit for the metric")
	f.StringVarP(&out, "out", "o", "", "write a standalone HTML app instead of JSON")
	f.BoolVar(&components, "components", false, "emit reusable widget definitions without data")
	f.StringVar(&library, "library", "", "customize matching generated widgets with a JSON component library")
	return c
}

func (q appQuery) compose(rows []dv.Row) (dv.Document, error) {
	d := dv.Document{Version: 1, Title: q.title, Widgets: map[string]dv.Block{}}
	if len(rows) == 0 {
		return d, errors.New("supply one or more records")
	}
	numeric := map[string]bool{}
	fields := []string{}
	for _, r := range rows {
		for k, v := range r {
			if _, known := numeric[k]; !known {
				fields = append(fields, k)
				numeric[k] = true
			}
			switch v.(type) {
			case json.Number:
			case string, bool, nil:
				numeric[k] = false
			default:
				return d, fmt.Errorf("flatten nested values in column %q first", k)
			}
		}
	}
	if len(fields) > 100 {
		return d, errors.New("choose at most 100 columns")
	}
	sort.Strings(fields)
	prefer := func(current string, names []string, number bool, skip string) string {
		if current != "" {
			return current
		}
		for _, k := range append(names, fields...) {
			if match, ok := numeric[k]; ok && number == match && k != skip {
				return k
			}
		}
		return ""
	}
	if q.label == "" {
		q.label = prefer("", []string{"name", "title", "task", "date", "day", "at", "id"}, false, q.board)
	}
	if q.label == "" {
		q.label = fields[0]
	}
	if q.board != "" && (q.group != "" || q.metric != "" || q.board == q.label) {
		return d, errors.New("use --board with a distinct label and without a group or metric")
	}
	if q.metric == "" && q.board == "" {
		q.metric = prefer("", []string{"value", "count", "calls", "ms", "cost", "tokens"}, true, q.label)
	}
	if q.metric != "" && q.metric == q.label {
		return d, errors.New("metric and label must differ")
	}
	if q.board == "" && q.group == "" {
		for _, k := range []string{"status", "team", "agent", "category", "type", "owner", "state"} {
			if n, ok := numeric[k]; ok && !n && k != q.label {
				q.group = k
				break
			}
		}
	}
	sort.SliceStable(fields, func(i, j int) bool { return fields[i] == q.label && fields[j] != q.label })
	columns := []dv.Column{}
	for _, k := range fields {
		c := dv.Column{Key: k, Label: strings.ReplaceAll(k, "_", " ")}
		if numeric[k] {
			c.Format = "number"
		}
		if k == q.board {
			seen := map[string]bool{}
			for _, r := range rows {
				lane, ok := r[k].(string)
				if !ok || strings.TrimSpace(lane) == "" {
					return d, errors.New("every lane must be nonempty text")
				}
				if !seen[lane] {
					seen[lane] = true
					c.Options = append(c.Options, lane)
				}
			}
			c.Edit = "select"
			c.Required = true
		}
		columns = append(columns, c)
	}
	p := dv.Pane{ID: "overview", Title: "Overview", Heading: q.title}
	add := func(id string, b dv.Block, data []dv.Row) {
		key := id + "Widget"
		d.Widgets[key] = b
		p.Blocks = append(p.Blocks, dv.Block{ID: id, Widget: key, Rows: data})
	}
	if q.board != "" {
		if _, ok := numeric[q.board]; !ok {
			return d, errors.New("unknown board column")
		}
		add("tasks", dv.Block{Kind: "board", Title: "Work queue", Columns: columns, Group: q.board}, rows)
		d.Actions = []dv.Action{{ID: "plan", Label: "Save plan"}}
	} else {
		if q.metric != "" && len(rows) > 1 && len(rows) <= 240 && len(rows)*2 <= 50000 {
			chart := []dv.Row{}
			for _, r := range rows {
				n, ok := r[q.metric].(json.Number)
				if !ok || r[q.label] == nil {
					chart = nil
					break
				}
				chart = append(chart, dv.Row{"label": fmt.Sprint(r[q.label]), "value": n})
			}
			if len(chart) > 0 {
				b := dv.Block{Title: strings.ReplaceAll(q.metric, "_", " ") + " by " + q.label, Kind: "bars", Unit: q.unit, Link: "records", Match: q.label}
				if len(chart) > 12 || q.label == "day" || q.label == "date" || q.label == "at" {
					b.Kind = "trend"
					b.Columns = []dv.Column{{Key: "label", Label: q.label}, {Key: "value", Label: q.metric}}
				}
				if q.group != "" {
					b.Span = 6
				}
				add("chart", b, chart)
			}
		}
		if q.group != "" {
			b := dv.Block{Kind: "pivot", Title: "Breakdown by " + q.group, Aggregate: "count", Link: "records", Match: q.group}
			if len(p.Blocks) > 0 {
				b.Span = 6
			}
			if q.metric != "" && numeric[q.metric] && q.metric != q.group {
				b.Aggregate = "sum"
				b.Value = q.metric
				b.Title = "Total " + q.metric + " by " + q.group
			}
			add("breakdown", b, nil)
		}
		add("records", dv.Block{Kind: "table", Title: "Records", Columns: columns}, rows)
	}
	d.Pages = []dv.Pane{p}
	d.Context = fmt.Sprintf("%d records · %d columns", len(rows), len(columns))
	return d, nil
}
