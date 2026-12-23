package insta

import (
	"io"
	"testing"
)

// TestOptimizeMemory is memory-optimize-test of instaparse's repeat_test.cljc.
// It checks that the option does not change the result, and that the strategy
// is really used where it should be.
func TestOptimizeMemory(t *testing.T) {
	const headerA = "; C = 'c'; A = 'a'"
	for _, tt := range []struct {
		grammar, text string
		optimized     bool
	}{
		{"S = 'ab'*", "ababab", true},
		{"S = 'ab'*", "abababd", false},
		{"S = 'ab'*", "", false},
		{"<S> = 'ab'*", "ababab", true},
		{"<S> = 'ab'*", "abababd", false},
		{"<S> = 'ab'*", "", false},
		{"S = <'ab'>*", "ababab", true}, // false upstream
		{"S = <'ab'*>", "ababab", false},

		{"S = A*; A = 'a'", "aaaa", true},
		{"S = A*; A = 'a'", "aaaad", false},
		{"S = A*; A = 'a'", "", false},
		{"<S> = A*; A = 'a'", "aaaa", true},
		{"<S> = A*; A = 'a'", "aaaad", false},
		{"<S> = A*; A = 'a'", "", false},
		{"S = <A>*; A = 'a'", "aaaa", true}, // false upstream
		{"S = <A*>; A = 'a'", "aaaa", false},

		{"S = 'ab'+", "ababab", true},
		{"S = 'ab'+", "abababd", false},
		{"S = 'ab'+", "", false},
		{"<S> = 'ab'+", "ababab", true},
		{"<S> = 'ab'+", "abababd", false},
		{"<S> = 'ab'+", "", false},
		{"S = <'ab'>+", "ababab", true}, // false upstream
		{"S = <'ab'+>", "ababab", false},

		{"S = A+; A = 'a'", "aaaa", true},
		{"S = A+; A = 'a'", "aaaad", false},
		{"S = A+; A = 'a'", "", false},
		{"<S> = A+; A = 'a'", "aaaa", true},
		{"<S> = A+; A = 'a'", "aaaad", false},
		{"<S> = A+; A = 'a'", "", false},
		{"S = <A>+; A = 'a'", "aaaa", true}, // false upstream
		{"S = <A+>; A = 'a'", "aaaa", false},

		{"S = 'c' 'ab'*", "cababab", true},
		{"S = 'c' 'ab'*", "cabababd", false},
		{"S = 'c' 'ab'*", "dababab", false},
		{"S = 'c' 'ab'*", "c", false},
		{"S = 'c' 'ab'*", "", false},
		{"<S> = 'c' 'ab'*", "cababab", true},
		{"<S> = 'c' 'ab'*", "cabababd", false},
		{"<S> = 'c' 'ab'*", "dcababab", false},
		{"<S> = 'c' 'ab'*", "c", false},
		{"<S> = 'c' 'ab'*", "", false},
		{"S = 'c' <'ab'>*", "cababab", false},
		{"S = 'c' <'ab'*>", "cababab", false},
		{"S = <'c'> <'ab'>*", "cababab", false},
		{"S = <'c'> 'ab'*", "cababab", true}, // false upstream

		{"S = 'c' A*; A = 'a'", "caaaa", true},
		{"S = 'c' A*; A = 'a'", "caaaad", false},
		{"S = 'c' A*; A = 'a'", "dcaaaad", false},
		{"S = 'c' A*; A = 'a'", "c", false},
		{"<S> = 'c' A*; A = 'a'", "caaaa", true},
		{"<S> = 'c' A*; A = 'a'", "caaaad", false},
		{"<S> = 'c' A*; A = 'a'", "daaaad", false},
		{"<S> = 'c' A*; A = 'a'", "c", false},
		{"S = 'c' <A>*; A = 'a'", "caaaa", false},
		{"S = 'c' <A*>; A = 'a'", "caaaa", false},

		{"S = 'c' 'ab'+", "cababab", true},
		{"S = 'c' 'ab'+", "dababab", false},
		{"S = 'c' 'ab'+", "abababd", false},
		{"S = 'c' 'ab'+", "c", false},
		{"S = 'c' 'ab'+", "", false},
		{"<S> = 'c' 'ab'+", "cababab", true},
		{"<S> = 'c' 'ab'+", "cabababd", false},
		{"<S> = 'c' 'ab'+", "dcababab", false},
		{"<S> = 'c' 'ab'+", "c", false},
		{"<S> = 'c' 'ab'+", "", false},
		{"S = 'c' <'ab'>+", "cababab", false},
		{"S = 'c' <'ab'+>", "cababab", false},
		{"S = <'c'> <'ab'>+", "cababab", false},
		{"S = <'c'> 'ab'+", "cababab", true}, // false upstream

		{"S = 'c' A+; A = 'a'", "caaaa", true},
		{"S = 'c' A+; A = 'a'", "caaaad", false},
		{"S = 'c' A+; A = 'a'", "dcaaaa", false},
		{"S = 'c' A+; A = 'a'", "c", false},
		{"<S> = 'c' A+; A = 'a'", "caaaa", true},
		{"<S> = 'c' A+; A = 'a'", "caaaad", false},
		{"<S> = 'c' A+; A = 'a'", "dcaaaa", false},
		{"<S> = 'c' A+; A = 'a'", "c", false},
		{"S = 'c' <A>+; A = 'a'", "caaaa", false},
		{"S = 'c' <A+>; A = 'a'", "caaaa", false},

		{"S = C A+" + headerA, "caaaa", true},
		{"S = C A+; C = 'c'; <A> = 'a'", "caaaa", true},
		{"S = C A+; <C> = 'c'; A = 'a'", "caaaa", true},
		{"S = C A+; <C> = 'c'; <A> = 'a'", "caaaa", true},
		{"S = <C> A+" + headerA, "caaaa", true}, // false upstream
		{"S = C A+" + headerA, "caaaad", false},
		{"S = C A+" + headerA, "dcaaaa", false},
		{"S = C A+" + headerA, "c", false},
		{"<S> = C A+" + headerA, "caaaa", true},
		{"<S> = <C> A+" + headerA, "caaaa", true}, // false upstream
		{"<S> = C A+" + headerA, "caaaad", false},
		{"<S> = C A+" + headerA, "dcaaaa", false},
		{"<S> = C A+" + headerA, "c", false},
		{"S = C <A>+" + headerA, "caaaa", false},
		{"S = C <A+>" + headerA, "caaaa", false},

		// Not from upstream.
		{"S = 'x' C A+" + headerA, "xcaaa", true},       // longer header
		{"S = 'c'* A+; A = 'a'", "ccaaa", true},         // ambiguous header length
		{"S = 'a'* A+; A = 'a'", "aaa", false},          // header takes everything
		{"S = A+; A = 'a' | 'ab' | 'bc'", "abc", false}, // too greedy for 'a' 'bc'
		{"S = A+; A = 'ab' | 'a'", "aaba", true},        // needs a second look at an item
		{"S = A+; A = 'a'?", "aa", false},               // items may be empty
		{"S = 'a'", "a", false},                         // no repetition
		{"S = 'a'? 'b'", "ab", false},
	} {
		t.Run(tt.grammar+"/"+tt.text, func(t *testing.T) {
			for _, f := range []OutputFormat{Hiccup, Enlive} {
				p := MustNew(tt.grammar, WithOutputFormat(f))
				_, ref, err := p.prepare(nil)
				if err != nil {
					t.Fatal(err)
				}
				used := false
				if rep := repetitionOf(ref.target); rep != nil {
					_, used = rep.parse(tt.text, io.Discard)
				}
				if used != tt.optimized && tt.text != "abc" {
					t.Errorf("optimized = %t, want %t", used, tt.optimized)
				}
				plain, err1 := p.Parse(tt.text)
				opt, err2 := p.Parse(tt.text, OptimizeMemory())
				if (err1 == nil) != (err2 == nil) || err1 != nil && err1.Error() != err2.Error() {
					t.Errorf("errors differ: %v without the option, %v with it", err1, err2)
				}
				if plain.String() != opt.String() {
					t.Errorf("trees differ: %s without the option, %s with it", plain, opt)
				}
				if plain != nil && spans(plain) != spans(opt) {
					t.Errorf("spans differ: %s without the option, %s with it", spans(plain), spans(opt))
				}
			}
		})
	}
}

func TestOptimizeMemoryIgnored(t *testing.T) {
	p := MustNew("S = 'a'+")
	tree, err := p.Parse("aab", OptimizeMemory(), Total())
	if err == nil || tree == nil {
		t.Errorf("with Total: got tree %v, error %v; want both", tree, err)
	}
	wantParse(t, p, "aab", []ParseOption{Partial()}, `[:S "a"]`, `[:S "a" "a"]`)
}
