// Codegen uses a parser that go generate has built from a grammar file.
//
//	go generate ./examples/codegen
//	go run ./examples/codegen 'age > 30 and size = 7'
//
// The generated file query_parser.go is checked in, as is usual in Go. A mistake
// in query.ebnf shows up when it is generated, not when the program starts, and
// the program does not have to parse the grammar first.
package main

import (
	"fmt"
	"os"
	"strings"
)

//go:generate go run github.com/pgdad/insta-go/cmd/insta-gen -grammar query.ebnf -var queryParser -out query_parser.go -whitespace standard

func main() {
	query := "age > 30 and size = 7"
	if len(os.Args) > 1 {
		query = strings.Join(os.Args[1:], " ")
	}
	tree, err := queryParser.Parse(query)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for c := range tree.Nodes() {
		fmt.Println(c.Child("field").Text(), c.Child("operator").Text(), c.Child("value").Text())
	}
}
