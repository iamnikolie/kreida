package cmd

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	dv "github.com/iamnikolie/kreida/internal/views"
)

// Bindings are read once from an explicitly trusted file. Neither HTML nor the
// watched workspace can define a process, change its argv or supply a URL.
type sourceSpec struct {
	Block   string   `json:"block"`
	File    string   `json:"file"`
	URL     string   `json:"url"`
	Command []string `json:"command"`
	Field   string   `json:"field"`
}
type actionSpec struct {
	ID      string   `json:"id"`
	Command []string `json:"command"`
	Target  string   `json:"target"`
	Confirm string   `json:"confirm"`
}
type appBindings struct {
	Version int          `json:"version"`
	Sources []sourceSpec `json:"sources"`
	Actions []actionSpec `json:"actions"`
	dir     string
	outputs map[string][]dv.Row
	serial  uint64
}

func readBounded(r io.Reader, limit int64) ([]byte, error) {
	b, e := io.ReadAll(io.LimitReader(r, limit+1))
	if e != nil || int64(len(b)) > limit {
		return nil, errors.New("source unavailable or too large")
	}
	return b, nil
}
func readRegular(name string, limit int64) ([]byte, error) {
	st, err := os.Stat(name)
	if err != nil || !st.Mode().IsRegular() {
		return nil, errors.New("expected a readable regular file")
	}
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readBounded(f, limit)
}

func loadBindings(file string, commands, watch bool) (*appBindings, error) {
	if file == "" {
		if commands {
			return nil, errors.New("--enable-commands requires an explicit --bindings file")
		}
		return nil, nil
	}
	b, e := readRegular(file, 256<<10)
	if e != nil {
		return nil, e
	}
	m := &appBindings{dir: filepath.Dir(file), outputs: map[string][]dv.Row{}}
	if e = dv.DecodeJSON(b, m); e != nil {
		return nil, fmt.Errorf("invalid bindings: %w", e)
	}
	if m.Version != 1 || len(m.Sources)+len(m.Actions) == 0 || len(m.Sources) > 16 || len(m.Actions) > 8 {
		return nil, errors.New("bindings require version 1 and up to 16 sources and 8 actions")
	}
	seen := map[string]bool{}
	for i, s := range m.Sources {
		count := 0
		if s.File != "" {
			count++
			if !filepath.IsAbs(s.File) {
				m.Sources[i].File = filepath.Join(m.dir, s.File)
			}
		}
		if s.URL != "" {
			count++
			u, err := url.Parse(s.URL)
			if err != nil || u.User != nil || u.Hostname() == "" || u.Fragment != "" || !(u.Scheme == "https" || u.Scheme == "http" && net.ParseIP(u.Hostname()).IsLoopback()) {
				return nil, errors.New("use HTTPS or a literal HTTP loopback address without credentials or fragment")
			}
		}
		if len(s.Command) > 0 {
			count++
			if !commands || s.Command[0] == "" {
				return nil, errors.New("review the source command and opt in with --enable-commands")
			}
		}
		if count != 1 || s.Block == "" || seen[s.Block] {
			return nil, errors.New("supply one source per named block")
		}
		seen[s.Block] = true
	}
	actions := map[string]bool{}
	for _, a := range m.Actions {
		if !commands || !watch || a.ID == "" || a.Target == "" || actions[a.ID] || seen[a.Target] || len(a.Command) == 0 || a.Command[0] == "" || strings.TrimSpace(a.Confirm) == "" {
			return nil, errors.New("actions require --watch --enable-commands, distinct IDs, command, confirmation and a target separate from sources")
		}
		actions[a.ID] = true
	}
	return m, nil
}

type limitedBuffer struct {
	buf    bytes.Buffer
	cancel context.CancelFunc
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.buf.Len()+len(p) > 4<<20 {
		b.cancel()
		return 0, errors.New("output limit exceeded")
	}
	return b.buf.Write(p)
}

func (m *appBindings) run(ctx context.Context, argv []string, input []byte) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, argv[0], argv[1:]...)
	if strings.ContainsRune(argv[0], os.PathSeparator) && !filepath.IsAbs(argv[0]) {
		c.Path = argv[0]
	}
	c.Dir = m.dir
	prepareBoundCommand(c)
	c.WaitDelay = 500 * time.Millisecond
	c.Stdin = bytes.NewReader(input)
	out := &limitedBuffer{cancel: cancel}
	c.Stdout = out
	if err := c.Run(); err != nil || ctx.Err() != nil {
		return nil, errors.New("bound command failed, timed out or exceeded 4 MiB")
	}
	return out.buf.Bytes(), nil
}

