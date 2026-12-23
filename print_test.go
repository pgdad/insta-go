package insta

import (
	"fmt"
	"math/rand/v2"
	"testing"
)

// TestRoundTrip is round-trip-test of core_test.cljc.
func TestRoundTrip(t *testing.T) {
	for name := range coreGrammars {
		p := coreParser(t, name)
		q, err := New(p.String())
		if err != nil {
			t.Errorf("%s: %v\n%s", name, err, p)
			continue
		}
		if p.String() != q.String() {
			t.Errorf("%s: round trip changed\n%s\nto\n%s", name, p, q)
		}
	}
	p := coreParser(t, "words-and-numbers-tokens", WithAutoWhitespace(coreParser(t, "whitespace-or-comments")))
	if q, err := New(p.String()); err != nil || p.String() != q.String() {
		t.Errorf("round trip of a parser with whitespace: error %v, changed\n%s\nto\n%s", err, p, q)
	}
}

// TestRoundTripMeaning checks that the printed form of random grammars means
// the same.
func TestRoundTripMeaning(t *testing.T) {
	gen := &grammarGen{Rand: rand.New(rand.NewPCG(7, 8)), names: []string{"S", "A", "B"}, lookahead: true}
	var printable func(e *Expr) bool
	printable = func(e *Expr) bool {
		for _, k := range e.kids {
			if !printable(k) {
				return false
			}
		}
		return e.op != opRep
	}
	n := 0
	for range 1000 {
		g := gen.grammar()
		if paradoxical(g) || !printable(g[0].Expr) || !printable(g[1].Expr) || !printable(g[2].Expr) {
			continue
		}
		n++
		p := grammarOf(t, g...)
		q, err := New(p.String())
		if err != nil {
			t.Fatalf("%v\n%s", err, p)
		}
		if p.String() != q.String() {
			t.Fatalf("round trip changed\n%s\nto\n%s", p, q)
		}
		for _, text := range textsUpTo(4) {
			_, err1 := p.Parse(text)
			_, err2 := q.Parse(text)
			if (err1 == nil) != (err2 == nil) {
				t.Fatalf("%q: error %v before and %v after the round trip of %s\n%#v\n%#v", text, err1, err2, p, p.Grammar(), q.Grammar())
			}
		}
	}
	if n < 100 {
		t.Errorf("only %d grammars tested", n)
	}
}

