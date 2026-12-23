package insta

import (
	"errors"
	"strings"
	"testing"
)

func TestEBNFNotation(t *testing.T) {
	const ab = `S = "a" B` + "\n" + `B = "b"`
	const a = `S = "a"`
	for _, tt := range []struct {
		name, grammar, want string // want is the canonical notation
	}{
		{"=", "S = 'a'", a},
		{":", "S : 'a'", a},
		{":=", "S := 'a'", a},
		{"::=", "S ::= 'a'", a},
		{"no space", "S='a'", a},
		{"terminator ;", "S = 'a' B; B = 'b';", ab},
		{"terminator .", "S = 'a' B. B = 'b'.", ab},
		{"terminator newline", "S = 'a' B\nB = 'b'", ab},
		{"no terminator", "S = 'a' B B = 'b'", ab},
		{"mixed", "S := 'a' B; B ::= 'b' .", ab},
		{"CRLF", "S = 'a' B\r\nB = 'b'\r\n", ab},
		{"surrounding space", " \n\t S = 'a' \n ", a},
		{"commas", "S = 'a', 'b' , 'c'", `S = "a" "b" "c"`},
		{"cat without space", "S='a'B'c'B='b'", "S = \"a\" B \"c\"\nB = \"b\""},

		{"alt", "S = 'a' | 'b'|'c'", `S = "a" | "b" | "c"`},
		{"ord", "S = 'a' / 'b'/'c'", `S = "a" / "b" / "c"`},
		{"precedence", "S = 'a' 'b' | 'c' 'd'", `S = "a" "b" | "c" "d"`},
		{"alt in cat", "S = ('a' | 'b') 'c'", `S = ("a" | "b") "c"`},
		{"alt in ord", "S = ('a' | 'b') / 'c'", `S = ("a" | "b") / "c"`},
		{"ord in alt", "S = ('a' / 'b') | 'c'", `S = ("a" / "b") | "c"`},
		{"needless parens", "S = (('a')) ('b' 'c')", `S = "a" "b" "c"`},
		{"suffixes", "S = 'a'? 'b'* 'c'+", `S = "a"? "b"* "c"+`},
		{"space before suffix", "S = 'a' ? 'b' (*c*) *", `S = "a"? "b"*`},
		{"brackets", "S = ['a'] {'b'} ['a' 'b'] {'a'|'b'}", `S = "a"? "b"* ("a" "b")? ("a" | "b")*`},
		{"stacked suffixes", "S = 'a'+?", `S = "a"+?`},
		{"lookahead", "S = &'a' !'b' & 'c' ! 'd'+", `S = &"a" !"b" &"c" !"d"+`},
		{"hide", "S = <'a'> < 'b' 'c' > <'d'>* <'e'*>", `S = <"a"> <"b" "c"> <"d">* <"e"*>`},
		{"hide tag", "<S> = 'a'", `<S> = "a"`},
		{"hide tag with space", "< S > = 'a'", `<S> = "a"`},
		{"hide tag and content", "<S> = <'a'>", `<S> = <"a">`},

		{"comment", "S (* x *) = (* y *) 'a' (* z *)", a},
		{"comment first", "(* x *) S = 'a'", a},
		{"nested comment", "S = (* 1 (* 2 *) (* 3 (* 4 *)*) 5 *) 'a'", a},
		{"comment with quotes", "S = (* it's \" # ; . = *) 'a'", a},
		{"comment only separates", "S = 'a'(**)B(**)B='b'", ab},
		{"comment with parens", "S = (* ( ) * *) 'a'", a},
		{"several comments", "S = (*1*)(*2*) (*3*) 'a'", a},

		{"epsilon", "S = epsilon", "S = ε"},
		{"Epsilon", "S = Epsilon", "S = ε"},
		{"EPSILON", "S = EPSILON", "S = ε"},
		{"eps", "S = eps", "S = ε"},
		{"ε", "S = ε", "S = ε"},
		{"empty string", "S = ''", "S = ε"},
		{"epsilon in alt", "S = 'a' | eps", `S = "a" | ε`},
		{"epsilon in cat", "S = 'a' eps 'b'", `S = "a" "b"`},
		{"like epsilon", "S = epsilons; epsilons = Eps; Eps = 'a'", "S = epsilons\nepsilons = Eps\nEps = \"a\""},

		{"names", "S-1_ä = 日本; 日本 = 'x'", "S-1_ä = 日本\n日本 = \"x\""},
		{"digits", "1 = 2 2 = 'x'", "1 = 2\n2 = \"x\""},
		{"redefinition", "S = 'x'; S = 'a'", a},

		{"double quotes", `S = "it's"`, `S = "it's"`},
		{"single quotes", `S = 'say "x"'`, `S = "say \"x\""`},
		{"escaped quotes", `S = 'it\'s' "\""`, `S = "it's" "\""`},
		{"escapes", `S = '\n\t\r\f\b\\'`, `S = "\n\t\r\f\b\\"`},
		{"unicode escape", `S = '\u00e9\u4e16'`, `S = "é世"`},
		{"surrogates", `S = '\ud83d\ude00'`, `S = "😀"`},
		{"lone surrogate", `S = '\ud83dx'`, `S = "` + "\ufffd" + `x"`},
		{"bad surrogate pair", `S = '\ud83d\u0041'`, `S = "` + "\ufffd" + `A"`},
		{"octal", `S = '\101\60\7'`, "S = \"A0\a\""},
		{"octal stops at three digits", `S = '\1011'`, `S = "A1"`},
		{"newline in string", "S = 'a\nb'", `S = "a\nb"`},

		{"regexp", `S = #'[a-z]+' #"\d"`, `S = #"[a-z]+" #"\d"`},
		{"regexp quotes", `S = #'\'"' #"'\""`, `S = #"'\"" #"'\""`},
		{"regexp newline", "S = #'\n'", `S = #"\n"`},
		{"empty regexp", "S = #''", "S = ε"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p, err := New(tt.grammar)
			if err != nil {
				t.Fatal(err)
			}
			if got := p.String(); got != tt.want {
				t.Errorf("%s\ngot  %s\nwant %s", tt.grammar, got, tt.want)
			}
		})
	}
}

