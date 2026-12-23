package insta

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// TestCombinatorGrammars is testing-grammars of instaparse's grammars.cljc.
func TestCombinatorGrammars(t *testing.T) {
	s, nt := String, NT
	r := func(name string, e *Expr) Rule { return Rule{name, e} }
	ab := r("ab", Plus(Alt(s("a"), s("b"))))
	aOrSa := Alt(Cat(nt("s"), s("a")), s("a"))
	expr := func(sum bool) Grammar { // the shape of grammars 60 and 64
		value := r("Value", Alt(Regexp("[0-9]+"), Cat(s("("), nt("Expr"), s(")"))))
		product := r("Product", Cat(nt("Expr"), Star(Cat(Alt(s("*"), s("/")), nt("Expr")))))
		sumRule := r("Sum", Cat(nt("Expr"), Star(Cat(Alt(s("+"), s("-")), nt("Expr")))))
		if sum {
			return Grammar{r("Expr", Ord(nt("Product"), nt("Sum"), nt("Value"))), product, sumRule, value}
		}
		return Grammar{r("Expr", HideTag(Alt(nt("Product"), Cat(Neg(nt("Product")), nt("Sum")),
			Cat(Neg(nt("Product")), Neg(nt("Sum")), nt("Value"))))), product, sumRule, value}
	}

	type parses map[string][]string // expected parses by text
	for _, tt := range []struct {
		name   string
		g      Grammar
		parses parses
	}{
		{"1", Grammar{r("s", Alt(s("a"), s("aa"), s("aaa")))}, parses{
			"a": {`[:s "a"]`}, "aa": {`[:s "aa"]`}, "aaa": {`[:s "aaa"]`}, "b": nil}},
		{"2", Grammar{r("s", Alt(s("a"), s("b")))}, parses{"b": {`[:s "b"]`}}},
		{"3", Grammar{r("s", Alt(Cat(s("a"), nt("s")), Epsilon()))}, parses{
			"aaaaa": {`[:s "a" [:s "a" [:s "a" [:s "a" [:s "a" [:s]]]]]]`}}},
		{"4", Grammar{r("x", Cat(s("a"), nt("y"))), r("y", s("b"))}, parses{"ab": {`[:x "a" [:y "b"]]`}}},
		{"5", Grammar{r("s", Cat(s("a"), s("b"), s("c")))}, parses{"abc": {`[:s "a" "b" "c"]`}}},
		{"6", Grammar{r("s", Alt(Cat(s("a"), nt("s")), s("a")))}, parses{"aaaa": {`[:s "a" [:s "a" [:s "a" [:s "a"]]]]`}}},
		{"8", Grammar{r("s", Alt(Cat(s("a"), nt("s"), Epsilon()), s("a")))}, parses{
			"aaaaa": {`[:s "a" [:s "a" [:s "a" [:s "a" [:s "a"]]]]]`}}},
		{"9", Grammar{r("s", Alt(Cat(s("a"), nt("s")), Cat(s("b"), nt("s")), Epsilon()))}, parses{
			"bbb": {`[:s "b" [:s "b" [:s "b" [:s]]]]`}}},
		{"10", Grammar{r("s", Alt(Cat(nt("s"), s("a")), Cat(nt("s"), s("b")), Epsilon()))}, parses{
			"aaaa": {`[:s [:s [:s [:s [:s] "a"] "a"] "a"] "a"]`}, "bb": {`[:s [:s [:s] "b"] "b"]`}}},
		{"11", Grammar{r("s", aOrSa)}, parses{"aaaa": {`[:s [:s [:s [:s "a"] "a"] "a"] "a"]`}}},
		{"12", Grammar{r("s", Alt(nt("a"), nt("a"), nt("a"))), r("a", aOrSa)}, parses{
			"aaa": {`[:s [:a [:s [:a [:s [:a "a"]] "a"]] "a"]]`}}},
		{"13", Grammar{r("s", nt("a")), r("a", aOrSa)}, parses{"aaa": {`[:s [:a [:s [:a [:s [:a "a"]] "a"]] "a"]]`}}},
		{"amb", Grammar{r("s", Alt(s("b"), Cat(nt("s"), nt("s")), Cat(nt("s"), nt("s"), nt("s"))))}, parses{
			"b":  {`[:s "b"]`},
			"bb": {`[:s [:s "b"] [:s "b"]]`},
			"bbb": {`[:s [:s "b"] [:s [:s "b"] [:s "b"]]]`, `[:s [:s "b"] [:s "b"] [:s "b"]]`,
				`[:s [:s [:s "b"] [:s "b"]] [:s "b"]]`},
			"bbbb": {
				`[:s [:s "b"] [:s [:s "b"] [:s [:s "b"] [:s "b"]]]]`,
				`[:s [:s [:s "b"] [:s "b"]] [:s "b"] [:s "b"]]`,
				`[:s [:s [:s "b"] [:s [:s "b"] [:s "b"]]] [:s "b"]]`,
				`[:s [:s "b"] [:s [:s "b"] [:s "b"]] [:s "b"]]`,
				`[:s [:s "b"] [:s "b"] [:s [:s "b"] [:s "b"]]]`,
				`[:s [:s [:s "b"] [:s "b"]] [:s [:s "b"] [:s "b"]]]`,
				`[:s [:s "b"] [:s [:s "b"] [:s "b"] [:s "b"]]]`,
				`[:s [:s [:s "b"] [:s "b"] [:s "b"]] [:s "b"]]`,
				`[:s [:s [:s [:s "b"] [:s "b"]] [:s "b"]] [:s "b"]]`,
				`[:s [:s "b"] [:s [:s [:s "b"] [:s "b"]] [:s "b"]]]`}}},
		{"paren", Grammar{r("s", Alt(Cat(s("("), s(")")), Cat(s("("), nt("s"), s(")")), Cat(nt("s"), nt("s"))))}, parses{
			"(()())()": {`[:s [:s "(" [:s [:s "(" ")"] [:s "(" ")"]] ")"] [:s "(" ")"]]`}}},
		{"non-ll", Grammar{r("s", Alt(nt("a"), nt("b"))),
			r("a", Alt(Cat(s("a"), nt("a"), s("b")), Epsilon())),
			r("b", Alt(Cat(s("a"), nt("b"), s("bb")), Epsilon()))}, parses{
			"aabb": {`[:s [:a "a" [:a "a" [:a] "b"] "b"]]`}, "aabbb": nil,
			"aabbbb": {`[:s [:b "a" [:b "a" [:b] "bb"] "bb"]]`}}},
		{"14", Grammar{r("s", Cat(Opt(s("a")), s("b")))}, parses{"b": {`[:s "b"]`}, "ab": {`[:s "a" "b"]`}}},
		{"15", Grammar{r("s", Cat(Opt(s("a")), Opt(s("b"))))}, parses{
			"ab": {`[:s "a" "b"]`}, "b": {`[:s "b"]`}, "a": {`[:s "a"]`}, "": {`[:s]`}}},
		{"16", Grammar{r("s", Plus(s("a")))}, parses{"aaaa": {`[:s "a" "a" "a" "a"]`}, "": nil}},
		{"17", Grammar{r("s", Cat(Plus(s("a")), s("b")))}, parses{"aaaab": {`[:s "a" "a" "a" "a" "b"]`}, "b": nil}},
		{"18", Grammar{r("s", Cat(Plus(s("a")), s("a")))}, parses{"aaaa": {`[:s "a" "a" "a" "a"]`}, "a": nil}},
		{"19", Grammar{r("s", Cat(s("a"), Plus(Alt(s("b"), s("c")))))}, parses{"abbcbc": {`[:s "a" "b" "b" "c" "b" "c"]`}}},
		{"20", Grammar{r("s", Cat(s("a"), Plus(Cat(s("b"), s("c")))))}, parses{
			"abcbcbc": {`[:s "a" "b" "c" "b" "c" "b" "c"]`}, "a": nil}},
		{"21", Grammar{r("s", Cat(s("a"), Plus(Alt(s("b"), s("c"))), s("b")))}, parses{
			"abcb": {`[:s "a" "b" "c" "b"]`}, "ab": nil}},
		{"22", Grammar{r("s", Star(s("a")))}, parses{"": {`[:s]`}, "aaa": {`[:s "a" "a" "a"]`}}},
		{"23", Grammar{r("s", Cat(Star(s("a")), s("b")))}, parses{"b": {`[:s "b"]`}, "aab": {`[:s "a" "a" "b"]`}}},
		{"24", Grammar{r("s", Cat(Star(s("a")), s("a")))}, parses{"a": {`[:s "a"]`}, "aaa": {`[:s "a" "a" "a"]`}}},
		{"25", Grammar{r("s", Cat(s("a"), Star(Alt(s("b"), s("c")))))}, parses{"a": {`[:s "a"]`}, "abbc": {`[:s "a" "b" "b" "c"]`}}},
		{"26", Grammar{r("s", Cat(s("a"), Star(Cat(s("b"), s("c")))))}, parses{"a": {`[:s "a"]`}, "abc": {`[:s "a" "b" "c"]`}}},
		{"27", Grammar{r("s", Cat(s("a"), Star(Alt(s("b"), s("c"))), s("b")))}, parses{"ab": {`[:s "a" "b"]`}, "ac": nil}},
		{"28", Grammar{r("s", Regexp("a[0-9]b+c"))}, parses{"a4bbbc": {`[:s "a4bbbc"]`}}},
		{"29", Grammar{r("s", Plus(Opt(s("a"))))}, parses{"aaaaa": {`[:s "a" "a" "a" "a" "a"]`}, "": {`[:s]`}}},
		{"30", Grammar{r("s", Alt(nt("a"), nt("b"))), r("a", Plus(Cat(s("a"), s("b")))), r("b", Plus(Cat(s("a"), s("b"))))}, parses{
			"ababab": {`[:s [:b "a" "b" "a" "b" "a" "b"]]`, `[:s [:a "a" "b" "a" "b" "a" "b"]]`}}},
		{"33 fail", Grammar{r("s", Alt(Cat(nt("s"), nt("s")), Epsilon()))}, parses{"0000": nil}},
		{"34 fail", Grammar{r("s", Alt(nt("s"), Epsilon()))}, parses{"0000": nil}},
		{"35 fail", Grammar{r("s", Opt(Cat(nt("s"), nt("s"))))}, parses{"0000": nil}},
		{"36", Grammar{r("s", Cat(Opt(nt("s")), nt("s")))}, parses{"0000": nil, "": nil}},
		{"37", Grammar{r("s", Cat(nt("s"), Opt(nt("s"))))}, parses{"0000": nil, "": nil}},
		{"38", Grammar{r("s", Regexp("a[0-9](bc)+"))}, parses{"a2bcbc": {`[:s "a2bcbc"]`}}},
		{"39", Grammar{r("s", Cat(s("0"), Hide(s("1")), s("2")))}, parses{"012": {`[:s "0" "2"]`}}},
		{"40", Grammar{r("s", nt("aa")), r("aa", HideTag(Alt(Epsilon(), Cat(s("a"), nt("aa")))))}, parses{"aaa": {`[:s "a" "a" "a"]`}}},
		{"41", Grammar{r("s", Cat(s("b"), Plus(s("a"))))}, parses{"baaaa": {`[:s "b" "a" "a" "a" "a"]`}, "b": nil}},
		{"42", Grammar{r("s", Cat(s("b"), Star(s("a"))))}, parses{"baaaa": {`[:s "b" "a" "a" "a" "a"]`}, "b": {`[:s "b"]`}}},
		{"44", Grammar{r("s", Cat(Look(s("ab")), nt("ab"))), ab}, parses{"abbab": {`[:s [:ab "a" "b" "b" "a" "b"]]`}, "bbab": nil}},
		{"45", Grammar{r("s", Cat(nt("ab"), Look(s("ab")))), ab}, parses{"babaab": nil}},
		{"46", Grammar{r("s", Cat(nt("ab"), Look(Epsilon()))), ab}, parses{"babaab": {`[:s [:ab "b" "a" "b" "a" "a" "b"]]`}}},
		{"47", Grammar{r("s", Cat(Neg(s("ab")), nt("ab"))), ab}, parses{"babaab": {`[:s [:ab "b" "a" "b" "a" "a" "b"]]`}, "abbab": nil}},
		{"48", Grammar{r("s", Cat(nt("ab"), Neg(s("ab")))), ab}, parses{"abab": {`[:s [:ab "a" "b" "a" "b"]]`}}},
		{"49", Grammar{r("s", Cat(nt("ab"), Neg(Epsilon()))), ab}, parses{"ababa": nil}},
		{"50", Grammar{r("s", Alt(Cat(s("a"), nt("s"), s("a")), s("a")))}, parses{"aaa": {`[:s "a" [:s "a"] "a"]`}, "aa": nil}},
		{"51", Grammar{r("s", HideTag(Alt(Cat(s("a"), nt("s"), s("a")), s("a"))))}, parses{"aaa": {`("a" "a" "a")`}}},
		{"52", Grammar{r("s", HideTag(Alt(Cat(s("a"), nt("s"), s("b")), s("a"))))}, parses{"aab": {`("a" "a" "b")`}}},
		{"53", Grammar{r("s", HideTag(Alt(Cat(s("a"), nt("s"), s("a")), s("b"))))}, parses{"aba": {`("a" "b" "a")`}}},
		{"54", Grammar{r("s", Cat(s("a"), Star(s("aa"))))}, parses{"aaa": {`[:s "a" "aa"]`}}},
		{"55", Grammar{r("s", Alt(Cat(s("a"), nt("s"), Opt(s("a"))), s("a")))}, parses{
			"aaa": {`[:s "a" [:s "a"] "a"]`, `[:s "a" [:s "a" [:s "a"]]]`}}},
		{"56", Grammar{r("s", Alt(s("a"), Cat(s("a"), nt("s"), s("a"))))}, parses{"aaa": {`[:s "a" [:s "a"] "a"]`}}},
		{"57", Grammar{r("s", Ord(Plus(s("aa")), Plus(s("a"))))}, parses{
			"aaaa": {`[:s "aa" "aa"]`, `[:s "a" "a" "a" "a"]`}, "aaaaa": {`[:s "a" "a" "a" "a" "a"]`}}},
		{"58", Grammar{r("s", Cat(Ord(Plus(s("aa")), Plus(s("a"))), s("b")))}, parses{
			"aaaab": {`[:s "aa" "aa" "b"]`, `[:s "a" "a" "a" "a" "b"]`}, "aaaaab": {`[:s "a" "a" "a" "a" "a" "b"]`}}},
		{"59", Grammar{
			r("S", Cat(Look(Cat(nt("A"), s("c"))), Plus(s("a")), nt("B"), Neg(Ord(s("a"), s("b"), s("c"))))),
			r("A", Cat(s("a"), Opt(nt("A")), s("b"))),
			r("B", HideTag(Cat(s("b"), Opt(nt("B")), s("c"))))}, parses{
			"aaabbbccc": {`[:S "a" "a" "a" "b" "b" "b" "c" "c" "c"]`}, "aabbbccc": nil}},
		{"65", Grammar{r("s", Cat(Alt(Plus(s("aa")), Cat(Neg(Plus(s("aa"))), Plus(s("a")))), s("b")))}, parses{
			"aaaab": {`[:s "aa" "aa" "b"]`}, "aaaaab": nil}},
		{"67", Grammar{r("s", Cat(Neg(nt("s")), s("0")))}, parses{"0": {`[:s "0"]`}}},
		{"68", Grammar{r("s", Cat(Neg(nt("a")), s("0"))), r("a", Neg(nt("s")))}, parses{"0": nil}},
		{"69", Grammar{r("s", Cat(Neg(nt("a")), s("abc"))), r("a", Cat(Neg(s("b")), s("c")))}, parses{"abc": {`[:s "abc"]`}}},
		{"70", Grammar{r("s", Cat(Neg(nt("a")), s("abc"))), r("a", Cat(Neg(s("b")), s("a")))}, parses{"abc": nil}},
		{"60 fail", expr(true), parses{"1+": nil}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := grammarOf(t, tt.g...)
			for text, want := range tt.parses {
				wantParses(t, p, text, nil, want...)
			}
		})
	}

	// These have infinitely many parses, or an unspecified first one.
	equal := Grammar{r("equal", Alt(Cat(s("0"), nt("equal"), s("1")), Cat(s("1"), nt("equal"), s("0")),
		Cat(nt("equal"), nt("equal")), Epsilon()))}
	for _, tt := range []struct {
		name, text string
		g          Grammar
	}{
		{"31", "00110110", equal},
		{"32", "0000", Grammar{r("s", Alt(s("0"), Cat(nt("s"), nt("s")), Epsilon()))}},
		{"33", "", Grammar{r("s", Alt(Cat(nt("s"), nt("s")), Epsilon()))}},
		{"34", "", Grammar{r("s", Alt(nt("s"), Epsilon()))}},
		{"35", "", Grammar{r("s", Opt(Cat(nt("s"), nt("s"))))}},
		{"60", "1+2*(3-4)", expr(true)},
		{"61", "[0-9]+*[0-9]+", Grammar{r("Expr", Alt(nt("Product"), nt("Value"))),
			r("Product", Cat(nt("Expr"), Star(Cat(Alt(s("*"), s("/")), nt("Expr"))))),
			r("Value", Alt(s("[0-9]+"), Cat(s("("), nt("Expr"), s(")"))))}},
		{"62", "000", Grammar{r("Expr", Alt(nt("Product"), s("0"))), r("Product", Plus(nt("Expr")))}},
		{"63", "0", Grammar{r("Expr", Alt(nt("Expr"), s("0")))}},
		{"64", "1*2", expr(false)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := grammarOf(t, tt.g...)
			n := 0
			for tree, err := range p.Parses(tt.text) {
				if err != nil {
					t.Fatal(err)
				}
				if tree.Text() != tt.text {
					t.Errorf("tree %s does not contain the text %q", tree, tt.text)
				}
				if n++; n == 10 {
					break
				}
			}
		})
	}

	// Upstream has (count (parses equal-zeros-ones :equal "00110110")) = 448.
	p := grammarOf(t,
		r("equal", Opt(Alt(Cat(nt("zero"), nt("one")), Cat(nt("one"), nt("zero"))))),
		r("zero", Alt(Cat(s("0"), nt("equal")), Cat(nt("equal"), s("0")))),
		r("one", Alt(Cat(s("1"), nt("equal")), Cat(nt("equal"), s("1")))))
	if trees, err := p.ParseAll("00110110"); err != nil || len(trees) != 448 {
		t.Errorf("equal-zeros-ones: got %d parses, error %v; want 448", len(trees), err)
	}
	// Upstream defines grammar66, s = !s, but does not test it. It only
	// has to terminate.
	_, _ = grammarOf(t, r("s", Neg(nt("s")))).Parse("0")
}

