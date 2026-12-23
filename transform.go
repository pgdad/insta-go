package insta

import "errors"

// A TransformFunc computes the replacement for a node from its children, which
// have already been transformed.
type TransformFunc func(children []any) (any, error)

// Transform rewrites a tree from the bottom up. Each node whose tag is in funcs
// is replaced by the result of that function.
func Transform(tree *Node, funcs map[string]TransformFunc) (any, error) {
	return nil, errors.New("not implemented")
}

// AddLineColumn fills in the Line and Column of all positions in tree.
func AddLineColumn(tree *Node, text string) {}