func TestEBNFErrors(t *testing.T) {
	for _, tt := range []struct {
		name, grammar string
		line, column  int    // position in the grammar, or 0 if it is not a syntax error
		want          string // part of the message
	}{
		{"empty", "", 1, 1, "rule name"},
		{"only a comment", "(* x *)", 1, 8, "rule name"},
		{"no right-hand side", "S = ", 1, 5, "expected"},
		{"unfinished paren", "S = ('a' ", 1, 10, `")"`},
		{"unfinished comment", "S = 'a' (* x", 1, 13, `"*)"`},
		{"second line", "S = A\nA = 'a' )", 2, 9, "expected"},
		{"mixed choice", "S = 'a' | 'b' / 'c'", 1, 15, "expected"},
		{"unfinished string", "S = 'a", 1, 5, "expected"},
		{"escaped end quote", `S = 'a\'`, 1, 5, "expected"},
		{"reserved name", "epsilon = 'a'", 1, 1, "rule name"},
		{"slash in name", "S = a/b; a/b = 'x'", 1, 11, "expected"},
		{"suffix only", "S = *", 1, 5, "expected"},
		{"multibyte column", "S = 'é世' )", 1, 10, "expected"},

		{"invalid escape", `S = 'a'; T = '\d'`, 0, 0, `rule T: unsupported escape sequence \d in '\d'`},
		{"short unicode escape", `S = '\u12'`, 0, 0, `rule S: invalid \u escape in '\u12'`},
		{"bad unicode escape", `S = ('a' | '\uwxyz')`, 0, 0, `invalid \u escape`},
		{"octal out of range", `S = '\777'`, 0, 0, `octal escape \777 out of range`},
		{"undefined rule", "S = A B; A = 'a'", 0, 0, "B occurs on the right-hand side of the grammar, but not on the left"},
		{"undefined in unused rule", "S = 'a'; T = <(!U)?>", 0, 0, "rule T: U occurs"},
		{"bad regexp", "S = 'a' | #'(x'", 0, 0, `rule S: regexp #"(x": error parsing regexp: missing closing )`},
		{"unbalanced regexp", "S = #'a)(b'", 0, 0, "unexpected )"},
		{"lookahead regexp", "S = #'a(?=b)'", 0, 0, "invalid or unsupported Perl syntax"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p, err := New(tt.grammar)
			if err == nil {
				t.Fatalf("New(%q): no error; parser is\n%s", tt.grammar, p)
			}
			var ge *GrammarError
			if !errors.As(err, &ge) {
				t.Errorf("error is a %T, want a *GrammarError", err)
			}
			if !strings.HasPrefix(err.Error(), "invalid grammar: ") || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("got error %q, want it to contain %q", err, tt.want)
			}
			var pe *ParseError
			if !errors.As(err, &pe) {
				if tt.line != 0 {
					t.Errorf("error %q does not wrap a *ParseError", err)
				}
			} else if pe.Pos.Line != tt.line || pe.Pos.Column != tt.column {
				t.Errorf("error at line %d, column %d; want line %d, column %d\n%s",
					pe.Pos.Line, pe.Pos.Column, tt.line, tt.column, pe.Detail())
			}
		})
	}
}

