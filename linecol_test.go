package insta_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	insta "github.com/pgdad/insta-go"
)

// positions lists "tag line:column-line:column" for every node of a tree.
func positions(tree *insta.Node) []string {
	var out []string
	for n := range tree.All() {
		out = append(out, fmt.Sprintf("%s %d:%d-%d:%d",
			n.Tag, n.Start.Line, n.Start.Column, n.End.Line, n.End.Column))
	}
	return out
}

func TestAddLineColumn(t *testing.T) {
	const lines = `S = (L | <E>)*; L = #'[^\r\n]+'; E = '\r\n' | '\r' | '\n'`
	tests := []struct {
		name, grammar, text string
		line, column        int
		want                []string
	}{
		{"upstream", wordsAndNumbers, "abc\ndef\ng\nh\ni", 1, 1, []string{
			"sentence 1:1-5:2", "word 1:1-1:4", "word 2:1-2:4", "word 3:1-3:2", "word 4:1-4:2", "word 5:1-5:2"}},
		{"upstream chunk 1", wordsAndNumbers, "abc\ndef", 1, 1, []string{
			"sentence 1:1-2:4", "word 1:1-1:4", "word 2:1-2:4"}},
		{"upstream chunk 2", wordsAndNumbers, "g\nh\ni", 3, 1, []string{
			"sentence 3:1-5:2", "word 3:1-3:2", "word 4:1-4:2", "word 5:1-5:2"}},
		{"column only affects first line", lines, "ab\ncd", 7, 10, []string{
			"S 7:10-8:3", "L 7:10-7:12", "L 8:1-8:3"}},
		{"line endings", lines, "a\r\nb\rc\nd\r\n", 1, 1, []string{
			"S 1:1-5:1", "L 1:1-1:2", "L 2:1-2:2", "L 3:1-3:2", "L 4:1-4:2"}},
		{"characters", `S = A B; A = 'é€'; B = '😀'`, "é€😀", 1, 1, []string{
			"S 1:1-1:4", "A 1:1-1:3", "B 1:3-1:4"}},
		{"inside CRLF", `S = A B C; A = 'a\r'; B = '\n'; C = 'c'`, "a\r\nc", 1, 1, []string{
			"S 1:1-2:2", "A 1:1-2:1", "B 2:1-2:1", "C 2:1-2:2"}},
		{"separate CRs", `S = A B; A = '\r'; B = '\r'`, "\r\r", 1, 1, []string{
			"S 1:1-3:1", "A 1:1-2:1", "B 2:1-3:1"}},
		{"rootless", `<S> = A; A = 'a'`, "a", 1, 1, []string{" 1:1-1:2", "A 1:1-1:2"}},
		{"empty", `S = eps`, "", 1, 1, []string{"S 1:1-1:1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tree := mustParse(t, insta.MustNew(tt.grammar), tt.text)
			start, end, _ := tree.Span()
			insta.AddLineColumnFrom(tree, tt.text, tt.line, tt.column)
			if got := positions(tree); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got  %q\nwant %q", got, tt.want)
			}
			if s, e, _ := tree.Span(); s != start || e != end {
				t.Errorf("span changed from [%d %d] to [%d %d]", start, end, s, e)
			}
		})
	}
}

func TestAddLineColumnOtherNodes(t *testing.T) {
	insta.AddLineColumn(nil, "")

	const text = "a\nb"
	tree := mustParse(t, insta.MustNew(`S = A <'\n'> B; A = 'a'; B = 'b'`), text)
	a, b := tree.Children[0], tree.Children[1]
	// Out of order, below a node without a span, and among other values.
	mixed := insta.NewNode("X", b, 1, nil, (*insta.Node)(nil), []any{tree}, a)
	insta.AddLineColumn(mixed, text)
	if mixed.Start != (insta.Position{}) || mixed.End != (insta.Position{}) {
		t.Errorf("node without span got positions %v, %v", mixed.Start, mixed.End)
	}
	if got := a.(*insta.Node).Start; got != (insta.Position{Offset: 0, Line: 1, Column: 1}) {
		t.Errorf("a starts at %v", got)
	}
	if got := b.(*insta.Node).Start; got != (insta.Position{Offset: 2, Line: 2, Column: 1}) {
		t.Errorf("b starts at %v", got)
	}
	if tree.Start.Line != 0 {
		t.Error("node inside another value was modified")
	}
}

// The deep tree has a single long line, which must not take quadratic time.
func TestAddLineColumnDeepTree(t *testing.T) {
	tree, text := deepTree(t)
	begin := time.Now()
	insta.AddLineColumn(tree, text)
	if d := time.Since(begin); d > 5*time.Second {
		t.Errorf("took %v", d)
	}
	column := 0
	for n := range tree.All() {
		column++
		if n.Start.Column != column || n.End.Column != deep+1 {
			t.Fatalf("node %d is at columns %d-%d", column, n.Start.Column, n.End.Column)
		}
	}
}

func TestAddLineColumnLongFlatLine(t *testing.T) {
	const n = 100_000
	text := strings.Repeat("a", n)
	tree := mustParse(t, insta.MustNew(`S = A*; A = 'a'`), text)
	insta.AddLineColumn(tree, text)
	last := tree.Children[n-1].(*insta.Node)
	if last.Start.Column != n || tree.End.Column != n+1 {
		t.Errorf("got columns %d and %d", last.Start.Column, tree.End.Column)
	}
}
