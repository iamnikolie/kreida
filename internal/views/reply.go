package views

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/mail"
	"strings"
	"time"
)

// Live submissions send indices and proposed field edits. Reconstruct the
// answer from the original input, so it has the same shape as offline export.
type selection struct {
	Version int    `json:"version"`
	Mode    string `json:"mode"`
	Indices []*int `json:"indices"`
	Edits   []struct {
		Index   *int              `json:"index"`
		Updates map[string]string `json:"updates"`
	} `json:"edits"`
	Answers Row `json:"answers"`
}
type change struct {
	Index  int `json:"index"`
	Before Row `json:"before"`
	After  Row `json:"after"`
}
type response struct {
	Version int      `json:"version"`
	Mode    string   `json:"mode"`
	Rows    []Row    `json:"rows"`
	Indices []int    `json:"indices"`
	Changes []change `json:"changes"`
	Answers Row      `json:"answers"`
}

func (field Field) accepts(value any) bool {
	if value == nil {
		return false
	}
	if field.Type == "checkbox" {
		b, ok := value.(bool)
		return ok && (!field.Required || b)
	}
	if value == "" && !field.Required {
		return true
	}
	if field.Type == "number" {
		n, ok := value.(json.Number)
		return ok && browserNumber(n)
	}
	s, ok := value.(string)
	if !ok || len(s) > 65536 || field.Required && strings.TrimSpace(s) == "" {
		return false
	}
	switch field.Type {
	case "date":
		_, e := time.Parse("2006-01-02", s)
		return e == nil
	case "email":
		a, e := mail.ParseAddress(s)
		return e == nil && a.Address == s
	case "select":
		for _, v := range field.Options {
			if v == s {
				return true
			}
		}
		return false
	default:
		return true
	}
}
func (d *View) Reply(raw []byte) ([]byte, error) {
	var s selection
	invalid := errors.New("invalid selection or fields")
	if err := validDocuments(raw); err != nil {
		return nil, invalid
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	dec.UseNumber()
	if dec.Decode(&s) != nil || dec.Decode(new(any)) != io.EOF || s.Version != 1 || s.Answers == nil || s.Indices == nil || s.Edits == nil {
		return nil, invalid
	}
	fields := d.Fields
	if d.Mode == "form" {
		if s.Mode != "form" || len(s.Indices) != 0 || len(s.Edits) != 0 {
			return nil, invalid
		}
	} else {
		if s.Mode != "table" && s.Mode != "dashboard" && s.Mode != "kanban" {
			return nil, invalid
		}
		fields = []Field{{Name: "note", Type: "textarea"}}
	}
	if len(s.Answers) != len(fields) {
		return nil, invalid
	}
	for _, f := range fields {
		if !f.accepts(s.Answers[f.Name]) {
			return nil, fmt.Errorf("check field %q", f.Name)
		}
	}
	result := response{Version: 1, Mode: s.Mode, Indices: []int{}, Rows: []Row{}, Changes: []change{}, Answers: s.Answers}
	edited := map[int]Row{}
	values := map[string]map[string]bool{}
	for _, edit := range s.Edits {
		if edit.Index == nil || *edit.Index < 0 || *edit.Index >= len(d.Rows) || len(edit.Updates) == 0 {
			return nil, invalid
		}
		i := *edit.Index
		if _, dup := edited[i]; dup {
			return nil, invalid
		}
		before := d.Rows[i]
		after := Row{}
		for k, v := range before {
			after[k] = v
		}
		for k, v := range edit.Updates {
			if _, ok := before[k].(string); !ok || before[k] == v {
				return nil, invalid
			}
			allowed, ok := values[k]
			if !ok {
				allowed = map[string]bool{}
				for _, row := range d.Rows {
					val, ok := row[k].(string)
					if !ok || val == "" {
						return nil, invalid
					}
					allowed[val] = true
				}
				if len(allowed) > 100 {
					return nil, invalid
				}
				values[k] = allowed
			}
			if !allowed[v] {
				return nil, invalid
			}
			after[k] = v
		}
		edited[i] = after
		result.Changes = append(result.Changes, change{i, before, after})
	}
	seen := map[int]bool{}
	for _, index := range s.Indices {
		if index == nil {
			return nil, invalid
		}
		i := *index
		result.Indices = append(result.Indices, i)
		if i < 0 || i >= len(d.Rows) || seen[i] {
			return nil, invalid
		}
		seen[i] = true
		row := d.Rows[i]
		if after, ok := edited[i]; ok {
			row = after
		}
		result.Rows = append(result.Rows, row)
	}
	return json.Marshal(result)
}
