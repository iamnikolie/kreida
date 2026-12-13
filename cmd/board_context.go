package cmd

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"strings"

	"github.com/iamnikolie/kreida/internal/board"
	"github.com/iamnikolie/kreida/internal/boardlock"
)

type boardInfo struct {
	Name     string `json:"name"`
	Title    string `json:"title"`
	Valid    bool   `json:"valid"`
	Revision string `json:"revision,omitempty"`
	Layout   string `json:"layout,omitempty"`
	Cards    int    `json:"cards"`
	Edges    int    `json:"edges"`
	Steps    int    `json:"steps"`
}

func boardRevision(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

func describeBoard(name string, data []byte, b *board.Board) boardInfo {
	info := boardInfo{Name: name, Title: "(invalid)"}
	if data != nil {
		info.Revision = boardRevision(data)
	}
	if b != nil {
		info.Title, info.Valid, info.Layout = b.Title, true, b.Layout
		info.Cards, info.Edges, info.Steps = len(b.Nodes), len(b.Edges), len(b.Steps)
	}
	return info
}

type cardInfo struct {
	ID    string  `json:"id"`
	Title string  `json:"title"`
	Group *string `json:"group,omitempty"`
	Kind  string  `json:"kind,omitempty"`
	Text  string  `json:"text,omitempty"`
}

type boardSlice struct {
	boardInfo
	Focus string       `json:"focus,omitempty"`
	Nodes []cardInfo   `json:"nodes"`
	Links []board.Edge `json:"links,omitempty"`
}

// Only expose body text for the requested card. Live sources stay out of summaries.
func writeSlice(out io.Writer, name string, data []byte, focus string, depth int) error {
	b, err := board.Parse(string(data))
	if err != nil {
		return fmt.Errorf("invalid board: %w", err)
	}
	result := boardSlice{boardInfo: describeBoard(name, data, b), Focus: focus, Nodes: []cardInfo{}}
	if depth < 0 || depth > 5 {
		return errors.New("use a depth from 0 to 5")
	}
	include := map[string]bool{}
	if focus != "" {
		for _, n := range b.Nodes {
			if n.ID == focus {
				include[focus] = true
				break
			}
		}
		if !include[focus] {
			return fmt.Errorf("unknown card %q", focus)
		}
		for i := 0; i < depth; i++ {
			next := map[string]bool{}
			for _, e := range b.Edges {
				if include[e.From] {
					next[e.To] = true
				}
				if include[e.To] {
					next[e.From] = true
				}
			}
			for id := range next {
				include[id] = true
			}
		}
		for _, e := range b.Edges {
			if include[e.From] && include[e.To] {
				result.Links = append(result.Links, e)
			}
		}
	}
	for _, n := range b.Nodes {
		if focus != "" && !include[n.ID] {
			continue
		}
		item := cardInfo{ID: n.ID, Title: n.Title, Group: n.Group, Kind: n.Kind}
		if focus != "" && n.ID == focus {
			item.Text = n.Text
		}
		result.Nodes = append(result.Nodes, item)
	}
	return json.NewEncoder(out).Encode(result)
}

type replacementPreview struct {
	boardInfo
	Previous string   `json:"previous,omitempty"`
	Changed  bool     `json:"changed"`
	Added    []string `json:"added,omitempty"`
	Removed  []string `json:"removed,omitempty"`
	Updated  []string `json:"updated,omitempty"`
}

func cardVersions(b *board.Board) map[string]board.Node {
	result := map[string]board.Node{}
	if b != nil {
		for _, n := range b.Nodes {
			result[n.ID] = n
		}
	}
	return result
}

// The revision check and save share the same lock as ordinary board writes.
// An external editor that does not take this lock can still race a write.
func (rt session) setChecked(out io.Writer, name, text, expected string, preview bool) error {
	f, err := rt.boardFile(name)
	if err != nil {
		return err
	}
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	next, err := board.Parse(text)
	if err != nil {
		return fmt.Errorf("invalid board: %w", err)
	}
	unlock, err := boardlock.Lock(rt.paths.Home, name)
	if err != nil {
		return err
	}
	defer unlock()
	previous, err := os.ReadFile(f)
	var rev string
	if err == nil {
		rev = boardRevision(previous)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if expected != "" && expected != rev {
		return fmt.Errorf("board %s revision mismatch, read it again before saving", name)
	}
	if !preview {
		return rt.saveLocked(name, text)
	}
	info := describeBoard(name, []byte(text), next)
	v := replacementPreview{boardInfo: info, Previous: rev, Changed: rev != info.Revision}
	var old *board.Board
	if rev != "" {
		old, err = board.Parse(string(previous))
		if err != nil {
			// A malformed previous board can be repaired, but has no reliable card diff.
			return json.NewEncoder(out).Encode(v)
		}
	}
	before, after := cardVersions(old), cardVersions(next)
	for _, n := range next.Nodes {
		if prior, ok := before[n.ID]; !ok {
			v.Added = append(v.Added, n.ID)
		} else if !reflect.DeepEqual(prior, n) {
			v.Updated = append(v.Updated, n.ID)
		}
	}
	if old != nil {
		for _, n := range old.Nodes {
			if _, ok := after[n.ID]; !ok {
				v.Removed = append(v.Removed, n.ID)
			}
		}
	}
	return json.NewEncoder(out).Encode(v)
}