func TestExprString(t *testing.T) {
	a, b, c := NT("a"), NT("b"), NT("c")
	for _, tt := range []struct {
		e        *Expr
		want     string
		goSyntax string
	}{
		{nil, "<nil>", `nil`},
		{Epsilon(), "ε", `insta.Epsilon()`},
		{String("x\"\\\n\t\r\f\b'é"), `"x\"\\\n\t\r\f\b'é"`, `insta.String("x\"\\\n\t\r\f\b'é")`},
		{StringCI("x"), `"x"`, `insta.StringCI("x")`},
		{Char('a'), "%x0061", `insta.Char(0x61)`},
		{CharRange('a', 0x1f600), "%x0061-1f600", `insta.CharRange(0x61, 0x1f600)`},
		{Regexp("a\"\n\t\r\f\v\\\"\\d"), `#"a\"\n\t\r\f\v\"\d"`, `insta.Regexp("a\"\n\t\r\f\v\\\"\\d")`},
		{Match("tok", nil), "tok", `insta.Match("tok", ?)`},
		{a, "a", `insta.NT("a")`},
		{Cat(a, Alt(b, c), Ord(b, c)), "a (b | c) (b / c)",
			`insta.Cat(insta.NT("a"), insta.Alt(insta.NT("b"), insta.NT("c")), insta.Ord(insta.NT("b"), insta.NT("c")))`},
		{Alt(a, Ord(b, c)), "a | (b / c)", `insta.Alt(insta.NT("a"), insta.Ord(insta.NT("b"), insta.NT("c")))`},
		{Ord(a, Alt(b, c)), "a / (b | c)", `insta.Ord(insta.NT("a"), insta.Alt(insta.NT("b"), insta.NT("c")))`},
		{Ord(a, b, c), "a / b / c", `insta.Ord(insta.NT("a"), insta.Ord(insta.NT("b"), insta.NT("c")))`},
		{Opt(Cat(a, b)), "(a b)?", `insta.Opt(insta.Cat(insta.NT("a"), insta.NT("b")))`},
		{Plus(Alt(a, b)), "(a | b)+", `insta.Plus(insta.Alt(insta.NT("a"), insta.NT("b")))`},
		{Star(Ord(a, b)), "(a / b)*", `insta.Star(insta.Ord(insta.NT("a"), insta.NT("b")))`},
		{Rep(2, 2, Cat(a, b)), "(a b){2}", `insta.Rep(2, 2, insta.Cat(insta.NT("a"), insta.NT("b")))`},
		{Rep(0, 3, a), "a{0,3}", `insta.Rep(0, 3, insta.NT("a"))`},
		{Rep(1, Unbounded, a), "a{1,}", `insta.Rep(1, -1, insta.NT("a"))`},
		{Look(Cat(a, b)), "&(a b)", `insta.Look(insta.Cat(insta.NT("a"), insta.NT("b")))`},
		{Neg(a), "!a", `insta.Neg(insta.NT("a"))`},
		{Hide(Alt(a, b)), "<a | b>", `insta.Hide(insta.Alt(insta.NT("a"), insta.NT("b")))`},
		{Star(Hide(Cat(a, b))), "<a b>*", `insta.Star(insta.Hide(insta.Cat(insta.NT("a"), insta.NT("b"))))`},
		{HideTag(Hide(a)), "<a>", `insta.HideTag(insta.Hide(insta.NT("a")))`},
		{Opt(Star(a)), "a*?", `insta.Opt(insta.Star(insta.NT("a")))`},
		// Lookahead binds less tightly than a suffix, and does not nest.
		{Look(Opt(a)), "&a?", `insta.Look(insta.Opt(insta.NT("a")))`},
		{Opt(Look(a)), "(&a)?", `insta.Opt(insta.Look(insta.NT("a")))`},
		{Star(Neg(a)), "(!a)*", `insta.Star(insta.Neg(insta.NT("a")))`},
		{Neg(Neg(a)), "!(!a)", `insta.Neg(insta.Neg(insta.NT("a")))`},
		{Look(Neg(a)), "&(!a)", `insta.Look(insta.Neg(insta.NT("a")))`},
	} {
		if got := tt.e.String(); got != tt.want {
			t.Errorf("String: got %s, want %s", got, tt.want)
		}
		if got := fmt.Sprintf("%#v", tt.e); got != tt.goSyntax {
			t.Errorf("GoString:\ngot  %s\nwant %s", got, tt.goSyntax)
		}
	}
	defer func() {
		if recover() == nil {
			t.Error("unknown expression kind: want a panic")
		}
	}()
	_ = (&Expr{op: 99}).String()
}

func TestGrammarString(t *testing.T) {
	g := Grammar{{"S", NT("A")}, {"A", HideTag(String("a"))}, {"N", nil}}
	if got, want := g.String(), "S = A\n<A> = \"a\"\nN = <nil>"; got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	// The parser prints its start rule first.
	p := MustNew("A = 'a'; S = A; B = 'b'", WithStart("S"))
	if got, want := p.String(), "S = A\nA = \"a\"\nB = \"b\""; got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestLongFlatTree(t *testing.T) {
	// print-test of core_test.cljc: more than 32 children after a prefix.
	want := `"x"`
	for range 33 {
		want += ` "a"`
	}
	text := "x"
	for range 33 {
		text += "a"
	}
	wantParses(t, MustNew("S = 'x' 'a'*"), text, nil, "[:S "+want+"]")
	wantParses(t, MustNew("<S> = 'x' 'a'*"), text, nil, "("+want+")")
	wantParses(t, MustNew("<S> = <'('> T <')'>; T = 'x' 'a'*", WithOutputFormat(Enlive)), "("+text+")", nil,
		"({:tag :T, :content ("+want+")})")
}
