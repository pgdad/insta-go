package insta

import (
	"fmt"
	"strings"
	"testing"
)

// TestTutorial is parsing-tutorial of instaparse's core_test.cljc, except for
// what depends on Transform and ABNF.
func TestTutorial(t *testing.T) {
	enlive := []Option{WithOutputFormat(Enlive)}
	partial := []ParseOption{Partial()}
	unhide := func(m UnhideMode) []ParseOption { return []ParseOption{Unhide(m)} }
	const asbs = `[:S [:AB [:A "a" "a" "a" "a" "a"] [:B "b" "b" "b"]] [:AB [:A "a" "a" "a" "a"] [:B "b" "b"]]]`

	for _, tt := range []struct {
		grammar string // name in coreGrammars, or a grammar if it contains "="
		opts    []Option
		text    string
		popts   []ParseOption
		want    []string // none if the text does not match
	}{
		{"as-and-bs", nil, "aaaaabbbaaaabb", nil, []string{asbs}},
		{"as-and-bs-regex", nil, "aaaaabbbaaaabb", nil, []string{asbs}},
		{"as-and-bs-alternative", nil, "aaaaabbbaaaabb", nil, []string{asbs}},
		{"as-and-bs", enlive, "aaaaabbbaaaabb", nil, []string{
			`{:tag :S, :content ({:tag :AB, :content ({:tag :A, :content ("a" "a" "a" "a" "a")} {:tag :B, :content ("b" "b" "b")})} ` +
				`{:tag :AB, :content ({:tag :A, :content ("a" "a" "a" "a")} {:tag :B, :content ("b" "b")})})}`}},
		{"as-and-bs-variation1", nil, "aaaaabbbaaaabb", nil, []string{
			`[:S [:AB "a" "a" "a" "a" "a" "b" "b" "b"] [:AB "a" "a" "a" "a" "b" "b"]]`}},
		{"as-and-bs-variation2", nil, "aaaaabbbaaaabb", nil, []string{
			`[:S "a" "a" "a" "a" "a" "b" "b" "b" "a" "a" "a" "a" "b" "b"]`}},
		{"paren-ab", nil, "(aba)", nil, []string{`[:paren-wrapped "(" [:seq-of-A-or-B "a" "b" "a"] ")"]`}},
		{"paren-ab-hide-parens", nil, "(aba)", nil, []string{`[:paren-wrapped [:seq-of-A-or-B "a" "b" "a"]]`}},
		{"paren-ab-manually-flattened", nil, "(aba)", nil, []string{`[:paren-wrapped "a" "b" "a"]`}},
		{"paren-ab-hide-tag", nil, "(aba)", nil, []string{`[:paren-wrapped "a" "b" "a"]`}},
		{"paren-ab-hide-both-tags", nil, "(aba)", nil, []string{`("a" "b" "a")`}},
		{"S = 'a' S | '' ", nil, "aaaa", nil, []string{`[:S "a" [:S "a" [:S "a" [:S "a" [:S]]]]]`}},
		{"S = S 'a' | Epsilon", nil, "aaaa", nil, []string{`[:S [:S [:S [:S [:S] "a"] "a"] "a"] "a"]`}},
		{"ambiguous", nil, "aaaaaa", nil, []string{
			`[:S [:A] [:A "a" "a" "a" "a" "a" "a"]]`,
			`[:S [:A "a"] [:A "a" "a" "a" "a" "a"]]`,
			`[:S [:A "a" "a"] [:A "a" "a" "a" "a"]]`,
			`[:S [:A "a" "a" "a"] [:A "a" "a" "a"]]`,
			`[:S [:A "a" "a" "a" "a"] [:A "a" "a"]]`,
			`[:S [:A "a" "a" "a" "a" "a"] [:A "a"]]`,
			`[:S [:A "a" "a" "a" "a" "a" "a"] [:A]]`}},
		{"not-ambiguous", nil, "aaaaaa", nil, []string{`[:S [:A "aaaaaa"] [:A ""]]`}},
		{"lookahead-example", nil, "abaaaab", nil, []string{`[:S "a" "b" "a" "a" "a" "a" "b"]`}},
		{"lookahead-example", nil, "bbaaaab", nil, nil},
		{"negative-lookahead-example", nil, "abaaaab", nil, nil},
		{"negative-lookahead-example", nil, "bbaaaab", nil, []string{`[:S "b" "b" "a" "a" "a" "a" "b"]`}},
		{"abc", nil, "aabbcc", nil, []string{`[:S "a" "a" "b" "b" "c" "c"]`}},
		{"abc", nil, "aabbc", nil, nil},
		{"abc", nil, "aabcc", nil, nil},
		{"range", nil, "x-cx", nil, []string{`[:Regex [:Range [:Char "x"] [:Char "c" "x"]]]`}},
		{"ambiguous-tokenizer", nil, "defn my cond", nil, []string{
			`[:sentence [:identifier "defn"] [:identifier "my"] [:identifier "cond"]]`,
			`[:sentence [:keyword "defn"] [:identifier "my"] [:identifier "cond"]]`,
			`[:sentence [:identifier "defn"] [:identifier "my"] [:keyword "cond"]]`,
			`[:sentence [:keyword "defn"] [:identifier "my"] [:keyword "cond"]]`}},
		{"preferential-tokenizer", nil, "defn my cond", nil, []string{
			`[:sentence [:identifier "defn"] [:identifier "my"] [:identifier "cond"]]`,
			`[:sentence [:keyword "defn"] [:identifier "my"] [:identifier "cond"]]`,
			`[:sentence [:identifier "defn"] [:identifier "my"] [:keyword "cond"]]`,
			`[:sentence [:keyword "defn"] [:identifier "my"] [:keyword "cond"]]`}},
		{"unambiguous-tokenizer", nil, "defn my cond", nil, []string{
			`[:sentence [:keyword "defn"] [:identifier "my"] [:keyword "cond"]]`}},
		{"unambiguous-tokenizer", nil, "defnx cond", nil, nil},
		{"unambiguous-tokenizer-improved", nil, "defnx cond", nil, []string{
			`[:sentence [:identifier "defnx"] [:keyword "cond"]]`}},
		{"unambiguous-tokenizer-improved2", nil, "defnx cond", nil, []string{
			`[:sentence [:identifier "defnx"] [:keyword "cond"]]`}},
		{"unambiguous-tokenizer-improved3", nil, "defnx cond", nil, []string{
			`[:sentence [:identifier "defnx"] [:keyword "cond"]]`}},
		{"ord-test", nil, "aaaa", nil, []string{`[:S [:Even "aa" "aa"]]`, `[:S [:Odd "a" "a" "a" "a"]]`}},
		{"ord-test", nil, "aaa", nil, []string{`[:S [:Odd "a" "a" "a"]]`}},
		{"even-odd", nil, "aaaa", nil, []string{`[:S [:Even "aa" "aa"]]`}},
		{"even-odd", nil, "aaa", nil, []string{`[:S [:Odd "a" "a" "a"]]`}},
		{"repeated-a", nil, "aaaaaa", nil, []string{`[:S "a" "a" "a" "a" "a" "a"]`}},
		{"repeated-a", nil, "aaaa", partial, []string{
			`[:S "a"]`, `[:S "a" "a"]`, `[:S "a" "a" "a"]`, `[:S "a" "a" "a" "a"]`}},
		{"words-and-numbers-one-character-at-a-time", nil, "abc 123 def", nil, []string{
			`[:sentence [:word "a" "b" "c"] [:number "1" "2" "3"] [:word "d" "e" "f"]]`}},
		{"arithmetic", nil, "1-2/(3-4)+5*6", nil, []string{
			`[:expr [:add [:sub [:number "1"] [:div [:number "2"] [:sub [:number "3"] [:number "4"]]]] [:mul [:number "5"] [:number "6"]]]]`}},
		{"S = ('a'?)+", nil, "", nil, []string{`[:S]`}},
		{"a = b c .\n b = 'b' .\n c = 'c' .", nil, "bc", nil, []string{`[:a [:b "b"] [:c "c"]]`}},
		{"paren-ab-hide-parens", nil, "(ababa)", unhide(UnhideContent), []string{`[:paren-wrapped "(" [:seq-of-A-or-B "a" "b" "a" "b" "a"] ")"]`}},
		{"paren-ab-hide-parens", nil, "(ababa)", unhide(UnhideAll), []string{`[:paren-wrapped "(" [:seq-of-A-or-B "a" "b" "a" "b" "a"] ")"]`}},
		{"paren-ab-hide-tag", nil, "(ababa)", unhide(UnhideTags), []string{`[:paren-wrapped [:seq-of-A-or-B "a" "b" "a" "b" "a"]]`}},
		{"paren-ab-hide-tag", nil, "(ababa)", unhide(UnhideAll), []string{`[:paren-wrapped "(" [:seq-of-A-or-B "a" "b" "a" "b" "a"] ")"]`}},
		{"paren-ab-hide-tag", nil, "(ababa)", unhide(0), []string{`[:paren-wrapped "a" "b" "a" "b" "a"]`}},
		{"words-and-numbers", nil, "ab 123 cd", unhide(UnhideAll), []string{
			`[:sentence [:token [:word "ab"]] [:whitespace " "] [:token [:number "123"]] [:whitespace " "] [:token [:word "cd"]]]`}},
		{"S = epsilon", nil, "", nil, []string{`[:S]`}},
		{"int-or-double", []Option{WithStart("Input")}, "31 0.2", nil, []string{`[:Input [:Int "31"] [:Double "0.2"]]`}},
		{`S=#'\s*'`, nil, "     ", nil, []string{`[:S "     "]`}},
		{"S = #'a+'", nil, "aaaaaa", nil, []string{`[:S "aaaaaa"]`}},
		{"S = 'a' / eps", nil, "a", nil, []string{`[:S "a"]`}},
		{"S = 'a' / eps", nil, "", nil, []string{`[:S]`}},
		{"S = 'a'+", nil, "AaaAaa", nil, nil},
		{"S = 'a'+", []Option{WithStringCI(true)}, "AaaAaa", nil, []string{`[:S "a" "a" "a" "a" "a" "a"]`}},
		{"f = #'asdf'", nil, "", nil, nil},
		{"case-insensitive-regexp", nil, "aaa", nil, []string{`[:S "aaa"]`}},
		{"case-insensitive-regexp", nil, "AAA", nil, []string{`[:S "AAA"]`}},
		{"case-insensitive-regexp", nil, "aAa", nil, []string{`[:S "aAa"]`}},
		{"<S> = 'a'", nil, "a", nil, []string{`("a")`}},
		{"<S> = 'a'?", nil, "", nil, []string{`()`}},
	} {
		t.Run(tt.grammar+"/"+tt.text, func(t *testing.T) {
			var p *Parser
			if strings.Contains(tt.grammar, "=") {
				p = MustNew(tt.grammar, tt.opts...)
			} else {
				p = coreParser(t, tt.grammar, tt.opts...)
			}
			wantParses(t, p, tt.text, tt.popts, tt.want...)
		})
	}
}

