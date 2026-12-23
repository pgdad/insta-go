package insta

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"testing/iotest"
)

func TestAutoWhitespace(t *testing.T) {
	const words = "words-and-numbers-tokens"
	custom := coreParser(t, "whitespace")
	comments := coreParser(t, "whitespace-or-comments", WithAutoWhitespace(custom))
	const want = `[:sentence [:word "abc"] [:number "123"] [:number "45"] [:word "de"]]`
	for _, tt := range []struct {
		name, grammar string
		ws            *Parser
		text          string
		want          []string
	}{
		{"custom", words, custom, " abc 123   45 de ", []string{want}},
		{"standard", words, StandardWhitespace(), " abc 123   45 de ", []string{want}},
		{"standard, no comma", words, StandardWhitespace(), "abc, 123", nil},
		{"comma", words, CommaWhitespace(), ",abc, 123,,45\n\tde, ", []string{want}},
		{"none needed", words, StandardWhitespace(), "abc123", []string{`[:sentence [:word "abc"] [:number "123"]]`}},
		{"only whitespace", words, StandardWhitespace(), "  ", nil},
		{"comments", words, comments, " abc 123 (* 456 *) (* (* 7*) 89 *)  def ",
			[]string{`[:sentence [:word "abc"] [:number "123"] [:word "def"]]`}},
		{"unfinished comment", words, comments, "abc (* 456", nil},
		{"foo custom", "foo-digits", custom, "foo 123", []string{`[:S "foo" "123"]`}},
		{"foo standard", "foo-digits", StandardWhitespace(), "foo 123", []string{`[:S "foo" "123"]`}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := coreParser(t, tt.grammar, WithAutoWhitespace(tt.ws))
			// The comments are ambiguous, so look at a single parse.
			wantParse(t, p, tt.text, nil, tt.want...)
		})
	}

	// Tags and hiding must survive the rewriting.
	for _, tt := range []struct{ grammar, text, want string }{
		{"S = 'a' 'b'", " a b ", `[:S "a" "b"]`},
		{"S = 'a'", " a ", `[:S "a"]`},
		{"<S> = 'a'", " a ", `("a")`},
		{"S = <'a'> 'b'", " a b ", `[:S "b"]`},
		{"<S> = <'a'>", " a ", `()`},
		{"S = T+; <T> = 'a' | <'b'>", " a b a", `[:S "a" "a"]`},
		{"S = ε", "  ", `[:S]`},
		{"<S> = ε", "  ", `()`},
		{"S = &'a' !'b' #'.'", " a", `[:S "a"]`},
		{"S = ('a'?)+ / 'b'*", " a  a ", `[:S "a" "a"]`},
	} {
		p := MustNew(tt.grammar, WithAutoWhitespace(StandardWhitespace()))
		wantParses(t, p, tt.text, nil, tt.want)
	}

	// All kinds of tokens.
	p, err := NewFromGrammar(Grammar{{"S", Cat(String("a"), StringCI("b"), Char('c'), Regexp("d"),
		Match("e", MatcherFunc(func(s string) (int, bool) { return 1, strings.HasPrefix(s, "e") })),
		Rep(2, 2, String("f")))}}, WithAutoWhitespace(StandardWhitespace()))
	if err != nil {
		t.Fatal(err)
	}
	wantParses(t, p, " a B c d e f f ", nil, `[:S "a" "b" "c" "d" "e" "f" "f"]`)
}

// TestEquivalentParsers is the part of defparser_test.cljc that is not about
// macros: different ways to make the same parser.
func TestEquivalentParsers(t *testing.T) {
	file := filepath.Join("testdata", "grammar.txt")
	src, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	rhs := Alt(Regexp("a"), String("b"))
	fsys := fstest.MapFS{"g.txt": {Data: src}}
	ws := MustNew(`whitespace = #'\s+'`)
	for name, group := range map[string][]*Parser{
		"sources": {
			MustNew("S = #'a' | 'b'"),
			MustNew("S = 'x'; S = #'a' | 'b'"),
			Must(NewFromGrammar(Grammar{{"S", rhs}})),
			Must(NewFromGrammar(Grammar{{"S", rhs}}, WithStart("S"))),
			Must(NewFromFile(file)),
			Must(NewFromFS(fsys, "g.txt")),
			Must(NewFromReader(strings.NewReader("S = #'a' | 'b'"))),
		},
		"whitespace": {
			MustNew(`S = (<whitespace?> 'a')+ <whitespace?>; <whitespace> = #'\s+'`),
			MustNew(`S = 'a'+`, WithAutoWhitespace(StandardWhitespace())),
			MustNew(`S = 'a'+`, WithAutoWhitespace(ws)),
			MustNew(`<whitespace> = #'\s+'; S = (<whitespace?> 'a')+ <whitespace?>`, WithStart("S")),
		},
	} {
		for i, p := range group {
			if p.String() != group[0].String() {
				t.Errorf("%s: parser %d is\n%s\nwant\n%s", name, i, p, group[0])
			}
			for _, text := range []string{"a", "b", "c", " a a "} {
				tree, _ := p.Parse(text)
				if want, _ := group[0].Parse(text); !tree.Equal(want) {
					t.Errorf("%s: parser %d returns %s for %q, want %s", name, i, tree, text, want)
				}
			}
		}
	}
}