func TestNamespacedRules(t *testing.T) {
	// namespaced_nts_test.cljc
	const grammar = `S = token (<ws> token)*
		ws = #'\s+'
		keyword/hello = 'hello'
		keyword.namespaced/bye = 'bye'
		<keyword> = keyword/hello | keyword.namespaced/bye
		identifier = #'\S+'
		token = keyword / identifier`
	p := MustNew(grammar, WithNamespacedRules())
	tree, err := p.Parse("bye")
	if want := `[:S [:token [:keyword.namespaced/bye "bye"]]]`; err != nil || tree.String() != want {
		// The preferred alternative is found first.
		t.Errorf("got %s, error %v; want %s", tree, err, want)
	}
	q, err := New(p.String(), WithNamespacedRules())
	if err != nil {
		t.Fatal(err)
	}
	if p.String() != q.String() {
		t.Errorf("round trip changed\n%s\nto\n%s", p, q)
	}
	if _, err := New(grammar); err == nil {
		t.Error("no error without WithNamespacedRules")
	}

	// The option must not take away the other uses of . and /.
	wantParses(t, MustNew("S = A / B . A = 'a'. B = 'b'.", WithNamespacedRules()), "b", nil, `[:S [:B "b"]]`)
	e, err := EBNFExpr("x/y z.w / eps", WithNamespacedRules())
	if err != nil || e.String() != "x/y z.w / ε" {
		t.Errorf("EBNFExpr: got %s, error %v", e, err)
	}
}

func TestParseEBNF(t *testing.T) {
	// combo-build-example and tricky-ebnf-build of core_test.cljc
	s := Rule{"S", Alt(NT("A"), NT("B"))}
	g := append(Grammar{s}, Must(ParseEBNF("A = 'a'*"))...)
	g = append(g, Rule{"B", Must(EBNFExpr("'b'+"))})
	p := grammarOf(t, g...)
	wantParses(t, p, "aaaaa", nil, `[:S [:A "a" "a" "a" "a" "a"]]`)
	wantParses(t, p, "bbbbb", nil, `[:S [:B "b" "b" "b" "b" "b"]]`)

	g = append(Grammar{s}, Must(ParseEBNF("<A> = '='*"))...)
	g = append(g, Rule{"B", Must(EBNFExpr("'b' '='"))})
	p = grammarOf(t, g...)
	wantParses(t, p, "===", nil, `[:S "=" "=" "="]`)
	wantParses(t, p, "b=", nil, `[:S [:B "b" "="]]`)

	// Options of the notation; those that do not fit are ignored.
	g = Must(ParseEBNF("S = 'a'", WithStringCI(true), WithInputFormat(ABNF)))
	wantParses(t, grammarOf(t, g...), "A", nil, `[:S "a"]`)
	e := Must(EBNFExpr("'a'", WithStringCI(true), WithInputFormat(ABNF)))
	wantParses(t, grammarOf(t, Rule{"S", e}), "A", nil, `[:S "a"]`)

	for _, bad := range []string{"", "S = ", "S = '\\d'"} {
		if g, err := ParseEBNF(bad); err == nil {
			t.Errorf("ParseEBNF(%q) = %s, want an error", bad, g)
		}
	}
	for _, bad := range []string{"", "S = 'a'", "'a' |", `('\d')`} {
		if e, err := EBNFExpr(bad); err == nil {
			t.Errorf("EBNFExpr(%q) = %s, want an error", bad, e)
		}
	}
	for rhs, want := range map[string]string{
		"'a'": `"a"`, " 'a' | b ": `"a" | b`, "'a' (* x *) / b+": `"a" / b+`, "<a>": "<a>", "!a": "!a", "eps": "ε",
	} {
		if e, err := EBNFExpr(rhs); err != nil || e.String() != want {
			t.Errorf("EBNFExpr(%q) = %s, error %v; want %s", rhs, e, err, want)
		}
	}
}

func TestRegexpSyntax(t *testing.T) {
	for _, tt := range []struct {
		pattern, text string
		ok            bool
	}{
		{`a|ab`, "ab", false}, // leftmost-first, as in Perl
		{`ab|a`, "ab", true},
		{`(?i)ab`, "AB", true},
		{`(?s).`, "\n", true},
		{`.`, "\n", false},
		{`^a$`, "a", true},
		{`[^x]*`, "", true},
		{`\u0061`, "a", true},
		{`[\u4e00-\u9fff]+`, "世界", true},
		{`\\u0061`, `\u0061`, true},
		{`\p{L}+`, "aé世", true},
		{`\Qa.b`, "a.b", true}, // an open quotation extends to the end
		{`\Qa.b`, "axb", false},
		{`\Qa)\E`, "a)", true},
	} {
		p, err := NewFromGrammar(Grammar{{"S", Regexp(tt.pattern)}})
		if err != nil {
			t.Errorf("%s: %v", tt.pattern, err)
			continue
		}
		if tt.ok {
			wantParses(t, p, tt.text, nil, "[:S "+quote(tt.text)+"]")
		} else {
			wantParses(t, p, tt.text, nil)
		}
	}
	for _, bad := range []string{`\`, `\u006`, `\u00zz`, `a)`, `(?:`} {
		if _, err := NewFromGrammar(Grammar{{"S", Regexp(bad)}}); err == nil {
			t.Errorf("%s: want an error", bad)
		}
	}
}