func TestEpsilonSimplification(t *testing.T) {
	a, b, eps := String("a"), String("b"), Epsilon()
	for _, tt := range []struct {
		name string
		e    *Expr
		want string
	}{
		{`String("")`, String(""), "ε"},
		{`StringCI("")`, StringCI(""), "ε"},
		{`Regexp("")`, Regexp(""), "ε"},
		{"Opt", Opt(eps), "ε"},
		{"Plus", Plus(eps), "ε"},
		{"Star", Star(eps), "ε"},
		{"Rep", Rep(2, 3, eps), "ε"},
		{"Cat()", Cat(), "ε"},
		{"Cat(ε, ε)", Cat(eps, eps), "ε"},
		{"Cat(ε, a, ε)", Cat(eps, a, eps), `"a"`},
		{"Cat(ε, a, ε, b)", Cat(eps, a, eps, b), `"a" "b"`},
		{"Alt()", Alt(), "ε"},
		{"Alt(ε, ε)", Alt(eps, eps), "ε"},
		{"Alt(a)", Alt(a), `"a"`},
		{"Alt(a, ε)", Alt(a, eps), `"a" | ε`},
		{"Ord()", Ord(), "ε"},
		{"Ord(a)", Ord(a), `"a"`},
		{"Ord(ε, ε)", Ord(eps, eps), "ε"},
		{"Ord(ε, ε, a)", Ord(eps, eps, a), `ε / "a"`},
		{"Ord(a, ε)", Ord(a, eps), `"a" / ε`},
		{"Ord(a, b, ε)", Ord(a, b, eps), `"a" / "b" / ε`},
		{"Look(ε)", Look(eps), "&ε"},
		{"Neg(ε)", Neg(eps), "!ε"},
		{"Opt(Hide(ε))", Opt(Hide(eps)), "<ε>?"},
	} {
		if got := tt.e.String(); got != tt.want {
			t.Errorf("%s: got %s, want %s", tt.name, got, tt.want)
		}
	}
	if Epsilon().hide || Epsilon().hideTag {
		t.Error("the shared epsilon was modified")
	}
}