func TestConstructorErrors(t *testing.T) {
	fsys := fstest.MapFS{"bad.txt": {Data: []byte("S = ")}}
	bad := filepath.Join(t.TempDir(), "bad.txt")
	if err := os.WriteFile(bad, []byte("S = T"), 0o600); err != nil {
		t.Fatal(err)
	}
	a := String("a")
	nop := MatcherFunc(func(string) (int, bool) { return 0, true })
	of := func(g ...Rule) func() (*Parser, error) {
		return func() (*Parser, error) { return NewFromGrammar(g) }
	}
	for _, tt := range []struct {
		name    string
		f       func() (*Parser, error)
		want    string
		grammar bool // want a *GrammarError
	}{
		{"no file", func() (*Parser, error) { return NewFromFile("no such file") }, "reading grammar: ", false},
		{"no file in FS", func() (*Parser, error) { return NewFromFS(fsys, "x") }, "reading grammar: ", false},
		{"bad file", func() (*Parser, error) { return NewFromFile(bad) }, bad + ": invalid grammar: rule S: T occurs", true},
		{"bad file in FS", func() (*Parser, error) { return NewFromFS(fsys, "bad.txt") }, "bad.txt: invalid grammar: parse error", true},
		{"reader", func() (*Parser, error) { return NewFromReader(iotest.ErrReader(errors.New("broken"))) }, "reading grammar: broken", false},
		{"unknown start", func() (*Parser, error) { return New("S = 'a'", WithStart("T")) }, "start rule: unknown rule: T", true},
		{"no rules", of(), "invalid grammar: no rules", true},
		{"no name", of(Rule{"", a}), "rule without a name", true},
		{"nil rule", of(Rule{"S", nil}), "rule S: nil expression", true},
		{"nil part", of(Rule{"S", Cat(a, Star(nil))}), "rule S: nil expression", true},
		{"undefined", of(Rule{"S", Hide(Look(NT("T")))}), "T occurs on the right-hand side", true},
		{"char range", of(Rule{"S", CharRange('b', 'a')}), "character range %x0062-0061: minimum exceeds maximum", true},
		{"rep order", of(Rule{"S", Rep(3, 2, a)}), "invalid repetition count {3,2}", true},
		{"rep min", of(Rule{"S", Rep(-1, 2, a)}), "invalid repetition count {-1,2}", true},
		{"rep max", of(Rule{"S", Rep(0, -2, a)}), "invalid repetition count {0,-2}", true},
		{"nil matcher", of(Rule{"S", Alt(Match("ok", nop), Match("tok", nil))}), "token tok has a nil Matcher", true},
		{"regexp", of(Rule{"S", Star(Cat(a, Regexp("(")))}), `rule S: regexp #"("`, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p, err := tt.f()
			if err == nil || p != nil {
				t.Fatalf("got parser %v, error %v", p, err)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("got error %q, want it to contain %q", err, tt.want)
			}
			if ge := (*GrammarError)(nil); errors.As(err, &ge) != tt.grammar {
				t.Errorf("error %q is a *GrammarError: want %t", err, tt.grammar)
			}
		})
	}
	if _, err := NewFromFile("no such file"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("error %v is not fs.ErrNotExist", err)
	}
}

func TestErrUnknownRule(t *testing.T) {
	if _, err := New("S = 'a'", WithStart("T")); !errors.Is(err, ErrUnknownRule) {
		t.Errorf("New: got error %v", err)
	}
	p := MustNew("S = 'a'")
	if tree, err := p.Parse("a", Start("T")); tree != nil || !errors.Is(err, ErrUnknownRule) {
		t.Errorf("Parse: got %s, error %v", tree, err)
	}
	if trees, err := p.ParseAll("a", Start("T"), Total()); trees != nil || !errors.Is(err, ErrUnknownRule) {
		t.Errorf("ParseAll: got %v, error %v", trees, err)
	}
}

func TestMust(t *testing.T) {
	if Must(5, nil) != 5 {
		t.Error("Must does not return its argument")
	}
	defer func() {
		if err, _ := recover().(error); err == nil || !strings.Contains(err.Error(), "invalid grammar") {
			t.Errorf("got panic %v", err)
		}
	}()
	MustNew("S = ")
	t.Error("MustNew did not panic")
}

