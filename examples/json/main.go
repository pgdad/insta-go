// Json converts JSON to Go values and prints them.
//
//	echo '{"a": [1, true, null]}' | go run ./examples/json
//
// Package encoding/json is the right tool for that job. The point here is to
// show a complete grammar for a well-known format, with explicit whitespace, and
// a Transform to a type that is not a tree of nodes.
package main

import (
	_ "embed"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"unicode/utf16"

	insta "github.com/pgdad/insta-go"
)

//go:embed json.ebnf
var grammar string

var parser = insta.MustNew(grammar)

// member is the intermediate result for one name and value of an object.
type member struct {
	name  string
	value any
}

var convert = map[string]insta.TransformFunc{
	"json": insta.Identity,
	"object": insta.FuncN(func(members ...member) (map[string]any, error) {
		object := make(map[string]any, len(members))
		for _, m := range members {
			object[m.name] = m.value
		}
		return object, nil
	}),
	"member": insta.Func2(func(name string, value any) (member, error) {
		return member{name, value}, nil
	}),
	"array": func(children []any) (any, error) {
		return append([]any{}, children...), nil // not nil if it is empty
	},
	"number": insta.Func1(func(s string) (float64, error) {
		return strconv.ParseFloat(s, 64)
	}),
	"true":  func([]any) (any, error) { return true, nil },
	"false": func([]any) (any, error) { return false, nil },
	"null":  func([]any) (any, error) { return nil, nil },

	// The pieces of a string are strings themselves once they are unescaped.
	"string": insta.Join,
	"escape": insta.Func1(func(c string) (string, error) {
		return escapes.Replace(c), nil
	}),
	"unicode": insta.Func1(unescapeUnicode),
}

// The characters " \ and / stand for themselves.
var escapes = strings.NewReplacer("b", "\b", "f", "\f", "n", "\n", "r", "\r", "t", "\t")

// unescapeUnicode decodes a run of \uXXXX escapes. A character may take two of
// them, which is why the grammar does not separate them.
func unescapeUnicode(s string) (string, error) {
	var units []uint16
	for hex := range strings.SplitSeq(s[2:], `\u`) {
		u, err := strconv.ParseUint(hex, 16, 16)
		if err != nil {
			return "", err
		}
		units = append(units, uint16(u))
	}
	return string(utf16.Decode(units)), nil
}

func main() {
	text, err := io.ReadAll(os.Stdin)
	if err == nil {
		var v any
		if v, err = parse(string(text)); err == nil {
			fmt.Printf("%#v\n", v)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// parse returns the value of a JSON text, using the same types as package
// encoding/json.
func parse(text string) (any, error) {
	tree, err := parser.Parse(text)
	if err != nil {
		return nil, err
	}
	return insta.Transform(tree, convert)
}
