package insta

import (
	"strings"
	"testing"
)

const jsonGrammar = `
	<json>  = <ws> value <ws>
	<value> = object | array | string | number | true | false | null
	object  = <'{'> <ws> (pair (<ws> <','> <ws> pair)*)? <ws> <'}'>
	pair    = string <ws> <':'> <ws> value
	array   = <'['> <ws> (value (<ws> <','> <ws> value)*)? <ws> <']'>
	string  = <'"'> #'[^"\\]*(?:\\.[^"\\]*)*' <'"'>
	number  = #'-?[0-9]+(?:\.[0-9]+)?(?:[eE][-+]?[0-9]+)?'
	true    = 'true'
	false   = 'false'
	null    = 'null'
	ws      = #'\s*'`

// scalable lists grammars that should take linear time, with a function that
// makes a text whose length is proportional to n.
var scalable = []struct {
	name, grammar string
	text          func(n int) string
	opts          []ParseOption
}{
	{"Repetition", "S = 'a'*", repeated("a"), nil},
	{"RepetitionOptimized", "S = 'a'*", repeated("a"), []ParseOption{OptimizeMemory()}},
	{"Header", "S = 'x' A*; A = 'a'", func(n int) string { return "x" + strings.Repeat("a", n) }, nil},
	{"HeaderOptimized", "S = 'x' A*; A = 'a'", func(n int) string { return "x" + strings.Repeat("a", n) },
		[]ParseOption{OptimizeMemory()}},
	{"NestedRepetition", "S = AB*; AB = A B; A = 'a'+; B = 'b'+", repeated("aabb"), nil},
	{"RightRecursion", "S = 'a' S | ε", repeated("a"), nil},
	{"LeftRecursion", "S = S 'a' | ε", repeated("a"), nil},
	{"SplicedLeftRecursion", "S = L; <L> = L 'a' | ε", repeated("a"), nil},
	{"Lookahead", "S = (!'b' #'.')*", repeated("a"), nil},
	{"OrderedChoice", "S = (A / B)*; A = 'ax'; B = 'a'", repeated("aax"), nil},
	{"HiddenAmbiguity", "S = (<ws> 'a' <ws>)*; ws = ' '*", repeated("a  "), nil},
	{"Arithmetic", coreGrammars["arithmetic"], func(n int) string { return "1" + strings.Repeat("+2*(3-4)/5", n) }, nil},
	{"JSON", jsonGrammar, func(n int) string {
		return "[0" + strings.Repeat(`, {"key": [1, -2.5e3, true, null], "text": "a \"b\" c"}`, n) + "]"
	}, nil},
}

func repeated(s string) func(int) string {
	return func(n int) string { return strings.Repeat(s, n) }
}

func BenchmarkParse(b *testing.B) {
	for _, bm := range scalable {
		b.Run(bm.name, func(b *testing.B) {
			p := MustNew(bm.grammar)
			text := bm.text(1)
			text = bm.text(10000 / len(text))
			b.SetBytes(int64(len(text)))
			b.ReportAllocs()
			for b.Loop() {
				if _, err := p.Parse(text, bm.opts...); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkAmbiguous(b *testing.B) {
	// A cubic grammar with an astronomical number of parses.
	p := MustNew("S = S S | S S S | 'b'")
	text := strings.Repeat("b", 50)
	b.Run("first", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			Must(p.Parse(text))
		}
	})
	b.Run("reject", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := p.Parse(text + "x"); err == nil {
				b.Fatal("no error")
			}
		}
	})
	b.Run("all", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if trees := Must(p.ParseAll(text[:9])); len(trees) != 12925 {
				b.Fatalf("got %d parses", len(trees))
			}
		}
	})
}

func BenchmarkNew(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		MustNew(jsonGrammar)
	}
}

// TestLinearGrowth checks that twice the input takes about twice the work. It
// counts allocations, which unlike time do not depend on the machine.
func TestLinearGrowth(t *testing.T) {
	for _, tt := range scalable {
		t.Run(tt.name, func(t *testing.T) {
			p := MustNew(tt.grammar)
			allocs := func(n int, suffix string, fail bool) float64 {
				text := tt.text(n) + suffix
				return testing.AllocsPerRun(1, func() {
					if _, err := p.Parse(text, tt.opts...); (err != nil) != fail {
						t.Errorf("n = %d: unexpected error %v", n, err)
					}
				})
			}
			const n = 500
			for _, fail := range []bool{false, true} {
				suffix := ""
				if fail {
					suffix = "?"
					if tt.name == "Lookahead" {
						suffix = "b"
					}
				}
				once, twice := allocs(n, suffix, fail), allocs(2*n, suffix, fail)
				if ratio := twice / once; ratio < 1.5 || ratio > 2.3 {
					t.Errorf("%.0f allocations for n = %d and %.0f for %d; ratio %.2f, want about 2 (failure: %t)",
						once, n, twice, 2*n, ratio, fail)
				}
			}
		})
	}
}