func TestGrammarAccessors(t *testing.T) {
	p := MustNew("S = 'a' T; T = 'b'; T = 'c'")
	g := p.Grammar()
	if len(g) != 2 || g.Lookup("T").String() != `"c"` || g.Lookup("U") != nil {
		t.Errorf("unexpected grammar\n%s", g)
	}
	g[0] = Rule{"X", nil}
	if p.Grammar()[0].Name != "S" {
		t.Error("changing the result of Grammar changed the parser")
	}
	// The last definition wins, also in a Grammar that has both.
	g = Grammar{{"S", String("a")}, {"S", String("b")}}
	if g.Lookup("S").String() != `"b"` {
		t.Errorf("Lookup: got %s", g.Lookup("S"))
	}
	wantParses(t, grammarOf(t, g...), "b", nil, `[:S "b"]`)
	wantParses(t, grammarOf(t, g...), "a", nil)
	inner := errors.New("x")
	if e := (&GrammarError{Rule: "S", Err: inner}); !errors.Is(e, inner) || e.Error() != "invalid grammar: rule S: x" {
		t.Errorf("GrammarError: got %q", e)
	}
}

func TestOutputFormat(t *testing.T) {
	p := MustNew("S = A 'b' <C>; A = 'a'?; C = 'c'", WithOutputFormat(Enlive))
	tree := Must(p.Parse("bc"))
	const enlive = `{:tag :S, :content ({:tag :A, :content nil} "b")}`
	if got := tree.String(); got != enlive {
		t.Errorf("got %s, want %s", got, enlive)
	}
	if got, want := tree.Child("A").String(), `{:tag :A, :content nil}`; got != want {
		t.Errorf("inner node: got %s, want %s", got, want)
	}
	if got, want := tree.Format(Hiccup), `[:S [:A] "b"]`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestUnhide(t *testing.T) {
	p := MustNew("S = <A B> <'x'>; <A> = 'a' <'-'>; B = 'b'")
	for mode, want := range map[UnhideMode]string{
		0:             `[:S]`,
		UnhideContent: `[:S "a" "-" [:B "b"] "x"]`,
		UnhideTags:    `[:S]`,
		UnhideAll:     `[:S [:A "a" "-"] [:B "b"] "x"]`,
		0xff:          `[:S [:A "a" "-"] [:B "b"] "x"]`,
	} {
		wantParses(t, p, "a-bx", []ParseOption{Unhide(mode)}, want)
	}
}

func TestPartial(t *testing.T) {
	partial := []ParseOption{Partial()}
	wantParses(t, MustNew("S = 'a'*"), "aab", partial, `[:S]`, `[:S "a"]`, `[:S "a" "a"]`)
	wantParses(t, MustNew("S = 'a'*"), "", partial, `[:S]`)
	wantParses(t, MustNew("S = 'a' &'b'"), "ab", partial, `[:S "a"]`)
	wantParses(t, MustNew("S = 'a' !'b'"), "ab", partial)
	wantParses(t, MustNew("S = 'a' 'b'"), "ac", partial)
	wantParses(t, MustNew("S = 'a' S | 'a'"), "aab", partial, `[:S "a"]`, `[:S "a" [:S "a"]]`)
	for tree, err := range MustNew("S = 'a'+").Parses("aab", Partial()) {
		if err != nil {
			t.Fatal(err)
		}
		if start, end, _ := tree.Span(); start != 0 || end != len(tree.Text()) {
			t.Errorf("%s has span [%d %d]", tree, start, end)
		}
	}
	// Together with Total, a failure node covers the rest.
	tree, err := MustNew("S = 'a' 'b'").Parse("ac", Partial(), Total())
	if want := `[:S "a" [:instaparse/failure "c"]]`; err == nil || tree.String() != want {
		t.Errorf("got %s, error %v; want %s and an error", tree, err, want)
	}
}

func TestParsesBreak(t *testing.T) {
	// The number of parses is astronomical, so this has to be lazy.
	p := MustNew("S = S S | 'a'")
	text := strings.Repeat("a", 60)
	seen := make(map[string]bool)
	for tree, err := range p.Parses(text) {
		if err != nil {
			t.Fatal(err)
		}
		seen[tree.String()] = true
		if len(seen) == 5 {
			break
		}
	}
	if len(seen) != 5 {
		t.Errorf("got %d parses, want 5", len(seen))
	}
	// An iterator can be used again, and starts from the beginning.
	it := MustNew("S = 'a' | 'a' ε | #'a'").Parses("a")
	for range 2 {
		n := 0
		for _, err := range it {
			if err != nil {
				t.Error(err)
			}
			n++
		}
		if n != 1 {
			t.Errorf("got %d parses, want 1", n)
		}
	}
	// Failures are a single pair.
	n := 0
	for tree, err := range p.Parses("b") {
		if n++; tree != nil || err == nil {
			t.Errorf("got %s, error %v", tree, err)
		}
	}
	if n != 1 {
		t.Errorf("got %d pairs, want 1", n)
	}
	for _, err := range p.Parses("b") {
		if err == nil {
			t.Error("no error")
		}
		break
	}
}

func TestTrace(t *testing.T) {
	var b bytes.Buffer
	p := MustNew("S = A !'c' 'b'? / 'x'; A = 'a'")
	Must(p.Parse("ab", Trace(&b)))
	for _, line := range []string{
		`Initiating full parse: S at index 0 (ab)`,
		`Initiating parse: A at index 0 (ab)`,
		`Result for "a" at index 0 (ab) => ("a")`,
		`Result for A at index 0 (ab) => ([:A "a"])`,
		`No result for "c" at index 1 (b)`,
		`Exhausted results for "c" at index 1 (b)`,
		`Result for S at index 0 (ab) => ([:S [:A "a"] "b"])`,
		`Successful parse.`,
	} {
		if !strings.Contains("\n"+b.String(), "\n"+line+"\n") {
			t.Errorf("trace lacks the line %q:\n%s", line, b.String())
		}
	}
	b.Reset()
	if _, err := p.Parse("a日本語一二三四五六七八九", Trace(&b), Total()); err == nil {
		t.Error("no error")
	}
	for _, line := range []string{
		`No result for "b" at index 1 (日本語一二三四五六七...)`,
		`Parse failure. Restarting for total parse.`,
	} {
		if !strings.Contains("\n"+b.String(), "\n"+line+"\n") {
			t.Errorf("trace lacks the line %q:\n%s", line, b.String())
		}
	}
	// Tracing works with the other strategy, too.
	b.Reset()
	Must(MustNew("S = 'a'+").Parse("aa", Trace(&b), OptimizeMemory()))
	if !strings.Contains(b.String(), `Initiating parse: "a" at index 1 (a)`) {
		t.Errorf("unexpected trace:\n%s", b.String())
	}
}

func TestRegexpCompiler(t *testing.T) {
	// A toy engine: a trailing (?=x) is a lookahead for a literal.
	compile := func(pattern string) (Matcher, error) {
		pattern, look, _ := strings.Cut(strings.TrimSuffix(pattern, ")"), "(?=")
		re, err := regexp.Compile("^" + pattern)
		if err != nil {
			return nil, err
		}
		return MatcherFunc(func(s string) (int, bool) {
			n := len(re.FindString(s))
			return n, n > 0 && strings.HasPrefix(s[n:], look)
		}), nil
	}
	p, err := New("S = (#'a+(?=b)' / #'[ab]')+", WithRegexpCompiler(compile))
	if err != nil {
		t.Fatal(err)
	}
	wantParse(t, p, "aabaa", nil, `[:S "aa" "b" "a" "a"]`)
	if _, err := New("S = #'['", WithRegexpCompiler(compile)); err == nil {
		t.Error("the error of the compiler was ignored")
	}

	// An error in only some of the calls shows up when parsing.
	calls := 0
	flaky := func(pattern string) (Matcher, error) {
		if calls++; calls > 1 {
			return nil, errors.New("out of luck")
		}
		return compile(pattern)
	}
	p = Must(New("S = #'a'", WithRegexpCompiler(flaky)))
	if _, err := p.Parse("a", Unhide(UnhideAll)); err == nil || !strings.Contains(err.Error(), "out of luck") {
		t.Errorf("got error %v", err)
	}
	if _, err := p.Parse("a"); err != nil {
		t.Error(err)
	}
}

func TestConcurrentUse(t *testing.T) {
	t.Parallel()
	p := coreParser(t, "arithmetic", WithAutoWhitespace(StandardWhitespace()))
	const text = "1 - 2/(3-4) + 5*6"
	want := make(map[UnhideMode]string)
	q := coreParser(t, "arithmetic", WithAutoWhitespace(StandardWhitespace()))
	for mode := range UnhideAll + 1 {
		want[mode] = Must(q.Parse(text, Unhide(mode))).String()
	}
	var wg sync.WaitGroup
	for i := range 32 {
		wg.Go(func() {
			mode := UnhideMode(i) & UnhideAll
			for range 10 {
				tree, err := p.Parse(text, Unhide(mode))
				if err != nil || tree.String() != want[mode] {
					t.Errorf("mode %d: got %s, error %v; want %s", mode, tree, err, want[mode])
				}
				if _, err := p.Parse("1-", Total(), Unhide(mode)); err == nil {
					t.Error("no error")
				}
				if _, err := New(q.String()); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
}
