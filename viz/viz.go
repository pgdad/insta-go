// Package viz draws parse trees with Graphviz (https://graphviz.org).
package viz

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	insta "github.com/pgdad/insta-go"
)

// rootTag is the label of the root of a tree that has no root tag.
const rootTag = "hidden-root-tag"

// DOT returns a drawing of the tree as Graphviz source code.
//
// Each node of the tree is labelled with its tag and, on a second line, the
// span of text it covers, if known. Strings are shown in quotes, and other
// values as formatted by package fmt. The root of a tree without a root tag is
// labelled hidden-root-tag. A nil tree yields an empty graph.
func DOT(tree *insta.Node) string {
	var g graph
	// Without ordering=out, Graphviz may rearrange the children of a node.
	g.b.WriteString("digraph {\n\tgraph [ordering=out];\n")
	if tree != nil {
		g.node(tree)
	}
	g.b.WriteString("}\n")
	return g.b.String()
}

// WriteDOT writes the result of [DOT] to w.
func WriteDOT(w io.Writer, tree *insta.Node) error {
	_, err := io.WriteString(w, DOT(tree))
	return err
}

// Render draws the tree to a file, using the program dot, which is part of
// Graphviz and must be installed. The extension of the file name determines the
// format, for instance .svg, .png or .pdf.
func Render(ctx context.Context, tree *insta.Node, filename string) error {
	format := strings.TrimPrefix(filepath.Ext(filename), ".")
	if format == "" {
		return fmt.Errorf("viz: file name %q has no extension to tell the image format", filename)
	}
	cmd := exec.CommandContext(ctx, "dot", "-T"+format)
	cmd.Stdin = strings.NewReader(DOT(tree))
	image, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		switch {
		case ctx.Err() != nil:
			err = ctx.Err()
		case errors.Is(err, exec.ErrNotFound):
			return fmt.Errorf("viz: cannot find the program dot; is Graphviz (https://graphviz.org) installed? %w", err)
		case errors.As(err, &exit):
			err = fmt.Errorf("%w: %s", err, strings.TrimSpace(string(exit.Stderr)))
		}
		return fmt.Errorf("viz: running dot: %w", err)
	}
	if err := os.WriteFile(filename, image, 0o666); err != nil {
		return fmt.Errorf("viz: %w", err)
	}
	return nil
}

// A graph collects the statements of a graph.
type graph struct {
	b     strings.Builder
	count int // number of nodes written so far
}

// node writes n and everything below it, and returns its number.
func (g *graph) node(n *insta.Node) int {
	label := n.Tag
	if n.Tag == "" {
		label = rootTag
	} else if start, end, ok := n.Span(); ok {
		label += fmt.Sprintf("\n[%d %d]", start, end)
	}
	id := g.vertex(label)
	for _, c := range n.Children {
		fmt.Fprintf(&g.b, "\tn%d -> n%d;\n", id, g.child(c))
	}
	return id
}

func (g *graph) child(c any) int {
	switch c := c.(type) {
	case *insta.Node:
		if c != nil {
			return g.node(c)
		}
		return g.vertex("nil")
	case string:
		return g.vertex(strconv.Quote(c))
	default:
		return g.vertex(fmt.Sprint(c))
	}
}

// labelEscaper escapes text for use in a quoted label, in which Graphviz also
// replaces HTML entities.
var labelEscaper = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "&", "&amp;")

func (g *graph) vertex(label string) int {
	id := g.count
	g.count++
	fmt.Fprintf(&g.b, "\tn%d [label=\"%s\"];\n", id, labelEscaper.Replace(label))
	return id
}
