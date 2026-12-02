package board

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	"gopkg.in/yaml.v3"
)

// cardSpan is where one card is written in a board's text: the bytes [start, end) are the card's own (its key line and
// the lines of its value in a block map, `key: value` in a flow map); nothing outside them belongs to it.
type cardSpan struct {
	src        *source
	doc        *yaml.Node
	nodes      *yaml.Node
	idx        int    // index of the card's key in nodes.Content
	start, end int    // the card's bytes
	indent     string // the indent of the card's key in a block map
	flow       bool   // nodes: is a flow map
}

// Card returns one card as it is written in the board: `id: value`, with the value's own lines, comments and
// quoting, dedented to the left margin.
func Card(text, id string) (string, error) {
	sp, err := findCard(text, id)
	if err != nil {
		return "", err
	}

	out := sp.src.text[sp.start:sp.end]
	if sp.flow {
		return out + "\n", nil
	}

	lines := strings.SplitAfter(out, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimPrefix(l, sp.indent)
	}

	out = strings.ReplaceAll(strings.Join(lines, ""), "\r\n", "\n")
	if !strings.HasSuffix(out, "\n") {
		out += "\n"
	}

	return out, nil
}

// ReplaceCard puts card (YAML holding one key, the card's id, as Card prints it) in place of the card id. Every byte
// outside the card's span stays as it was; the result is checked to read as the old board with only that card
// changed. The card's id cannot change. It does not validate the board as a whole: the caller does that.
func ReplaceCard(text, id, card string) (string, error) {
	sp, err := findCard(text, id)
	if err != nil {
		return "", err
	}

	key, val := sp.nodes.Content[sp.idx], sp.nodes.Content[sp.idx+1]
	oldID := cardID(key.Value, val)

	newKey, newVal, err := parseCard(card)
	if err != nil {
		return "", err
	}

	switch {
	case newKey.Value != key.Value:
		return "", fmt.Errorf("the card YAML is %s:, not %s: (a card keeps its id)", newKey.Value, key.Value)
	case cardID(newKey.Value, newVal) != oldID:
		return "", fmt.Errorf("the card YAML changes the id of %s to %s (a card keeps its id)", oldID,
			cardID(newKey.Value, newVal))
	}

	var repl string

	if sp.flow {
		v, err := flowText(newVal)
		if err != nil {
			return "", err
		}

		_, kend, err := sp.src.scalarSpan(key)
		if err != nil {
			return "", errCardLayout
		}

		repl = sp.src.text[sp.start:kend] + ": " + v
	} else {
		repl = blockText(card, sp.indent, sp.src.nl, keeps(newVal))
		if !strings.HasSuffix(sp.src.text[sp.start:sp.end], "\n") {
			repl = strings.TrimSuffix(repl, sp.src.nl)
		}
	}

	out := text[:sp.start] + repl + text[sp.end:]

	// the old document with the new card in its place is what the new text must read as
	sp.nodes.Content[sp.idx+1] = newVal
	if err := sameExceptCard(out, sp.doc); err != nil {
		return "", err
	}

	return out, nil
}

var errCardLayout = errors.New("this card is written in a way kreida card cannot cut out; use kreida set")

// findCard locates the card that goes by id (see cardID) under a top-level `nodes:` map.
func findCard(text, id string) (cardSpan, error) {
	doc, err := parseYAML(text)
	if err != nil {
		return cardSpan{}, err
	}

	root := rootOf(doc)
	ni := findKey(root, "nodes")

	if ni < 0 || isNull(root.Content[ni+1]) {
		return cardSpan{}, fmt.Errorf("no card %s: the board has no nodes", id)
	}

	nodes := root.Content[ni+1]
	if nodes.Kind != yaml.MappingNode {
		return cardSpan{}, errors.New("nodes: is not a map (id: card) in this board; use kreida set")
	}

	idx := -1

	for i := 0; i+1 < len(nodes.Content); i += 2 {
		if cardID(nodes.Content[i].Value, nodes.Content[i+1]) != id {
			continue
		}

		if idx >= 0 {
			return cardSpan{}, fmt.Errorf("two cards go by id %s on this board; use kreida set", id)
		}

		idx = i
	}

	if idx < 0 {
		return cardSpan{}, fmt.Errorf("no card %s on this board", id)
	}

	src, err := newSource(text)
	if err != nil {
		return cardSpan{}, errCardLayout
	}

	sp := cardSpan{src: src, doc: doc, nodes: nodes, idx: idx, flow: nodes.Style&yaml.FlowStyle != 0}
	key, val := nodes.Content[idx], nodes.Content[idx+1]

	keyStart, ok := src.at(key)
	if !ok || key.Kind != yaml.ScalarNode {
		return cardSpan{}, errCardLayout
	}

	if sp.flow {
		end, err := src.nodeEnd(val)
		if err != nil || end < keyStart {
			return cardSpan{}, errCardLayout
		}

		sp.start, sp.end = keyStart, end

		return sp, nil
	}

	lineStart := src.lines[key.Line-1]
	if strings.Trim(text[lineStart:keyStart], " ") != "" {
		return cardSpan{}, errCardLayout
	}

	sp.start, sp.indent = lineStart, text[lineStart:keyStart]
	sp.end = blockCardEnd(src, root, ni, nodes, idx, len(sp.indent))

	return sp, nil
}

