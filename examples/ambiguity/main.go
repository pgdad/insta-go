// Ambiguity lists all parses of a sentence that has several.
//
//	go run ./examples/ambiguity
//	go run ./examples/ambiguity the man saw the dog in the park
//
// In "I saw the man with the telescope", either I or the man has the telescope.
// A general parser finds both readings, and which is meant is for a later stage
// to decide. The same method shows whether a grammar that is supposed to be
// unambiguous really is.
package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	insta "github.com/pgdad/insta-go"
)

var english = insta.MustNew(`
	sentence  = subject predicate
	subject   = np
	predicate = verb np | predicate pp
	<np>      = pronoun | noun-phrase
	noun-phrase = article noun | noun-phrase pp
	pp        = preposition np

	pronoun     = 'I' | 'you'
	article     = 'the' | 'a'
	noun        = 'man' | 'dog' | 'telescope' | 'park'
	verb        = 'saw' | 'liked'
	preposition = 'with' | 'in'`,
	insta.WithAutoWhitespace(insta.StandardWhitespace()))

func main() {
	sentence := "I saw the man with the telescope"
	if len(os.Args) > 1 {
		sentence = strings.Join(os.Args[1:], " ")
	}
	if err := list(os.Stdout, sentence); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// list writes all parses of sentence to w.
func list(w io.Writer, sentence string) error {
	n := 0
	for tree, err := range english.Parses(sentence) {
		if err != nil {
			return err
		}
		n++
		if _, err := fmt.Fprintf(w, "Parse %d:\n%s", n, outline(tree, "  ")); err != nil {
			return err
		}
	}
	return nil
}

// outline formats a tree with one line per node.
func outline(n *insta.Node, indent string) string {
	var b strings.Builder
	b.WriteString(indent + n.Tag)
	for _, c := range n.Children {
		if s, ok := c.(string); ok {
			fmt.Fprintf(&b, " %q", s)
		}
	}
	b.WriteByte('\n')
	for c := range n.Nodes() {
		b.WriteString(outline(c, indent+"  "))
	}
	return b.String()
}