func TestHide(t *testing.T) {
	if Hide(nil) != nil || HideTag(nil) != nil {
		t.Error("hiding nil: want nil")
	}
	a := String("a")
	if Hide(a); a.hide {
		t.Error("Hide modified its argument")
	}
	if HideTag(a); a.hideTag {
		t.Error("HideTag modified its argument")
	}
	// The same expression in a hidden and a plain form.
	wantParses(t, grammarOf(t, Rule{"S", Cat(a, Hide(a), a)}, Rule{"T", Hide(a)}), "aaa", nil, `[:S "a" "a"]`)
	wantParses(t, grammarOf(t, Rule{"S", Hide(a)}), "a", nil, `[:S]`)
	wantParses(t, grammarOf(t, Rule{"S", HideTag(Hide(a))}), "a", nil, `()`)
	wantParses(t, grammarOf(t, Rule{"S", Cat(Hide(NT("A")), NT("B"))}, Rule{"A", a}, Rule{"B", HideTag(a)}), "aa", nil, `[:S "a"]`)
}

func TestRep(t *testing.T) {
	a, optA := String("a"), Opt(String("a"))
	as := func(n int) string {
		if n == 0 {
			return "[:S]"
		}
		return "[:S" + strings.Repeat(` "a"`, n) + "]"
	}
	for _, tt := range []struct {
		name     string
		min, max int
		item     *Expr
		lo, hi   int // which numbers of "a" match, up to 6
	}{
		{"zero", 0, 0, a, 0, 0},
		{"0-1", 0, 1, a, 0, 1},
		{"0-3", 0, 3, a, 0, 3},
		{"1", 1, 1, a, 1, 1},
		{"3", 3, 3, a, 3, 3},
		{"2-4", 2, 4, a, 2, 4},
		{"0-", 0, Unbounded, a, 0, 6},
		{"1-", 1, Unbounded, a, 1, 6},
		{"4-", 4, Unbounded, a, 4, 6},
		{"empty 0", 0, 0, optA, 0, 0},
		{"empty 3", 3, 3, optA, 0, 3},
		{"empty 1-2", 1, 2, optA, 0, 2},
		{"empty 0-", 0, Unbounded, optA, 0, 6},
		{"empty 3-", 3, Unbounded, optA, 0, 6},
		{"nested", 2, 2, Rep(1, 2, a), 2, 4},
		{"nested unbounded", 2, Unbounded, Rep(1, Unbounded, a), 2, 6},
		{"nested star", 2, 3, Star(a), 0, 6},
		{"star of nothing", 0, Unbounded, Star(optA), 0, 6},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := grammarOf(t, Rule{"S", Rep(tt.min, tt.max, tt.item)})
			// The same, but where the result need not be at the end.
			q := grammarOf(t, Rule{"S", Cat(Rep(tt.min, tt.max, tt.item), Hide(String("b")))})
			for n := range 7 {
				var want []string
				if tt.lo <= n && n <= tt.hi {
					want = []string{as(n)}
				}
				wantParses(t, p, strings.Repeat("a", n), nil, want...)
				wantParses(t, q, strings.Repeat("a", n)+"b", nil, want...)
			}
		})
	}
	// Repetitions of an empty node do show up if the count is bounded.
	p := grammarOf(t, Rule{"S", Rep(2, 2, NT("A"))}, Rule{"A", Opt(String("a"))})
	wantParses(t, p, "", nil, `[:S [:A] [:A]]`)
	wantParses(t, p, "a", nil, `[:S [:A "a"] [:A]]`, `[:S [:A] [:A "a"]]`)
}