func TestAmbiguousCount(t *testing.T) {
	// The number of ways to bracket a sum of n+1 terms is the nth Catalan
	// number.
	p := coreParser(t, "addition")
	for terms, want := range map[int]int{1: 1, 2: 1, 3: 2, 4: 5, 5: 14, 6: 42, 7: 132} {
		text := strings.Repeat("1+", terms-1) + "1"
		trees, err := p.ParseAll(text)
		if err != nil {
			t.Fatal(err)
		}
		seen := make(map[string]bool)
		for _, tr := range trees {
			seen[tr.String()] = true
		}
		if len(trees) != want || len(seen) != want {
			t.Errorf("%s: got %d parses, %d of them distinct; want %d", text, len(trees), len(seen), want)
		}
	}
}

// spans formats a tree with the span of each node.
func spans(n *Node) string {
	start, end, ok := n.Span()
	if !ok {
		return "no span"
	}
	s := fmt.Sprintf("([%d %d]", start, end)
	for _, c := range n.Children {
		switch c := c.(type) {
		case string:
			s += " " + quote(c)
		case *Node:
			s += " " + spans(c)
		}
	}
	return s + ")"
}

// TestSpans is span-tests of core_test.cljc.
func TestSpans(t *testing.T) {
	total := []ParseOption{Total()}
	for _, tt := range []struct {
		p     *Parser
		text  string
		popts []ParseOption
		want  string
	}{
		{coreParser(t, "as-and-bs"), "aaaabbbaabbab", nil,
			`([0 13] ([0 7] ([0 4] "a" "a" "a" "a") ([4 7] "b" "b" "b")) ([7 11] ([7 9] "a" "a") ([9 11] "b" "b")) ([11 13] ([11 12] "a") ([12 13] "b")))`},
		{MustNew("S = 'a' S | '' "), "aaaa", nil,
			`([0 4] "a" ([1 4] "a" ([2 4] "a" ([3 4] "a" ([4 4])))))`},
		{coreParser(t, "as-and-bs"), "aaaaabbbaacabb", total,
			`([0 14] ([0 8] ([0 5] "a" "a" "a" "a" "a") ([5 8] "b" "b" "b")) ([8 14] ([8 10] "a" "a") ([10 14] ([10 14] "cabb"))))`},
		{coreParser(t, "paren-ab-hide-both-tags"), "(ab)", nil, `([0 4] "a" "b")`},
		{coreParser(t, "paren-ab-hide-parens"), "(ab)", nil, `([0 4] ([1 3] "a" "b"))`},
		{MustNew("S = 'é' A; A = '世'"), "é世", nil, `([0 5] "é" ([2 5] "世"))`},
		{MustNew("<S> = 'x' A*; A = 'a'"), "xaa", nil, `([0 3] "x" ([1 2] "a") ([2 3] "a"))`},
	} {
		for _, optimize := range []bool{false, true} {
			o := tt.popts
			if optimize {
				o = append([]ParseOption{OptimizeMemory()}, o...)
			}
			tree, _ := tt.p.Parse(tt.text, o...)
			if tree == nil {
				t.Errorf("%q: no tree", tt.text)
			} else if got := spans(tree); got != tt.want {
				t.Errorf("%q (optimize: %t):\ngot  %s\nwant %s", tt.text, optimize, got, tt.want)
			}
		}
	}
}

