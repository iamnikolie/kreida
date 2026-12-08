package board

import "slices"

// WithoutLiveSources returns a copy of the board in which no live card says which command or URL feeds it: the shape
// of every board that leaves this machine (a share link, an export, a cloud upload). Values still show; the source
// stays here. The board it is called on is left as it was.
func (b *Board) WithoutLiveSources() *Board {
	out := *b
	out.Nodes = slices.Clone(b.Nodes)

	for i := range out.Nodes {
		if l := out.Nodes[i].Live; l != nil {
			c := *l
			c.Source = ""
			out.Nodes[i].Live = &c
		}
	}

	return &out
}
