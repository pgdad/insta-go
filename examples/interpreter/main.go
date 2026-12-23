// Interpreter runs programs in a tiny language with variables, if and while.
//
//	go run ./examples/interpreter examples/interpreter/primes.tiny
//
// It shows how to tell keywords from identifiers with negative lookahead, how to
// use a comment syntax as automatic whitespace, how the grammar expresses
// operator precedence, and how to execute a parse tree by walking it.
package main

import (
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"

	insta "github.com/pgdad/insta-go"
)

//go:embed tiny.ebnf
var grammar string

var parser = insta.MustNew(grammar, insta.WithAutoWhitespace(
	insta.MustNew(`space = #'(\s|//[^\n]*)+'`)))

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: interpreter file")
		os.Exit(2)
	}
	src, err := os.ReadFile(os.Args[1])
	if err == nil {
		err = run(os.Stdout, string(src))
	}
	if err != nil {
		var pe *insta.ParseError
		if errors.As(err, &pe) {
			fmt.Fprint(os.Stderr, pe.Detail())
		} else {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(1)
	}
}

// run executes a program, which prints to w.
func run(w io.Writer, src string) error {
	tree, err := parser.Parse(src)
	if err != nil {
		return err
	}
	insta.AddLineColumn(tree, src) // for runtime errors
	in := interpreter{out: w, vars: make(map[string]int)}
	return in.statements(tree)
}

type interpreter struct {
	out  io.Writer
	vars map[string]int
}

func (in *interpreter) statements(block *insta.Node) error {
	for n := range block.Nodes() {
		if err := in.statement(n); err != nil {
			return err
		}
	}
	return nil
}

func (in *interpreter) statement(n *insta.Node) error {
	child := func(i int) *insta.Node { return n.Children[i].(*insta.Node) }
	switch n.Tag {
	case "assign":
		v, err := in.eval(child(1))
		in.vars[child(0).Text()] = v
		return err
	case "print":
		v, err := in.eval(child(0))
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(in.out, v)
		return err
	case "if":
		v, err := in.eval(child(0))
		switch {
		case err != nil:
			return err
		case v != 0:
			return in.statements(child(1))
		case len(n.Children) > 2:
			return in.statements(child(2))
		}
		return nil
	case "while":
		for {
			v, err := in.eval(child(0))
			if err != nil || v == 0 {
				return err
			}
			if err := in.statements(child(1)); err != nil {
				return err
			}
		}
	}
	return errorAt(n, "unknown statement "+n.Tag)
}

// eval computes the value of an expression. Truth values are 1 and 0.
func (in *interpreter) eval(n *insta.Node) (int, error) {
	switch n.Tag {
	case "number":
		v, err := strconv.Atoi(n.Text())
		if err != nil {
			return 0, errorAt(n, "number out of range")
		}
		return v, nil
	case "identifier":
		v, ok := in.vars[n.Text()]
		if !ok {
			return 0, errorAt(n, "undefined variable "+n.Text())
		}
		return v, nil
	}

	// What remains are binary operators, which are tagged with their names.
	x, err := in.eval(n.Children[0].(*insta.Node))
	if err != nil {
		return 0, err
	}
	y, err := in.eval(n.Children[1].(*insta.Node))
	if err != nil {
		return 0, err
	}
	switch n.Tag {
	case "add":
		return x + y, nil
	case "sub":
		return x - y, nil
	case "mul":
		return x * y, nil
	case "div", "mod":
		if y == 0 {
			return 0, errorAt(n, "division by zero")
		}
		if n.Tag == "mod" {
			return x % y, nil
		}
		return x / y, nil
	case "less":
		return truth(x < y), nil
	case "equal":
		return truth(x == y), nil
	}
	return 0, errorAt(n, "unknown operator "+n.Tag)
}

func truth(b bool) int {
	if b {
		return 1
	}
	return 0
}

func errorAt(n *insta.Node, message string) error {
	// If whitespace is skipped automatically, a node includes the whitespace
	// before its first token. The end of the node is the better position.
	return fmt.Errorf("line %d: %s", n.End.Line, message)
}
