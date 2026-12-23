package insta

import (
	"errors"
	"maps"
	"slices"
	"testing"
)

func FuzzNew(f *testing.F) {
	for _, name := range slices.Sorted(maps.Keys(coreGrammars)) {
		f.Add(coreGrammars[name])
	}
	for _, g := range []string{
		"", "S", "S = ", "S = ''", "S = '\\", "S = #'\\'", "<S> = <<'a'>>", "S = (&'a')? !('b' / &'c')+",
		"S = '\\ud83d\\ude00' \"\\777\"", "S = #\"\\\"'\" | #'\\'\"'", "(* (* *) S = eps", "S = {['a']}+?*",
		"S\f= 'a'", "S = 'a\x00\xff'", "S = #'\\Qa'", "S = A\vB; A\vB = 'a'",
	} {
		f.Add(g)
	}
	f.Fuzz(func(t *testing.T, grammar string) {
		p, err := New(grammar)
		if err != nil {
			if ge := (*GrammarError)(nil); !errors.As(err, &ge) {
				t.Errorf("error %q is a %T", err, err)
			}
			if pe := (*ParseError)(nil); errors.As(err, &pe) {
				_ = pe.Detail()
				if pe.Pos.Offset < 0 || pe.Pos.Offset > len(grammar) {
					t.Errorf("error position %+v is outside of the grammar", pe.Pos)
				}
			}
			return
		}
		q, err := New(p.String())
		if err != nil {
			t.Fatalf("printed form is invalid: %v\n%s", err, p)
		}
		if p.String() != q.String() {
			t.Fatalf("round trip changed\n%s\nto\n%s", p, q)
		}
	})
}

// FuzzParse parses arbitrary text with the grammars from upstream.
func FuzzParse(f *testing.F) {
	names := slices.Sorted(maps.Keys(coreGrammars))
	parsers := make([]*Parser, len(names))
	for i, name := range names {
		parsers[i] = coreParser(f, name)
	}
	for i := range names {
		for _, text := range []string{"", "aaabb", "(ab)", "1+2-3*(4/5)", "defn my cond", "abc 12", "x-cx", "(* a (* b *) *)", "é\xff\r\n"} {
			f.Add(uint8(i), text)
		}
	}
	f.Fuzz(func(t *testing.T, which uint8, text string) {
		if len(text) > 100 {
			return
		}
		i := int(which) % len(names)
		p := parsers[i]
		tree, err := p.Parse(text)
		opt, optErr := p.Parse(text, OptimizeMemory())
		if (err == nil) != (optErr == nil) {
			t.Errorf("%s: error %v, but %v with OptimizeMemory", names[i], err, optErr)
		}
		if err != nil {
			var pe *ParseError
			if !errors.As(err, &pe) {
				t.Fatalf("%s: error is a %T", names[i], err)
			}
			_ = pe.Detail()
			if tree, _ = p.Parse(text, Total()); tree == nil {
				t.Fatalf("%s: no tree with Total", names[i])
			}
		} else {
			// With everything visible, the tree has the whole text.
			full, err := p.Parse(text, Unhide(UnhideContent))
			if err != nil {
				t.Fatalf("%s: %v with Unhide", names[i], err)
			}
			if err := checkSpans(full, text); err != nil {
				t.Errorf("%s: %v", names[i], err)
			}
			if start, end, _ := opt.Span(); start != 0 || end != len(text) {
				t.Errorf("%s: root spans [%d %d] with OptimizeMemory", names[i], start, end)
			}
		}
		for n := range tree.All() {
			if start, end, ok := n.Span(); !ok || start < 0 || start > end || end > len(text) {
				t.Errorf("%s: node %s has span [%d %d]", names[i], n, start, end)
			}
		}
		count := 0
		for _, err := range p.Parses(text) {
			if count++; count == 10 || err != nil {
				break
			}
		}
	})
}
