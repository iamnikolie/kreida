package views

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

//go:embed app.html
var shell string

//go:embed app.css
var appStyles string

//go:embed app.js
var appScript string

//go:embed app_layout.js
var layoutScript string

//go:embed app_analysis.js
var analysisScript string

var appCode = strings.NewReplacer("/*LAYOUT*/", layoutScript, "/*ANALYSIS*/", analysisScript).Replace(appScript)

type Column struct {
	Key      string   `json:"key"`
	Label    string   `json:"label"`
	Edit     string   `json:"edit"`
	Options  []string `json:"options"`
	Required bool     `json:"required"`
	Format   string   `json:"format"`
}
type Block struct {
	ID        string   `json:"id"`
	Kind      string   `json:"kind"`
	Widget    string   `json:"widget"`
	Title     string   `json:"title"`
	Hint      string   `json:"hint"`
	Span      int      `json:"span"`
	Columns   []Column `json:"columns"`
	Rows      []Row    `json:"rows"`
	Group     string   `json:"group"`
	Link      string   `json:"link"`
	Match     string   `json:"match"`
	Unit      string   `json:"unit"`
	Value     string   `json:"value,omitempty"`
	Aggregate string   `json:"aggregate,omitempty"`
}
type Pane struct {
	ID      string  `json:"id"`
	Title   string  `json:"title"`
	Heading string  `json:"heading"`
	Hint    string  `json:"hint"`
	Blocks  []Block `json:"blocks"`
}
type Action struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Confirm string `json:"confirm"`
}
type Document struct {
	Version int              `json:"version"`
	Title   string           `json:"title"`
	Context string           `json:"context"`
	Pages   []Pane           `json:"pages"`
	Widgets map[string]Block `json:"widgets,omitempty"`
	Actions []Action         `json:"actions"`
}
type Workspace struct {
	Initial json.RawMessage `json:"initial,omitempty"`
	Document
	Revision string `json:"revision"`
	Mode     string `json:"mode"`
	Session  string `json:"session"`
}

var idPattern = regexp.MustCompile("^[A-Za-z][A-Za-z0-9_-]{0,63}$")

func validID(s string) bool {
	return idPattern.MatchString(s) && s != "constructor" && s != "prototype" && s != "toString"
}

// DecodeJSON validates a single, browser-safe document with no unknown fields.
func DecodeJSON(data []byte, target any) error { return strictObject(data, target) }