// blockCardEnd is where a card in a block map stops: the line of the next key (the next card, else the key after
// nodes:, else a document marker or the end of the text), less the blank and comment lines just before it that are
// indented no deeper than the card's key, since those cannot belong to its value. Blank lines that a keep-chomping
// block scalar (`|+`, `>+`) ends with are its own, so they stay with the card.
func blockCardEnd(src *source, root *yaml.Node, ni int, nodes *yaml.Node, idx, indent int) int {
	t := src.text
	end := len(t)

	switch {
	case idx+2 < len(nodes.Content):
		end = src.lines[nodes.Content[idx+2].Line-1]
	case ni+2 < len(root.Content):
		end = src.lines[root.Content[ni+2].Line-1]
	}

	first := src.lines[nodes.Content[idx].Line-1]
	if nl := strings.IndexByte(t[first:], '\n'); nl >= 0 {
		first += nl + 1
	} else {
		first = len(t)
	}

	// `...` or `---` at the left margin ends the document; it is never part of a card
	for ls := first; ls < end; {
		le := strings.IndexByte(t[ls:end], '\n')
		if le < 0 {
			le = end - ls
		}

		if docMarker(strings.TrimRight(t[ls:ls+le], "\r\n")) {
			end = ls

			break
		}

		ls += le + 1
	}

	for end > first {
		ls := strings.LastIndexByte(t[:end-1], '\n') + 1
		line := strings.TrimRight(t[ls:end], "\r\n")
		body := strings.TrimLeft(line, " ")

		if body != "" && (!strings.HasPrefix(body, "#") || len(line)-len(body) > indent) {
			break
		}

		end = ls
	}

	if keeps(nodes.Content[idx+1]) {
		for end < len(t) {
			le := strings.IndexByte(t[end:], '\n')
			if le < 0 || strings.TrimSpace(t[end:end+le]) != "" {
				break
			}

			end += le + 1
		}
	}

	return end
}

// docMarker reports a document start or end line.
func docMarker(line string) bool {
	for _, m := range []string{"...", "---"} {
		if rest, ok := strings.CutPrefix(line, m); ok && (rest == "" || rest[0] == ' ' || rest[0] == '\t') {
			return true
		}
	}

	return false
}

// keeps reports whether a value ends with a block scalar that keeps its trailing blank lines (`|+`, `>+`): its last
// line break is followed by more.
func keeps(n *yaml.Node) bool {
	for n != nil && (n.Kind == yaml.MappingNode || n.Kind == yaml.SequenceNode) && len(n.Content) > 0 {
		n = n.Content[len(n.Content)-1]
	}

	return n != nil && n.Kind == yaml.ScalarNode && n.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 &&
		strings.HasSuffix(n.Value, "\n\n")
}

// cardID is the id a card goes by, as the board reads it (buildNode): a map card's own `id:` unless that is null or
// empty, else its key.
func cardID(key string, val *yaml.Node) string {
	if val = deref(val); val != nil && val.Kind == yaml.MappingNode {
		if v := get(val, "id"); !isNull(v) && v.Kind == yaml.ScalarNode && v.Value != "" {
			return v.Value
		}
	}

	return key
}

