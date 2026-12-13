// Package views renders standalone interactive data views embedded in kreida.
package views

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

//go:embed page.html
var page string

//go:embed view.js
var script string

//go:embed view.css
var css string

type Options struct {
	Mode   string `json:"mode"`
	Title  string `json:"title"`
	Group  string `json:"group"`
	Metric string `json:"metric"`
	Label  string `json:"label"`
	Live   bool   `json:"live"`
}
type Row = map[string]any
type Field struct {
	Name     string   `json:"name"`
	Label    string   `json:"label"`
	Type     string   `json:"type"`
	Required bool     `json:"required"`
	Options  []string `json:"options,omitempty"`
}
type View struct {
	Options
	Rows   []Row   `json:"rows"`
	Fields []Field `json:"fields"`
}

func Render(src io.Reader, opt Options) ([]byte, error) {
	d, err := Prepare(src, opt)
	if err != nil {
		return nil, err
	}
	return d.HTML()
}
func Prepare(src io.Reader, opt Options) (*View, error) {
	switch opt.Mode {
	case "form", "table", "kanban", "dashboard":
	default:
		return nil, errors.New("unknown data view")
	}
	if opt.Mode == "form" && (opt.Group != "" || opt.Metric != "" || opt.Label != "") {
		return nil, errors.New("forms do not have row, metric or group columns")
	}

	const limit = 16 << 20
	raw, err := io.ReadAll(io.LimitReader(src, limit+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > limit {
		return nil, errors.New("input exceeds 16 MiB")
	}
	if err := validDocuments(raw); err != nil {
		return nil, err
	}
	d := View{Options: opt, Rows: []Row{}, Fields: []Field{}}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	for {
		var value any
		if err = dec.Decode(&value); err == io.EOF {
			break
		} else if err != nil {
			return nil, err
		}
		list, ok := value.([]any)
		if !ok {
			list = []any{value}
		}
		for _, item := range list {
			row, ok := item.(Row)
			if !ok || len(row) == 0 {
				return nil, errors.New("expected nonempty objects")
			}
			if len(d.Rows) >= 50000 || d.Mode == "form" && len(d.Rows) >= 200 {
				return nil, errors.New("limit is 50000 rows or 200 form fields")
			}
			d.Rows = append(d.Rows, row)
		}
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, errors.New("supply a JSON array, object or NDJSON")
	}
	if d.Mode == "form" {
		seen := map[string]bool{}
		for _, row := range d.Rows {
			b, _ := json.Marshal(row)
			var f Field
			reader := json.NewDecoder(bytes.NewReader(b))
			reader.DisallowUnknownFields()
			if reader.Decode(&f) != nil || strings.TrimSpace(f.Name) == "" || seen[f.Name] || len(f.Name) > 128 {
				return nil, errors.New("form needs unique field names")
			}
			seen[f.Name] = true
			if f.Label == "" {
				f.Label = f.Name
			}
			if f.Type != "select" && len(f.Options) > 0 {
				return nil, errors.New("only selects may have options")
			}
			switch f.Type {
			case "text", "number", "email", "date", "textarea", "checkbox":
			case "select":
				used := map[string]bool{}
				for _, choice := range f.Options {
					if used[choice] || strings.TrimSpace(choice) == "" {
						return nil, errors.New("select options must be distinct and nonempty")
					}
					used[choice] = true
				}
				if len(f.Options) == 0 || len(f.Options) > 500 {
					return nil, errors.New("select needs options")
				}
			default:
				return nil, fmt.Errorf("unsupported field type %q", f.Type)
			}
			d.Fields = append(d.Fields, f)
		}
		if len(d.Fields) == 0 {
			return nil, errors.New("empty form")
		}
		d.Rows = []Row{}
	} else {
		fields := map[string]bool{}
		for _, r := range d.Rows {
			for k := range r {
				if strings.TrimSpace(k) == "" || len(k) > 512 {
					return nil, errors.New("invalid column name")
				}
				fields[k] = true
				if len(fields) > 200 {
					return nil, errors.New("limit is 200 columns")
				}
			}
		}
		for _, k := range []string{d.Label, d.Metric, d.Group} {
			if k != "" && !fields[k] {
				return nil, fmt.Errorf("unknown field %q", k)
			}
		}
		if d.Metric != "" {
			for _, r := range d.Rows {
				if v := r[d.Metric]; v != nil {
					if _, ok := v.(json.Number); !ok {
						return nil, fmt.Errorf("non-numeric metric %q", d.Metric)
					}
				}
			}
		}
	}
	return &d, nil
}
func (d *View) HTML() ([]byte, error) {
	b, e := json.Marshal(d)
	if e != nil {
		return nil, e
	}
	html := strings.NewReplacer("/*STYLE*/", css, "/*SCRIPT*/", script, "__DATA__", string(b)).Replace(page)
	return []byte(html), nil
}