func TestFoldedStrings(t *testing.T) {
	const kelvin, longS = "\u212a", "ſ"
	if len(kelvin) == len("k") {
		t.Fatal("the point of this test is that the lengths differ")
	}
	for _, tt := range []struct {
		lit, text string
		ok        bool
	}{
		{"abc", "aBC", true},
		{"ABC", "abc", true},
		{"abc", "ab", false},
		{"abc", "abd", false},
		{"abc", "", false},
		{"k", "K", true},
		{"k", kelvin, true},
		{"K", kelvin, true},
		{kelvin, "k", true},
		{kelvin, "K", true},
		{"kk", "k" + kelvin, true},
		{"mask", "MA" + longS + kelvin, true},
		{"é", "É", true},
		{"σ", "ς", true},
		{"ß", "SS", false}, // needs full folding
		{"1", "1", true},
		{"[", "{", false},
	} {
		// In front of another token, the length of the match matters.
		p := grammarOf(t, Rule{"S", Cat(StringCI(tt.lit), String("!"))})
		q := grammarOf(t, Rule{"S", StringCI(tt.lit)})
		if !tt.ok {
			wantParses(t, p, tt.text+"!", nil)
			wantParses(t, q, tt.text, nil)
			continue
		}
		wantParses(t, p, tt.text+"!", nil, `[:S "`+tt.lit+`" "!"]`)
		wantParses(t, q, tt.text, nil, `[:S "`+tt.lit+`"]`)
		if tree, err := q.Parse(tt.text); err == nil {
			if _, end, _ := tree.Span(); end != len(tt.text) {
				t.Errorf("%q on %q: span ends at %d, want %d", tt.lit, tt.text, end, len(tt.text))
			}
		}
	}
}

