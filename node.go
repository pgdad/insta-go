package insta

import (
	"fmt"
	"iter"
	"slices"
	"strings"
)

// FailureTag is the tag of the node that holds unparsable text in the trees
// produced with the [Total] option.
const FailureTag = "instaparse/failure"

// A Position is a place in the parsed text.
type Position struct {
	Offset int // byte offset, starting at 0

	// Line and Column start at 1, and Column counts characters, not bytes.
	// In a tree both are 0 until [AddLineColumn] fills them in.
	Line, Column int
}

// A Node is a node of a parse tree.
type Node struct {
	// Tag is the name of the rule that produced the node. It is empty at
	// the root of the tree if the start rule hides its tag.
	Tag string

	// Children holds the node's content. In a tree returned by a parser
	// each child is either a string or a *Node. After [Transform] there
	// may be values of any type.
	Children []any

	// Start and End delimit the text that the node covers. Start is
	// inclusive and End is exclusive.
	Start, End Position

	format  OutputFormat
	spanned bool // whether Start and End are meaningful
}

// NewNode returns a node without position information.
func NewNode(tag string, children ...any) *Node {
	return &Node{Tag: tag, Children: children}
}

// Span returns the byte offsets of the text covered by n, such that n covers
// text[start:end]. For a node that was not created by a parser ok is false.
func (n *Node) Span() (start, end int, ok bool) {
	return n.Start.Offset, n.End.Offset, n.spanned
}

// Text returns the concatenation of all strings in the tree below n. Content
// hidden by the grammar is not included; to get the original text, slice the
// input using [Node.Span].
func (n *Node) Text() string {
	var b strings.Builder
	n.writeText(&b)
	return b.String()
}

func (n *Node) writeText(b *strings.Builder) {
	for _, c := range n.Children {
		switch c := c.(type) {
		case string:
			b.WriteString(c)
		case *Node:
			c.writeText(b)
		}
	}
}

// Nodes returns an iterator over the direct children of n that are nodes.
func (n *Node) Nodes() iter.Seq[*Node] {
	return func(yield func(*Node) bool) {
		for _, c := range n.Children {
			if c, ok := c.(*Node); ok && !yield(c) {
				return
			}
		}
	}
}

// All returns an iterator over n and all nodes below it, parents before
// children and otherwise from left to right.
func (n *Node) All() iter.Seq[*Node] {
	return func(yield func(*Node) bool) { n.walk(yield) }
}

func (n *Node) walk(yield func(*Node) bool) bool {
	if !yield(n) {
		return false
	}
	for c := range n.Nodes() {
		if !c.walk(yield) {
			return false
		}
	}
	return true
}

// Child returns the first direct child node with the given tag, or nil.
func (n *Node) Child(tag string) *Node {
	for c := range n.Nodes() {
		if c.Tag == tag {
			return c
		}
	}
	return nil
}

// Equal reports whether two trees have the same tags and content. Positions
// and output formats are ignored. Children that are neither strings nor nodes
// are compared with ==, and must be comparable.
func (n *Node) Equal(m *Node) bool {
	if n == nil || m == nil {
		return n == m
	}
	return n.Tag == m.Tag && slices.EqualFunc(n.Children, m.Children, func(a, b any) bool {
		if a, ok := a.(*Node); ok {
			b, ok := b.(*Node)
			return ok && a.Equal(b)
		}
		return a == b
	})
}

// String formats the tree on one line, in the output format chosen with
// [WithOutputFormat].
func (n *Node) String() string {
	return n.Format(n.formatOf())
}

func (n *Node) formatOf() OutputFormat {
	if n == nil {
		return Hiccup
	}
	return n.format
}

// Format formats the tree on one line in the given output format.
func (n *Node) Format(f OutputFormat) string {
	var b strings.Builder
	n.write(&b, f)
	return b.String()
}

func (n *Node) write(b *strings.Builder, f OutputFormat) {
	if n == nil {
		b.WriteString("nil")
		return
	}
	closing := ")"
	sep := ""
	switch {
	case n.Tag == "":
		b.WriteString("(")
	case f == Enlive:
		b.WriteString("{:tag :" + n.Tag + ", :content ")
		if len(n.Children) == 0 {
			b.WriteString("nil}")
			return
		}
		b.WriteString("(")
		closing = ")}"
	default:
		b.WriteString("[:" + n.Tag)
		closing = "]"
		sep = " "
	}
	for _, c := range n.Children {
		b.WriteString(sep)
		sep = " "
		switch c := c.(type) {
		case string:
			b.WriteString(quote(c))
		case *Node:
			c.write(b, f)
		default:
			fmt.Fprint(b, c)
		}
	}
	b.WriteString(closing)
}