func strictObject(b []byte, v any) error {
	if err := validDocuments(b); err != nil {
		return err
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	if d.Decode(new(any)) != io.EOF {
		return errors.New("expected one document")
	}
	return nil
}
func yamlValue(node *yaml.Node, depth int) error {
	if depth > 40 || node.Kind == yaml.AliasNode || node.Anchor != "" {
		return errors.New("avoid YAML aliases, anchors and deep nesting")
	}
	if node.Kind == yaml.MappingNode {
		for i := 0; i < len(node.Content); i += 2 {
			if node.Content[i].ShortTag() != "!!str" {
				return errors.New("use text keys")
			}
		}
	}
	for _, child := range node.Content {
		if err := yamlValue(child, depth+1); err != nil {
			return err
		}
	}
	return nil
}
func ParseWorkspace(src io.Reader, mode, session string) (*Workspace, error) {
	b, err := io.ReadAll(io.LimitReader(src, (16<<20)+1))
	if err != nil {
		return nil, err
	}
	if len(b) > 16<<20 || len(bytes.TrimSpace(b)) == 0 {
		return nil, errors.New("use a nonempty document of at most 16 MiB")
	}
	if session != "" && !validID(session) {
		return nil, errors.New("invalid session name")
	}
	if !json.Valid(b) {
		d := yaml.NewDecoder(bytes.NewReader(b))
		var root yaml.Node
		if e := d.Decode(&root); e != nil {
			return nil, e
		}
		if d.Decode(new(yaml.Node)) != io.EOF {
			return nil, errors.New("expected one YAML document")
		}
		if e := yamlValue(&root, 0); e != nil {
			return nil, e
		}
		var data any
		if e := root.Decode(&data); e != nil {
			return nil, e
		}
		b, err = json.Marshal(data)
		if err != nil {
			return nil, err
		}
	}
	w := Workspace{Mode: mode, Session: session}
	if err = strictObject(b, &w.Document); err != nil {
		return nil, err
	}
	if err = w.prepare(); err != nil {
		return nil, err
	}
	data, err := json.Marshal(w.Document)
	if err != nil || len(data) > 32<<20 {
		return nil, errors.New("expanded document exceeds 32 MiB")
	}
	w.Revision = fmt.Sprintf("%x", sha256.Sum256(data))
	return &w, nil
}
func (w *Workspace) prepare() error {
	if w.Version != 1 || strings.TrimSpace(w.Title) == "" || len(w.Pages) == 0 || len(w.Pages) > 24 || len(w.Actions) > 8 {
		return errors.New("use version 1, title, 1–24 pages and up to 8 actions")
	}
	if len(w.Actions) == 0 {
		w.Actions = []Action{{ID: "save", Label: "Save review"}}
	}
	ids := map[string]bool{}
	add := func(id string) bool {
		if !validID(id) || ids[id] {
			return false
		}
		ids[id] = true
		return true
	}
	for _, a := range w.Actions {
		if !add(a.ID) || a.Label == "" {
			return errors.New("actions need distinct IDs and labels")
		}
	}
	count, total, expanded := 0, 0, 0
	for i := range w.Pages {
		p := &w.Pages[i]
		if !add(p.ID) || p.Title == "" || len(p.Blocks) == 0 {
			return errors.New("each page needs a distinct ID, title and blocks")
		}
		if p.Heading == "" {
			p.Heading = p.Title
		}
		for j := range p.Blocks {
			b := &p.Blocks[j]
			if !add(b.ID) {
				return fmt.Errorf("invalid or duplicate block ID %q", b.ID)
			}
			if b.Widget != "" {
				def, ok := w.Widgets[b.Widget]
				if !ok || def.Widget != "" || def.ID != "" || len(def.Rows) > 0 || b.Kind != "" || len(b.Columns) > 0 {
					return errors.New("use a named, non-nested widget with no ID or rows")
				}
				def.ID = b.ID
				def.Rows = b.Rows
				if b.Title != "" {
					def.Title = b.Title
				}
				if b.Span != 0 {
					def.Span = b.Span
				}
				if b.Hint != "" {
					def.Hint = b.Hint
				}
				if b.Link != "" {
					def.Link = b.Link
					def.Match = b.Match
				}
				*b = def
			}
			count++
			total += len(b.Rows)
			if count > 120 || total > 50000 || len(b.Columns) > 100 || b.Span < 0 || b.Span > 12 {
				return errors.New("limit is 120 blocks, 50000 rows, 100 columns and span 1–12")
			}
			if b.Span == 0 {
				b.Span = 12
			}
			if b.Rows == nil {
				b.Rows = []Row{}
			}
			if b.Columns == nil {
				b.Columns = []Column{}
			}
			blob, _ := json.Marshal(b)
			expanded += len(blob)
			if expanded > 32<<20 {
				return errors.New("expanded blocks exceed 32 MiB")
			}
			if err := b.check(); err != nil {
				return fmt.Errorf("%s: %w", b.ID, err)
			}
		}
	}
	w.Widgets = nil
	for _, p := range w.Pages {
		for _, b := range p.Blocks {
			if b.Link != "" {
				target := w.find(b.Link)
				if target == nil || target.Kind != "table" || b.Match == "" {
					return errors.New("linked block must reference a table and match key")
				}
				cols := make(map[string]bool, len(target.Columns))
				for _, c := range target.Columns {
					cols[c.Key] = true
				}
				if !cols[b.Match] {
					return errors.New("match key missing from linked table")
				}
				if b.Kind == "pivot" {
					if b.Group != "" && (!cols[b.Group] || b.Group == b.Match) {
						return errors.New("pivot group needs a second column from the linked table")
					}
					if b.Aggregate != "count" && !cols[b.Value] {
						return errors.New("pivot value key missing from linked table")
					}
				}
			}
		}
	}
	return nil
}
func (w Workspace) find(id string) *Block {
	for _, p := range w.Pages {
		for i := range p.Blocks {
			if p.Blocks[i].ID == id {
				return &p.Blocks[i]
			}
		}
	}
	return nil
}
func (c Column) accept(v any) bool {
	if c.Edit == "" {
		return false
	}
	return (Field{Name: c.Key, Type: c.Edit, Required: c.Required, Options: c.Options}).accepts(v)
}
func (b *Block) check() error {
	if b.Kind != "pivot" && (b.Value != "" || b.Aggregate != "") {
		return errors.New("value and aggregate require a pivot")
	}
	switch b.Kind {
	case "pivot":
		if len(b.Rows) > 0 || len(b.Columns) > 0 || b.Link == "" || b.Match == "" {
			return errors.New("pivot requires link and match, with no rows or columns")
		}
		if b.Aggregate == "" {
			b.Aggregate = "count"
		}
		switch b.Aggregate {
		case "count":
			if b.Value != "" {
				return errors.New("count uses all rows without a value key")
			}
		case "sum", "avg", "min", "max":
			if b.Value == "" {
				return errors.New("pivot needs a numeric value key")
			}
		default:
			return errors.New("aggregate must be count, sum, avg, min or max")
		}
	case "stats", "bars", "paired", "timeline", "tree", "diff", "calendar", "gallery", "text":
		if len(b.Rows) > 500 {
			return errors.New("use a table for more than 500 items")
		}
	case "trend":
		if len(b.Columns) < 2 || len(b.Columns) > 3 || len(b.Rows) > 240 {
			return errors.New("trend needs a label, one or two series, and up to 240 points")
		}
	case "table", "board", "form":
		if len(b.Columns) == 0 {
			return errors.New("declare columns")
		}
	default:
		return errors.New("unknown block type")
	}
	keys := map[string]bool{}
	for _, c := range b.Columns {
		if c.Key == "" || len(c.Key) > 128 || keys[c.Key] || c.Key == "__proto__" || c.Key == "constructor" || c.Key == "prototype" {
			return errors.New("invalid column key")
		}
		keys[c.Key] = true
		if b.Kind == "form" && c.Edit == "" {
			return errors.New("form needs edit types")
		}
		if c.Edit != "" && b.Kind != "form" && b.Kind != "board" && b.Kind != "table" {
			return errors.New("only forms, tables and boards are editable")
		}
		switch c.Edit {
		case "", "text", "number", "email", "date", "textarea", "checkbox":
			if len(c.Options) > 0 {
				return errors.New("options require select")
			}
		case "select":
			if len(c.Options) == 0 || len(c.Options) > 100 {
				return errors.New("select needs 1–100 options")
			}
			seen := map[string]bool{}
			for _, x := range c.Options {
				if seen[x] || strings.TrimSpace(x) == "" {
					return errors.New("invalid or duplicate option")
				}
				seen[x] = true
			}
		default:
			return errors.New("unknown edit type")
		}
	}
	if b.Kind == "board" {
		valid := false
		for _, c := range b.Columns {
			if c.Key == b.Group && c.Edit == "select" && len(c.Options) <= 8 {
				valid = true
			}
		}
		if !valid {
			return errors.New("board group must be a select with up to 8 lanes")
		}
	}
	if b.Kind == "form" && len(b.Rows) != 0 {
		return errors.New("forms use columns only")
	}
	for _, row := range b.Rows {
		if len(row) == 0 {
			return errors.New("empty row")
		}
		for _, c := range b.Columns {
			if c.Edit != "" && b.Kind != "form" && !c.accept(row[c.Key]) {
				return fmt.Errorf("invalid initial value for %s", c.Key)
			}
		}
		switch b.Kind {
		case "trend":
			for _, c := range b.Columns[1:] {
				if _, ok := row[c.Key].(json.Number); !ok {
					return errors.New("trend values must be numeric")
				}
			}
		case "paired":
			a, ok := row["before"].(json.Number)
			z, ok2 := row["after"].(json.Number)
			if !ok || !ok2 || strings.HasPrefix(a.String(), "-") || strings.HasPrefix(z.String(), "-") {
				return errors.New("use nonnegative before and after values")
			}
		case "bars":
			if _, ok := row["value"].(json.Number); !ok {
				return errors.New("bar values must be numeric")
			}
		case "calendar":
			if _, err := time.Parse(time.DateOnly, fmt.Sprint(row["date"])); err != nil {
				return errors.New("calendar dates use YYYY-MM-DD")
			}
		case "gallery":
			s, _ := row["src"].(string)
			if !strings.HasPrefix(s, "data:image/png;base64,") && !strings.HasPrefix(s, "data:image/jpeg;base64,") && !strings.HasPrefix(s, "data:image/webp;base64,") {
				return errors.New("gallery requires inline PNG, JPEG or WebP data")
			}
		}
	}
	return nil
}
func (w Workspace) HTML() ([]byte, error) {
	b, e := json.Marshal(w)
	if e != nil {
		return nil, e
	}
	return []byte(strings.NewReplacer("/*CSS*/", appStyles, "/*JS*/", appCode, "__DATA__", string(b)).Replace(shell)), nil
}

type ChangeSet struct {
	Revision string            `json:"revision"`
	Action   string            `json:"action"`
	Selected map[string][]*int `json:"selected"`
	Edits    []struct {
		ID     string `json:"id"`
		Index  *int   `json:"index"`
		Values Row    `json:"values"`
	} `json:"edits"`
	Answers map[string]Row `json:"answers"`
}

func (w Workspace) Reply(data []byte) ([]byte, error) {
	var s ChangeSet
	bad := errors.New("check revision, selection, edits and required fields")
	if strictObject(data, &s) != nil || s.Revision != w.Revision || s.Selected == nil || s.Edits == nil || s.Answers == nil {
		return nil, bad
	}
	valid := false
	for _, a := range w.Actions {
		if a.ID == s.Action {
			valid = true
		}
	}
	if !valid {
		return nil, bad
	}
	for id, indices := range s.Selected {
		b := w.find(id)
		if b == nil || b.Kind != "table" && b.Kind != "board" || indices == nil {
			return nil, bad
		}
		seen := map[int]bool{}
		for _, n := range indices {
			if n == nil || *n < 0 || *n >= len(b.Rows) || seen[*n] {
				return nil, bad
			}
			seen[*n] = true
		}
	}
	seen := map[string]bool{}
	for _, ed := range s.Edits {
		b := w.find(ed.ID)
		if b == nil || b.Kind != "table" && b.Kind != "board" || ed.Index == nil || *ed.Index < 0 || *ed.Index >= len(b.Rows) || len(ed.Values) == 0 {
			return nil, bad
		}
		key := fmt.Sprintf("%s:%d", ed.ID, *ed.Index)
		if seen[key] {
			return nil, bad
		}
		seen[key] = true
		n := 0
		for _, c := range b.Columns {
			if v, ok := ed.Values[c.Key]; ok {
				if !c.accept(v) {
					return nil, bad
				}
				n++
			}
		}
		if n != len(ed.Values) {
			return nil, bad
		}
	}
	forms := 0
	for _, p := range w.Pages {
		for _, b := range p.Blocks {
			if b.Kind != "form" {
				continue
			}
			forms++
			values := s.Answers[b.ID]
			if len(values) != len(b.Columns) {
				return nil, bad
			}
			for _, c := range b.Columns {
				if !c.accept(values[c.Key]) {
					return nil, bad
				}
			}
		}
	}
	if len(s.Answers) != forms {
		return nil, bad
	}
	return json.Marshal(s)
}