func TestCharRange(t *testing.T) {
	for _, tt := range []struct {
		e    *Expr
		text string
		ok   bool
	}{
		{Char('a'), "a", true},
		{Char('a'), "b", false},
		{Char('a'), "", false},
		{Char('a'), "aa", false},
		{CharRange('a', 'c'), "a", true},
		{CharRange('a', 'c'), "c", true},
		{CharRange('a', 'c'), "d", false},
		{CharRange('a', 'c'), "`", false},
		{Char('世'), "世", true},
		{CharRange(0x10000, utf8.MaxRune), "😀", true},
		{CharRange(0, 0xffff), "😀", false},
		{CharRange(0, utf8.MaxRune), "\xff", false}, // not a character
		{Char(utf8.RuneError), "\xff", false},
		{Char(utf8.RuneError), "\ufffd", true},
	} {
		p := grammarOf(t, Rule{"S", tt.e})
		if tt.ok {
			wantParses(t, p, tt.text, nil, `[:S "`+tt.text+`"]`)
		} else {
			wantParses(t, p, tt.text, nil)
		}
	}
}

func TestMatch(t *testing.T) {
	// A length-prefixed string is not context-free.
	counted := MatcherFunc(func(s string) (int, bool) {
		if s == "" || s[0] < '0' || s[0] > '9' {
			return 0, false
		}
		n := 1 + int(s[0]-'0')
		return n, n <= len(s)
	})
	p := grammarOf(t, Rule{"S", Plus(NT("T"))}, Rule{"T", Match("counted string", counted)})
	wantParses(t, p, "3abc01x", nil, `[:S [:T "3abc"] [:T "0"] [:T "1x"]]`)
	wantParses(t, p, "3ab", nil)
	if got, want := failureOf(t, p, "0x").Error(),
		"parse error at line 1, column 2: expected counted string"; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}

	// Tokens of the same name with different matchers are different.
	is := func(want string) Matcher {
		return MatcherFunc(func(s string) (int, bool) { return len(want), strings.HasPrefix(s, want) })
	}
	p = grammarOf(t, Rule{"S", Alt(Match("t", is("a")), Match("t", is("b")))})
	wantParses(t, p, "a", nil, `[:S "a"]`)
	wantParses(t, p, "b", nil, `[:S "b"]`)

	for _, n := range []int{-1, 2} {
		p = grammarOf(t, Rule{"S", Match("bad", MatcherFunc(func(string) (int, bool) { return n, true }))})
		func() {
			defer func() {
				if msg, _ := recover().(string); !strings.Contains(msg, "Matcher for bad returned length") {
					t.Errorf("length %d: got panic %q", n, msg)
				}
			}()
			_, _ = p.Parse("x")
		}()
	}
}

