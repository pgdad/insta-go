package insta

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// Helpers shared by the tests. Trees are compared in printed form.

// treeStrings formats trees in sorted order, since the order of ambiguous
// parses is unspecified.
func treeStrings(trees []*Node) []string {
	out := make([]string, len(trees))
	for i, tr := range trees {
		out[i] = tr.String()
	}
	slices.Sort(out)
	return out
}

// wantParses checks that want is the exact set of parses of text, and that
// Parse finds one of them, with and without OptimizeMemory. If want is empty,
// text must be rejected.
func wantParses(t *testing.T, p *Parser, text string, opts []ParseOption, want ...string) {
	t.Helper()
	trees, err := p.ParseAll(text, opts...)
	got := treeStrings(trees)
	want = slices.Sorted(slices.Values(want))
	if !slices.Equal(got, want) {
		t.Errorf("ParseAll(%q): wrong parses\ngot  %s\nwant %s\nerr: %v\ngrammar:\n%s",
			text, strings.Join(got, "\n     "), strings.Join(want, "\n     "), err, p)
	}
	if len(want) > 0 && err != nil {
		t.Errorf("ParseAll(%q): unexpected error: %v", text, err)
	}
	wantParse(t, p, text, opts, want...)
}

// wantParse is like wantParses, but only looks at the first parse. It is for
// texts with infinitely many parses.
func wantParse(t *testing.T, p *Parser, text string, opts []ParseOption, want ...string) {
	t.Helper()
	for _, optimize := range []bool{false, true} {
		o := slices.Clone(opts)
		if optimize {
			o = append(o, OptimizeMemory())
		}
		tree, err := p.Parse(text, o...)
		if len(want) == 0 {
			if pe := (*ParseError)(nil); !errors.As(err, &pe) {
				t.Errorf("Parse(%q) (optimize: %t): got error %v, want a *ParseError\ngrammar:\n%s", text, optimize, err, p)
			}
			if tree != nil {
				t.Errorf("Parse(%q) (optimize: %t): got tree %s, want nil\ngrammar:\n%s", text, optimize, tree, p)
			}
			continue
		}
		if err != nil {
			t.Errorf("Parse(%q) (optimize: %t): %v\ngrammar:\n%s", text, optimize, err, p)
			continue
		}
		if !slices.Contains(want, tree.String()) {
			t.Errorf("Parse(%q) (optimize: %t):\ngot  %s\nwant %s\ngrammar:\n%s",
				text, optimize, tree, strings.Join(want, "\n  or "), p)
		}
	}
}

// failureOf parses text, which must be rejected.
func failureOf(t *testing.T, p *Parser, text string, opts ...ParseOption) *ParseError {
	t.Helper()
	_, err := p.Parse(text, opts...)
	var pe *ParseError
	if !errors.As(err, &pe) {
		t.Fatalf("Parse(%q): got error %v, want a *ParseError", text, err)
	}
	return pe
}

// grammarOf builds a parser from combinators.
func grammarOf(t testing.TB, rules ...Rule) *Parser {
	t.Helper()
	p, err := NewFromGrammar(rules)
	if err != nil {
		t.Fatalf("NewFromGrammar: %v", err)
	}
	return p
}
