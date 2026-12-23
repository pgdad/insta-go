package main

import (
	"bytes"
	"os"
	"os/exec"
	"testing"
)

func TestParser(t *testing.T) {
	tree, err := queryParser.Parse("age > 30 and size=7")
	if err != nil {
		t.Fatal(err)
	}
	const want = `[:query [:condition [:field "age"] [:operator ">"] [:value "30"]] ` +
		`[:condition [:field "size"] [:operator "="] [:value "7"]]]`
	if got := tree.String(); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// TestGenerated fails if query.ebnf was changed without running go generate.
func TestGenerated(t *testing.T) {
	cmd := exec.Command("go", "run", "github.com/pgdad/insta-go/cmd/insta-gen",
		"-grammar", "query.ebnf", "-var", "queryParser", "-package", "main", "-whitespace", "standard")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	want, err := cmd.Output()
	if err != nil {
		t.Fatalf("%v\n%s", err, stderr.Bytes())
	}
	got, err := os.ReadFile("query_parser.go")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Error("query_parser.go is out of date; run go generate")
	}
}