func TestLookahead(t *testing.T) {
	for _, tt := range []struct {
		grammar, text, want string
	}{
		{"S = &'a' #'.'", "a", `[:S "a"]`},
		{"S = &'a' #'.'", "b", ""},
		{"S = !'a' #'.'", "b", `[:S "b"]`},
		{"S = !'a' #'.'", "a", ""},
		{"S = !!'a' #'.'", "a", ""}, // replaced below
		{"S = 'a' !'b'", "a", `[:S "a"]`},
		{"S = 'a' !'b' #'.'*", "ac", `[:S "a" "c"]`},
		{"S = 'a' !'b' #'.'*", "ab", ""},
		{"S = 'a' &ε", "a", `[:S "a"]`},
		{"S = 'a' !ε", "a", ""},
		{"S = &'a'", "a", ""},
		{"S = !'a'", "", `[:S]`},
		{"S = !'a'", "b", ""},
		{"S = &'a'", "", ""},
		{"S = &ε", "", `[:S]`},
		{"S = &<A> A; A = 'a'", "a", `[:S [:A "a"]]`},
		{"S = !A 'a' | !B 'a'; A = 'a' 'b'?; B = 'b'", "a", `[:S "a"]`},
		{"S = (!'b' #'.')*", "aca", `[:S "a" "c" "a"]`},
		{"S = (!'b' #'.')*", "acb", ""},
	} {
		if strings.Contains(tt.grammar, "!!") {
			if _, err := New(tt.grammar); err == nil {
				t.Errorf("%s: want a syntax error", tt.grammar)
			}
			continue
		}
		var want []string
		if tt.want != "" {
			want = []string{tt.want}
		}
		wantParses(t, MustNew(tt.grammar), tt.text, nil, want...)
	}
	a, any := String("a"), Regexp(".")
	wantParses(t, grammarOf(t, Rule{"S", Cat(Neg(Neg(a)), any)}), "a", nil, `[:S "a"]`)
	wantParses(t, grammarOf(t, Rule{"S", Cat(Neg(Neg(a)), any)}), "b", nil)
	wantParses(t, grammarOf(t, Rule{"S", Cat(Look(Neg(a)), any)}), "b", nil, `[:S "b"]`)
	wantParses(t, grammarOf(t, Rule{"S", Cat(Neg(Look(a)), any)}), "a", nil)
}