func TestLongInput(t *testing.T) {
	const n = 10000
	text := strings.Repeat("a", n) + strings.Repeat("b", n)
	for _, name := range []string{"as-and-bs", "as-and-bs-regex", "as-and-bs-variation2"} {
		for _, o := range [][]ParseOption{nil, {OptimizeMemory()}} {
			tree, err := coreParser(t, name).Parse(text, o...)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if tree.Text() != text {
				t.Errorf("%s: tree does not contain the text", name)
			}
		}
	}
	// Deep nesting must not be a problem, either.
	for _, g := range []string{"S = 'a' S | ε", "S = S 'a' | ε"} {
		tree, err := MustNew(g).Parse(text[:n])
		if err != nil {
			t.Fatalf("%s: %v", g, err)
		}
		depth := 0
		for range tree.All() {
			depth++
		}
		if depth != n+1 {
			t.Errorf("%s: got %d nodes, want %d", g, depth, n+1)
		}
	}
}

func TestStartRule(t *testing.T) {
	p := MustNew("S = A B; A = 'a'; B = 'b'")
	if p.StartRule() != "S" {
		t.Errorf("StartRule() = %q, want S", p.StartRule())
	}
	wantParses(t, p, "ab", nil, `[:S [:A "a"] [:B "b"]]`)
	wantParses(t, p, "b", []ParseOption{Start("B")}, `[:B "b"]`)
	wantParses(t, p, "ab", []ParseOption{Start("B")})
	p = MustNew("S = A B; A = 'a'; B = 'b'", WithStart("A"))
	if p.StartRule() != "A" {
		t.Errorf("StartRule() = %q, want A", p.StartRule())
	}
	wantParses(t, p, "a", nil, `[:A "a"]`)
	wantParses(t, p, "ab", []ParseOption{Start("S")}, `[:S [:A "a"] [:B "b"]]`)
}
