package board

import (
	"fmt"
	"strings"
)

// Warnings are things a board does that its author may not expect; the board is still drawn. Each is one line.
func Warnings(b *Board) []string {
	var out []string
	if w := flattened(b); w != "" {
		out = append(out, w)
	}

	return out
}

// flattened warns when an edge across groups makes the page lay the whole board out in one direction while some group
// asks for another (web/src/entities/board/lib/layout.ts: INCLUDE_CHILDREN ignores a group's own direction).
func flattened(b *Board) string {
	if b.Layout != "auto" {
		return ""
	}

	groups := map[string]Group{}
	for _, g := range b.Groups {
		groups[g.ID] = g
	}

	band := func(id string) bool {
		for g, ok := groups[id]; ok; g, ok = groups[deref0(g.Parent)] {
			if g.Band != "" {
				return true
			}
		}

		return false
	}
	parentOf := func(id string) string {
		if g, ok := groups[id]; ok {
			if _, ok := groups[deref0(g.Parent)]; ok {
				return *g.Parent
			}

			return ""
		}

		for _, n := range b.Nodes {
			if n.ID == id {
				if _, ok := groups[deref0(n.Group)]; ok {
					return *n.Group
				}
			}
		}

		return ""
	}

	var cross *Edge

	for i, e := range b.Edges {
		if e.Hidden || band(parentOf(e.From)) || band(parentOf(e.To)) || band(e.From) || band(e.To) {
			continue
		}

		if parentOf(e.From) != parentOf(e.To) {
			cross = &b.Edges[i]

			break
		}
	}

	if cross == nil {
		return ""
	}

	var ignored []string

	for _, g := range b.Groups {
		if g.Direction != nil && *g.Direction != b.Direction && g.Band == "" {
			ignored = append(ignored, g.ID)
		}
	}

	if len(ignored) == 0 {
		return ""
	}

	return fmt.Sprintf("edge %s -> %s crosses groups, so the whole board flows %s and the direction of %s is ignored"+
		" (draw stages side by side with layout: columns, or link the groups themselves)",
		cross.From, cross.To, b.Direction, strings.Join(ignored, ", "))
}

func deref0(s *string) string {
	if s == nil {
		return ""
	}

	return *s
}
