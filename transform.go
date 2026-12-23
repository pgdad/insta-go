package insta

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
)

// A TransformFunc computes the replacement for a node from its children, which
// have already been transformed. It may keep or modify the slice.
//
// [Func1], [Func2], [Func3] and [FuncN] make a TransformFunc from a function
// with typed parameters. [Join] and [Identity] are ready to use.
type TransformFunc func(children []any) (any, error)

// Transform rewrites a tree from the bottom up. Each node whose tag is in funcs
// is replaced by the result of that function. Other nodes are kept, with their
// children transformed. The result is therefore a *Node, unless there is a
// function for the root of the tree. The root of a tree without a root tag is
// always kept.
//
// The given tree is not modified. If a function returns a node without
// position information, such as one made with [NewNode], a copy of it that has
// the positions and output format of the replaced node is used.
//
// Transform stops at the first error returned by a function, and reports it as
// a [*TransformError]. Transforming a nil tree yields nil.
func Transform(tree *Node, funcs map[string]TransformFunc) (any, error) {
	if tree == nil {
		return nil, nil
	}
	n := *tree
	n.Children = nil
	if len(tree.Children) > 0 {
		n.Children = make([]any, len(tree.Children))
	}
	for i, c := range tree.Children {
		if child, ok := c.(*Node); ok && child != nil {
			var err error
			if c, err = Transform(child, funcs); err != nil {
				return nil, err
			}
		}
		n.Children[i] = c
	}
	f := funcs[n.Tag]
	if f == nil || n.Tag == "" {
		return &n, nil
	}
	v, err := f(n.Children)
	if err != nil {
		return nil, &TransformError{Tag: n.Tag, Start: n.Start, Err: err}
	}
	if r, ok := v.(*Node); ok && r != nil && !r.spanned {
		located := n
		located.Tag, located.Children = r.Tag, r.Children
		return &located, nil
	}
	return v, nil
}

// A TransformError reports that a [TransformFunc] failed.
type TransformError struct {
	Tag   string   // the tag of the node being transformed
	Start Position // where that node starts
	Err   error    // the error returned by the function
}

// Error describes the error, with the line and column if [AddLineColumn] was
// applied to the tree, and otherwise with the byte offset.
func (e *TransformError) Error() string {
	if e.Start.Line == 0 {
		return fmt.Sprintf("transforming %s at offset %d: %v", e.Tag, e.Start.Offset, e.Err)
	}
	return fmt.Sprintf("transforming %s at line %d, column %d: %v",
		e.Tag, e.Start.Line, e.Start.Column, e.Err)
}

// Unwrap returns the error returned by the function.
func (e *TransformError) Unwrap() error { return e.Err }

// Func1 returns a TransformFunc for nodes with exactly one child, of type A.
// For any other children it returns an error. For example, Func1(strconv.Atoi)
// transforms a node that contains a string of digits to an int.
func Func1[A, R any](f func(A) (R, error)) TransformFunc {
	return func(children []any) (any, error) {
		if err := checkCount(children, 1); err != nil {
			return nil, err
		}
		a, err := childAs[A](children, 0)
		if err != nil {
			return nil, err
		}
		return orError(f(a))
	}
}

// Func2 returns a TransformFunc for nodes with exactly two children, of types A
// and B. For any other children it returns an error.
func Func2[A, B, R any](f func(A, B) (R, error)) TransformFunc {
	return func(children []any) (any, error) {
		if err := checkCount(children, 2); err != nil {
			return nil, err
		}
		a, errA := childAs[A](children, 0)
		b, errB := childAs[B](children, 1)
		if err := errors.Join(errA, errB); err != nil {
			return nil, err
		}
		return orError(f(a, b))
	}
}

// Func3 returns a TransformFunc for nodes with exactly three children, of types
// A, B and C. For any other children it returns an error.
func Func3[A, B, C, R any](f func(A, B, C) (R, error)) TransformFunc {
	return func(children []any) (any, error) {
		if err := checkCount(children, 3); err != nil {
			return nil, err
		}
		a, errA := childAs[A](children, 0)
		b, errB := childAs[B](children, 1)
		c, errC := childAs[C](children, 2)
		if err := errors.Join(errA, errB, errC); err != nil {
			return nil, err
		}
		return orError(f(a, b, c))
	}
}

// FuncN returns a TransformFunc for nodes with any number of children, all of
// type A. If a child has another type it returns an error.
func FuncN[A, R any](f func(...A) (R, error)) TransformFunc {
	return func(children []any) (any, error) {
		args := make([]A, len(children))
		for i := range children {
			var err error
			if args[i], err = childAs[A](children, i); err != nil {
				return nil, err
			}
		}
		return orError(f(args...))
	}
}

// Join is a [TransformFunc] that concatenates the children of a node, which
// must all be strings. Without children the result is the empty string.
func Join(children []any) (any, error) {
	var b strings.Builder
	for i := range children {
		s, err := childAs[string](children, i)
		if err != nil {
			return nil, err
		}
		b.WriteString(s)
	}
	return b.String(), nil
}

// Identity is a [TransformFunc] that replaces a node with its only child. It
// returns an error if the node does not have exactly one child.
func Identity(children []any) (any, error) {
	if err := checkCount(children, 1); err != nil {
		return nil, err
	}
	return children[0], nil
}

func checkCount(children []any, want int) error {
	if len(children) != want {
		return fmt.Errorf("wrong number of children: got %d, want %d", len(children), want)
	}
	return nil
}

// childAs returns children[i] as an A.
func childAs[A any](children []any, i int) (A, error) {
	a, ok := children[i].(A)
	want := reflect.TypeFor[A]()
	// A type assertion never succeeds for nil, but nil is a valid value of
	// any interface type.
	if ok || children[i] == nil && want.Kind() == reflect.Interface {
		return a, nil
	}
	return a, fmt.Errorf("child %d has the wrong type: got %T, want %v", i+1, children[i], want)
}

// orError returns r as an any, or only the error if there is one.
func orError[R any](r R, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	return r, nil
}
