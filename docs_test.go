package insta_test

import (
	"flag"
	"fmt"
	"go/ast"
	"go/doc"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "update the code shown in the documentation")

// docFiles are the documents in which code is checked. In them, the lines
// between
//
//	<!-- example ExampleName -->
//	<!-- end -->
//
// show the body and the output of an example from example_test.go, and the lines
// after <!-- file name --> show a file. Since go test runs the examples, all of
// it is known to work.
var docFiles = []string{"README.md", "docs/tutorial.md"}

var (
	directive = regexp.MustCompile(`(?ms)^<!-- (example|file) (\S+) -->\n(.*?)^<!-- end -->$`)
	fence     = regexp.MustCompile("(?m)^```go$")
	link      = regexp.MustCompile(`\]\(([^)\s]+)\)`)
	heading   = regexp.MustCompile(`(?m)^#+ (.*)$`)
)

func TestDocs(t *testing.T) {
	examples := readExamples(t)
	for _, name := range docFiles {
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		want := directive.ReplaceAllStringFunc(string(src), func(s string) string {
			m := directive.FindStringSubmatch(s)
			content, ok := examples[m[2]]
			if m[1] == "file" {
				content, ok = readShownFile(t, m[2]), true
			}
			if !ok {
				t.Errorf("%s: no example %s", name, m[2])
			}
			return fmt.Sprintf("<!-- %s %s -->\n%s<!-- end -->", m[1], m[2], content)
		})
		if want != string(src) {
			if !*update {
				t.Errorf("%s is out of date; run go test -run TestDocs -update .", name)
			} else if err := os.WriteFile(name, []byte(want), 0o644); err != nil {
				t.Error(err)
			}
		}
		if rest := directive.ReplaceAllString(want, ""); fence.MatchString(rest) || strings.Contains(rest, "<!-- example") {
			t.Errorf("%s contains Go code that is not checked", name)
		}
	}
}

func TestDocLinks(t *testing.T) {
	for _, name := range docFiles {
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range link.FindAllStringSubmatch(directive.ReplaceAllString(string(src), ""), -1) {
			target, anchor, _ := strings.Cut(m[1], "#")
			if strings.Contains(target, "://") {
				continue
			}
			file := name
			if target != "" {
				file = filepath.Join(filepath.Dir(name), target)
			}
			if _, err := os.Stat(file); err != nil {
				t.Errorf("%s: broken link %s", name, m[1])
			} else if anchor != "" && !hasAnchor(t, file, anchor) {
				t.Errorf("%s: link to missing heading %s", name, m[1])
			}
		}
	}
}

// hasAnchor reports whether a Markdown file has a heading with the given anchor,
// as computed by GitHub.
func hasAnchor(t *testing.T, file, anchor string) bool {
	src, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	drop := regexp.MustCompile(`[^\w\- ]`)
	for _, m := range heading.FindAllStringSubmatch(string(src), -1) {
		if strings.ReplaceAll(drop.ReplaceAllString(strings.ToLower(m[1]), ""), " ", "-") == anchor {
			return true
		}
	}
	return false
}

// readExamples returns the Markdown for each example function.
func readExamples(t *testing.T) map[string]string {
	const file = "example_test.go"
	src, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	bodies := make(map[string]string)
	for _, d := range f.Decls {
		if d, ok := d.(*ast.FuncDecl); ok {
			bodies[d.Name.Name] = string(src[fset.Position(d.Body.Lbrace).Offset+1 : fset.Position(d.Body.Rbrace).Offset])
		}
	}
	outputComment := regexp.MustCompile(`(?s)\n\t// (Unordered o|O)utput:.*`)
	shown := make(map[string]string)
	for _, e := range doc.Examples(f) {
		body := outputComment.ReplaceAllString(bodies["Example"+e.Name], "")
		if e.Output == "" {
			t.Errorf("Example%s has no output", e.Name)
		}
		body = strings.TrimSpace(strings.ReplaceAll(body, "\n\t", "\n"))
		shown["Example"+e.Name] = "```go\n" + body + "\n```\n\n```text\n" + strings.TrimSpace(e.Output) + "\n```\n"
	}
	return shown
}

func readShownFile(t *testing.T, name string) string {
	src, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	language := strings.TrimPrefix(filepath.Ext(name), ".")
	return "```" + language + "\n" + strings.TrimSpace(string(src)) + "\n```\n"
}
