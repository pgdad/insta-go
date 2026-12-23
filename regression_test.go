package insta

import (
	"strings"
	"testing"
)

func TestNegationOrder(t *testing.T) {
	// A negative lookahead must wait until all alternatives of an ordered
	// choice were tried, no matter who asked for them first.
	for _, g := range []string{
		"S = !X 'a' | X 'c'; X = 'x' / 'a'",
		"S = X 'c' | !X 'a'; X = 'x' / 'a'",
		"S = !X 'a' | X 'c'; X = 'x' / 'y' / 'z' / 'a'",
		"S = !X 'a' | X 'c'; X = !Y 'a'; Y = 'x' / 'b'",
		"S = !(N 'a') 'a' | !N 'b'; N = !'c'",
		"S = !N 'b' | !(N 'a') 'a'; N = !'c'",
	} {
		wantParses(t, MustNew(g), "a", nil)
	}
	for _, g := range []string{
		"S = !X 'a' | X 'c'; X = !Y 'a' | Y 'c'; Y = 'x' / 'a'",
		"S = !X 'a' | X 'c'; X = !Y 'a' | Y 'c'; Y = !Z 'a' | Z 'c'; Z = 'x' / 'b'",
	} {
		wantParses(t, MustNew(g), "a", nil, `[:S "a"]`)
	}
}

// The rules need each other's negation, but never at the same position, so this
// is not a paradox.
func TestNegationRecursion(t *testing.T) {
	p := grammarOf(t,
		Rule{"S", Opt(Cat(Plus(NT("B")), Neg(NT("A"))))},
		Rule{"A", Look(Neg(Cat(NT("S"), String("b"), NT("B"))))},
		Rule{"B", Ord(Rep(2, Unbounded, Plus(String("a"))), Cat(String("a"), Alt(String("b"), NT("A"))))})
	wantParses(t, p, "aaaa", nil)
}

// TestNoLostParses has grammars where one alternative brings up a parse that is
// known already before it brings up a new one.
func TestNoLostParses(t *testing.T) {
	for _, g := range []string{
		"S = 'b'? / ('b' 'a' | A?); A = 'a'*",
		"S = 'b'? / (A? | 'b' 'a'); A = 'a'*",
		"S = 'b'? | ('b' 'a' | A?); A = 'a'*",
		"S = 'b'? / X; <X> = A?; A = 'a'*",
		"S = 'b'? / X; <X> = Y? 'b'?; <Y> = Z | 'b'; <Z> = 'b'? / A; A = 'a'*",
	} {
		wantParses(t, MustNew(g), "", nil, `[:S]`, `[:S [:A]]`)
	}
	// It must still terminate if a dead end has infinitely many results.
	for _, g := range []string{
		"S = 'a' | D 'z'; D = D | 'a'",
		"S = 'a' | D 'z'; D = (D | 'a')+",
		"S = 'a' | &D 'a'; D = D | 'a'",
		"S = 'a' | !D 'a'; D = D | 'a'",
	} {
		wantParses(t, MustNew(g), "a", nil, `[:S "a"]`)
	}
	wantParses(t, MustNew("S = 'a' | <D>; D = D | 'a'"), "a", nil, `[:S "a"]`, `[:S]`)
	wantParses(t, grammarOf(t,
		Rule{"S", Alt(String("a"), Cat(Rep(1, 2, NT("D")), String("z")), Cat(Rep(1, Unbounded, NT("D")), String("z")))},
		Rule{"D", Alt(NT("D"), String("a"))}), "a", nil, `[:S "a"]`)
}

// Comments in a grammar with a syntax error once made for exponential time.
func TestCommentsInBadGrammar(t *testing.T) {
	for _, g := range []string{
		"S = " + strings.Repeat("'a' (*x*) ", 200) + ")",
		"S = " + strings.Repeat("'a' (*x*) | (*y*)", 200) + ")",
		strings.Repeat("S = 'a' (*x*) ; (*y*)\n", 200) + ")",
	} {
		if p, err := New(g); err == nil {
			t.Errorf("no error; parser is %s", p)
		}
	}
}

// Items or headers with infinitely many parses used to cause an endless loop.
func TestOptimizeMemoryInfiniteAmbiguity(t *testing.T) {
	for _, g := range []string{
		"S = A+; A = A | 'a'",
		"S = 'a' A*; A = A | 'a'",
		"S = A 'a'+; A = A | 'a'",
		"S = A B 'a'+; A = A | 'a'; B = ε",
		"S = A*; A = A | 'a'",
	} {
		p := MustNew(g)
		wantParses(t, p, "ab", nil)
		tree, err := p.Parse("aaa", OptimizeMemory())
		if err != nil || tree.Text() != "aaa" {
			t.Errorf("%s: got %s, error %v", g, tree, err)
		}
	}
}

func TestRegexpPrintsParsable(t *testing.T) {
	for _, pattern := range []string{`"`, `\"`, `'`, `\'`, "\n", "\\\n", "\\\t", `\\`, `\\"`, `[^"'\\]`} {
		p := grammarOf(t, Rule{"S", Regexp(pattern)})
		q, err := New(p.String())
		if err != nil {
			t.Errorf("%q: %v", pattern, err)
			continue
		}
		for _, text := range []string{`"`, `'`, `\`, "\n", "\t", `\"`} {
			_, err1 := p.Parse(text)
			_, err2 := q.Parse(text)
			if (err1 == nil) != (err2 == nil) {
				t.Errorf("%q on %q: error %v before and %v after the round trip", pattern, text, err1, err2)
			}
		}
	}
}

// The following were found by comparison with the original
// instaparse; see TestDifferential.

func TestEqualRegexpsInSequence(t *testing.T) {
	p := MustNew(`S = #'b*' #'b*'`)
	tree, err := p.Parse("ab", Total())
	const wantErr = `parse error at line 1, column 1: expected #"b*" (followed by end-of-string)`
	if err == nil || err.Error() != wantErr {
		t.Errorf("got error  %v\nwant error %s", err, wantErr)
	}
	const want = `[:S "" [:instaparse/failure "ab"]]`
	if got := tree.String(); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestPrintLookaheadOperand(t *testing.T) {
	for _, grammar := range []string{
		`S = (&"a")*`,
		`S = (!"a")+`,
		`S = (!"a")?`,
		`S = &(!"a")`,
		`S = !(!"a" "b")`,
		`S = &"a"+ !"b" <!"c">`,
	} {
		p := MustNew(grammar)
		if got := p.String(); got != grammar {
			t.Errorf("got  %s\nwant %s", got, grammar)
		}
	}
}
