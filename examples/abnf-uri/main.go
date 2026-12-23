// Abnf-uri splits URIs into their parts with the grammar from RFC 3986.
//
//	go run ./examples/abnf-uri 'https://user@127.0.0.1:8080/a/b?q=1#top'
//
// The grammar is embedded into the program as it is printed in the RFC, in ABNF
// notation. One rule is then replaced by a Go expression, since the RFC resolves
// an ambiguity in prose that ABNF cannot express.
package main

import (
	_ "embed"
	"fmt"
	"os"
	"strings"

	insta "github.com/pgdad/insta-go"
)

//go:embed uri.abnf
var rules string

var parser = newParser()

func newParser() *insta.Parser {
	g := insta.Must(insta.ParseABNF(rules))

	// An address such as 127.0.0.1 also has the form of a registered name.
	// According to section 3.2.2 the first rule that matches applies. In ABNF
	// the slash is an unordered choice, but Ord has just this meaning. The
	// last definition of a rule replaces earlier ones.
	g = append(g, insta.Rule{Name: "host", Expr: insta.Ord(
		insta.NT("IP-literal"), insta.NT("IPv4address"), insta.NT("reg-name"))})
	return insta.Must(insta.NewFromGrammar(g))
}

// A part is a named part of a URI.
type part struct{ name, text string }

// split returns the parts of a URI that are present.
func split(uri string) ([]part, error) {
	tree, err := parser.Parse(uri)
	if err != nil {
		return nil, err
	}
	var parts []part
	for n := range tree.All() {
		switch {
		case n.Tag == "host":
			// The host's only child tells which kind it is.
			parts = append(parts, part{"host (" + n.Children[0].(*insta.Node).Tag + ")", n.Text()})
		case strings.HasPrefix(n.Tag, "path-"):
			parts = append(parts, part{"path", n.Text()})
		case n.Tag == "scheme", n.Tag == "userinfo", n.Tag == "port", n.Tag == "query", n.Tag == "fragment":
			parts = append(parts, part{n.Tag, n.Text()})
		}
	}
	return parts, nil
}

func main() {
	uris := os.Args[1:]
	if len(uris) == 0 {
		uris = []string{"https://user@127.0.0.1:8080/a/b?q=1#top"}
	}
	for _, uri := range uris {
		parts, err := split(uri)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", uri, err)
			os.Exit(1)
		}
		fmt.Println(uri)
		for _, p := range parts {
			fmt.Printf("  %-18s %s\n", p.name, p.text)
		}
	}
}
