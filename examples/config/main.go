// Config reads a configuration file and prints its settings.
//
//	go run ./examples/config examples/config/server.conf
//
// It shows how to skip whitespace and comments automatically, how to turn a
// ParseError into a message of the form file:line:column: text, and how to
// report mistakes that are beyond the grammar, such as duplicate settings, in
// the same way.
package main

import (
	_ "embed"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"

	insta "github.com/pgdad/insta-go"
)

//go:embed config.ebnf
var grammar string

var parser = insta.MustNew(grammar, insta.WithAutoWhitespace(
	insta.MustNew(`space = #'(\s|#[^\n]*)+'`)))

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: config file")
		os.Exit(2)
	}
	name := os.Args[1]
	text, err := os.ReadFile(name)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	settings, err := parse(name, string(text))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for _, key := range slices.Sorted(maps.Keys(settings)) {
		fmt.Printf("%s = %#v\n", key, settings[key])
	}
}

// parse returns the settings in text, with keys such as "server.port". The file
// name is only used for error messages.
func parse(filename, text string) (map[string]any, error) {
	tree, err := parser.Parse(text)
	if err != nil {
		return nil, syntaxError(filename, err)
	}
	insta.AddLineColumn(tree, text)

	r := reader{filename: filename, settings: make(map[string]any), seen: make(map[string]int)}
	r.read("", tree)
	return r.settings, errors.Join(r.errs...)
}

// syntaxError adds the file name to a parse error, and replaces the regular
// expressions of the grammar by words that mean something to a user.
func syntaxError(filename string, err error) error {
	var pe *insta.ParseError
	if !errors.As(err, &pe) {
		return err
	}
	names := map[string]string{
		parser.Grammar().Lookup("name").String():    "a name",
		parser.Grammar().Lookup("string").String():  "a string",
		parser.Grammar().Lookup("number").String():  "a number",
		parser.Grammar().Lookup("boolean").String(): "true or false",
	}
	var expected []string
	for _, x := range pe.Expected {
		x.ThenEOF = false
		s := x.String()
		if x.Kind == insta.ExpectRegexp {
			// The rules begin with automatic whitespace, so look for
			// the token at the end.
			for rule, name := range names {
				if strings.HasSuffix(rule, s) {
					s = name
				}
			}
			if s == x.String() {
				continue // whitespace, which is always possible
			}
		}
		if !slices.Contains(expected, s) {
			expected = append(expected, s)
		}
	}
	slices.Sort(expected)
	return fmt.Errorf("%s:%d:%d: expected %s\n\t%s",
		filename, pe.Pos.Line, pe.Pos.Column, strings.Join(expected, " or "), pe.LineText)
}

type reader struct {
	filename string
	settings map[string]any
	seen     map[string]int // line of each setting
	errs     []error
}

func (r *reader) errorf(n *insta.Node, format string, args ...any) {
	// A token's node may start with skipped whitespace, but it ends exactly
	// where the token does. Tokens here never span lines.
	column := n.End.Column - len([]rune(n.Text()))
	r.errs = append(r.errs, fmt.Errorf("%s:%d:%d: %s",
		r.filename, n.End.Line, column, fmt.Sprintf(format, args...)))
}

// read reads the settings and sections directly below n.
func (r *reader) read(prefix string, n *insta.Node) {
	for c := range n.Nodes() {
		switch c.Tag {
		case "section":
			r.read(c.Child("name").Text()+".", c)
		case "setting":
			name := c.Children[0].(*insta.Node)
			key := prefix + name.Text()
			if line, ok := r.seen[key]; ok {
				r.errorf(name, "%s is already set in line %d", key, line)
			}
			r.seen[key] = name.End.Line
			r.settings[key] = r.value(c.Children[1].(*insta.Node))
		}
	}
}

func (r *reader) value(n *insta.Node) any {
	switch n.Tag {
	case "list":
		list := []any{}
		for c := range n.Nodes() {
			list = append(list, r.value(c))
		}
		return list
	case "boolean":
		return n.Text() == "true"
	case "number":
		v, err := strconv.Atoi(n.Text())
		if err != nil {
			r.errorf(n, "number out of range")
		}
		return v
	default:
		s, err := strconv.Unquote(n.Text())
		if err != nil {
			r.errorf(n, "invalid escape sequence in string")
		}
		return s
	}
}