// parseCard reads YAML holding exactly one key and its card.
func parseCard(card string) (*yaml.Node, *yaml.Node, error) {
	if strings.TrimSpace(card) == "" {
		return nil, nil, errors.New("no card YAML on stdin")
	}

	doc, err := parseYAML(card)
	if err != nil {
		return nil, nil, fmt.Errorf("card YAML: %w", err)
	}

	m := rootOf(doc)
	if m == nil || m.Kind != yaml.MappingNode || len(m.Content) != 2 || m.Content[0].Kind != yaml.ScalarNode {
		return nil, nil, errors.New("card YAML must be one key, the card's id, with the card under it (as kreida card prints it)")
	}

	return m.Content[0], m.Content[1], nil
}

// blockText indents the card's own text to sit in a block map at indent, with the board's line breaks. Trailing blank
// lines are dropped unless the card ends with a block scalar that keeps them (keep).
func blockText(card, indent, nl string, keep bool) string {
	card = strings.ReplaceAll(strings.TrimPrefix(card, utf8BOM), "\r\n", "\n")
	lines := strings.Split(strings.TrimSuffix(card, "\n"), "\n")

	if len(lines) > 0 && docMarker(lines[0]) {
		lines = lines[1:]
	}

	if n := len(lines); n > 0 && docMarker(lines[n-1]) {
		lines = lines[:n-1]
	}

	for !keep && len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}

	// the margin is the indent of the card's key, the first line that is neither blank nor a comment
	margin := 0

	for _, l := range lines {
		if b := strings.TrimLeft(l, " "); b != "" && !strings.HasPrefix(b, "#") {
			margin = len(l) - len(b)

			break
		}
	}

	var b strings.Builder

	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			b.WriteString(nl)

			continue
		}

		cut := min(margin, len(l)-len(strings.TrimLeft(l, " ")))
		b.WriteString(indent + l[cut:] + nl)
	}

	return b.String()
}

// flowText writes a card's value for a flow map, on one line; comments are dropped.
func flowText(n *yaml.Node) (string, error) {
	switch n.Kind {
	case yaml.ScalarNode:
		if n.ShortTag() != "!!str" && n.Style&(yaml.SingleQuotedStyle|yaml.DoubleQuotedStyle|yaml.TaggedStyle) == 0 {
			return n.Value, nil // a number, a boolean, a null: as written
		}

		return formatScalar(n.Value, 0, true), nil
	case yaml.MappingNode, yaml.SequenceNode:
		open, closing := "{", "}"
		if n.Kind == yaml.SequenceNode {
			open, closing = "[", "]"
		}

		var items []string

		for i := 0; i < len(n.Content); i++ {
			v, err := flowText(n.Content[i])
			if err != nil {
				return "", err
			}

			if n.Kind == yaml.MappingNode {
				i++

				w, err := flowText(n.Content[i])
				if err != nil {
					return "", err
				}

				v += ": " + w
			}

			items = append(items, v)
		}

		if len(items) == 0 {
			return open + closing, nil
		}

		return open + " " + strings.Join(items, ", ") + " " + closing, nil
	}

	return "", errors.New("card YAML: anchors and aliases cannot go into a flow map; use kreida set")
}

// sameExceptCard checks that text reads as want: the same keys in the same order everywhere, the same values.
func sameExceptCard(text string, want *yaml.Node) error {
	doc, err := parseYAML(text)
	if err != nil {
		return fmt.Errorf("the board with this card does not read: %w", err)
	}

	got, err := decode(doc)
	if err != nil {
		return fmt.Errorf("the board with this card does not read: %w", err)
	}

	exp, err := decode(want)
	if err != nil {
		return fmt.Errorf("card YAML: %w", err)
	}

	if !reflect.DeepEqual(got, exp) || !reflect.DeepEqual(keyOrder(rootOf(doc)), keyOrder(rootOf(want))) {
		return errors.New("the card YAML would change more than this card (check its indentation and anchors)")
	}

	return nil
}

// keyOrder lists the keys of every map in document order, so a reordering shows.
func keyOrder(n *yaml.Node) []string {
	if n == nil {
		return nil
	}

	var out []string

	if n.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(n.Content); i += 2 {
			out = append(out, n.Content[i].Value)
		}
	}

	for _, c := range n.Content {
		out = append(out, keyOrder(c)...)
	}

	return out
}
