// Visualize draws the parse tree of an arithmetic expression.
//
//	go run ./examples/visualize '1+2*3'              # print Graphviz source
//	go run ./examples/visualize -o tree.svg '1+2*3'  # needs Graphviz
//
// The first form can also be piped into another tool that reads the DOT
// language, or pasted into an online viewer.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"

	insta "github.com/pgdad/insta-go"
	"github.com/pgdad/insta-go/viz"
)

var parser = insta.MustNew(`
	sum     = product (<'+'> product)*
	product = number (<'*'> number)*
	number  = #'[0-9]+'`)

func main() {
	output := flag.String("o", "", "draw to this `file`; its extension determines the format")
	flag.Parse()
	text := "1+2*3"
	if flag.NArg() > 0 {
		text = flag.Arg(0)
	}
	if err := draw(os.Stdout, text, *output); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// draw draws the parse tree of text to the named file or, if output is empty,
// writes it to w as Graphviz source.
func draw(w io.Writer, text, output string) error {
	tree, err := parser.Parse(text)
	if err != nil {
		return err
	}
	if output != "" {
		return viz.Render(context.Background(), tree, output)
	}
	return viz.WriteDOT(w, tree)
}