func (m *appBindings) fetch(ctx context.Context, s sourceSpec) ([]byte, error) {
	if s.File != "" {
		return readRegular(s.File, 4<<20)
	}
	if s.URL == "" {
		return m.run(ctx, s.Command, nil)
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, s.URL, nil)
	if e != nil {
		return nil, errors.New("invalid request")
	}
	req.Header.Set("Accept", "application/json")
	client := http.Client{Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	rsp, e := client.Do(req)
	if e != nil {
		return nil, errors.New("source request failed")
	}
	defer rsp.Body.Close()
	if rsp.StatusCode != 200 {
		return nil, fmt.Errorf("source returned HTTP %d", rsp.StatusCode)
	}
	return readBounded(rsp.Body, 4<<20)
}

func sourceRows(raw []byte, field string) ([]dv.Row, error) {
	if field != "" {
		var fields map[string]json.RawMessage
		if dv.DecodeJSON(raw, &fields) != nil || fields[field] == nil {
			return nil, errors.New("missing or invalid source field")
		}
		raw = fields[field]
	}
	var rows []dv.Row
	if dv.DecodeJSON(raw, &rows) != nil || rows == nil || len(rows) > 50000 {
		return nil, errors.New("expected a JSON array of up to 50000 row objects")
	}
	return rows, nil
}

func bindBlock(doc *dv.Document, name string) (*dv.Block, error) {
	for _, p := range doc.Pages {
		for i := range p.Blocks {
			b := &p.Blocks[i]
			if b.ID == name && b.Kind != "form" && b.Kind != "pivot" {
				return b, nil
			}
		}
	}
	return nil, fmt.Errorf("unknown or non-data block %q", name)
}

func (m *appBindings) attach(ctx context.Context, w *dv.Workspace) (*dv.Workspace, error) {
	if m == nil {
		return w, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	for _, a := range m.Actions {
		if _, e := bindBlock(&w.Document, a.Target); e != nil {
			return nil, e
		}
		found := false
		for i := range w.Actions {
			if w.Actions[i].ID == a.ID {
				w.Actions[i].Confirm = a.Confirm
				found = true
			}
		}
		if !found {
			return nil, fmt.Errorf("action %q missing from workspace", a.ID)
		}
	}
	budget := 16 << 20
	snapshots := map[string][]byte{}
	for _, s := range m.Sources {
		b, e := bindBlock(&w.Document, s.Block)
		if e != nil {
			return nil, e
		}
		key, _ := json.Marshal([]any{s.File, s.URL, s.Command})
		data, ok := snapshots[string(key)]
		if !ok {
			data, e = m.fetch(ctx, s)
			snapshots[string(key)] = data
		}
		if e != nil {
			return nil, fmt.Errorf("%s: %w", s.Block, e)
		}
		budget -= len(data)
		if budget < 0 {
			return nil, errors.New("sources exceed 16 MiB")
		}
		b.Rows, e = sourceRows(data, s.Field)
		if e != nil {
			return nil, fmt.Errorf("%s: %w", s.Block, e)
		}
	}
	for name, rows := range m.outputs {
		b, e := bindBlock(&w.Document, name)
		if e != nil {
			return nil, e
		}
		b.Rows = rows
	}
	checked, e := recheckWorkspace(w)
	if e == nil && len(m.Actions) > 0 {
		// Rotate even when a command returns the same rows twice.
		checked.Revision = fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%s:%d", checked.Revision, m.serial))))
	}
	return checked, e
}
func recheckWorkspace(w *dv.Workspace) (*dv.Workspace, error) {
	raw, e := json.Marshal(w.Document)
	if e != nil {
		return nil, e
	}
	return dv.ParseWorkspace(bytes.NewReader(raw), w.Mode, w.Session)
}
func (m *appBindings) dispatch(ctx context.Context, w *dv.Workspace, reply []byte) error {
	if m == nil || len(m.Actions) == 0 {
		return nil
	}
	var envelope struct {
		Action string `json:"action"`
	}
	if e := json.Unmarshal(reply, &envelope); e != nil {
		return e
	}
	for _, a := range m.Actions {
		if a.ID != envelope.Action {
			continue
		}
		m.serial++
		data, e := m.run(ctx, a.Command, reply)
		if e != nil {
			return e
		}
		rows, e := sourceRows(data, "")
		if e != nil {
			return e
		}
		b, e := bindBlock(&w.Document, a.Target)
		if e != nil {
			return e
		}
		previous := b.Rows
		b.Rows = rows
		_, e = recheckWorkspace(w)
		b.Rows = previous
		if e != nil {
			return e
		}
		m.outputs[a.Target] = rows
		return nil
	}
	return nil
}
