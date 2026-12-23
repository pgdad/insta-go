package insta

// AddLineColumn fills in the Line and Column of all positions in tree, which
// is modified. The text must be the one that the tree was parsed from. Nodes
// without position information (see [Node.Span]) are left alone.
//
// A line ends with LF, CRLF or a lone CR. Lines and columns start at 1, and
// columns count characters.
func AddLineColumn(tree *Node, text string) {
	AddLineColumnFrom(tree, text, 1, 1)
}

// AddLineColumnFrom is like [AddLineColumn] for a text that is a part of a
// larger document, in which it begins at the given line and column. Offsets
// remain relative to text.
func AddLineColumnFrom(tree *Node, text string, line, column int) {
	origin := Position{Line: line, Column: column}
	c := cursor{text: text, origin: origin, pos: origin}
	c.annotate(tree)
}

// A cursor converts offsets to positions. It does so efficiently if the offsets
// are mostly increasing, as they are when visiting a tree in order.
type cursor struct {
	text        string
	origin, pos Position
}

func (c *cursor) annotate(n *Node) {
	if n == nil {
		return
	}
	if n.spanned {
		n.Start = c.at(n.Start.Offset)
	}
	for _, child := range n.Children {
		if child, ok := child.(*Node); ok {
			c.annotate(child)
		}
	}
	if n.spanned {
		n.End = c.at(n.End.Offset)
	}
}

func (c *cursor) at(offset int) Position {
	if offset < c.pos.Offset {
		c.pos = c.origin
	}
	// If the cursor is between CR and LF, the CR was counted as the end of
	// the line, so the LF must not be counted again.
	if i := c.pos.Offset; 0 < i && i < offset && c.text[i-1:i+1] == "\r\n" {
		c.pos.Offset++
	}
	c.pos = c.pos.advance(c.text[c.pos.Offset:offset])
	return c.pos
}
