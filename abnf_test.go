package insta_test

import (
	"errors"
	"os"
	"strings"
	"testing"
	"unicode/utf8"

	insta "github.com/pgdad/insta-go"
)

func newABNF(t *testing.T, grammar string, opts ...insta.Option) *insta.Parser {
	t.Helper()
	p, err := insta.New(grammar, append([]insta.Option{insta.WithInputFormat(insta.ABNF)}, opts...)...)
	if err != nil {
		t.Fatalf("New(%q): %v", grammar, err)
	}
	return p
}

// checkABNFParse checks the tree for input. An empty want means that input must
// not parse.
func checkABNFParse(t *testing.T, p *insta.Parser, input, want string) {
	t.Helper()
	tree, err := p.Parse(input)
	if want == "" {
		if _, ok := errors.AsType[*insta.ParseError](err); !ok {
			t.Errorf("Parse(%q) = %v, %v; want a *ParseError", input, tree, err)
		}
		return
	}
	if err != nil {
		t.Errorf("Parse(%q): %v", input, err)
		return
	}
	if got := tree.String(); got != want {
		t.Errorf("Parse(%q)\ngot  %s\nwant %s", input, got, want)
	}
}

func abnfFromFile(t *testing.T, name string) *insta.Parser {
	t.Helper()
	p, err := insta.NewFromFile(name, insta.WithInputFormat(insta.ABNF), insta.WithUppercaseRules())
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestABNFSources(t *testing.T) {
	opts := []insta.Option{insta.WithInputFormat(insta.ABNF), insta.WithUppercaseRules()}
	want := abnfFromFile(t, "testdata/abnf_uri.txt").String()

	text, err := os.ReadFile("testdata/abnf_uri.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got := newABNF(t, string(text), opts...).String(); got != want {
		t.Errorf("New:\ngot  %s\nwant %s", got, want)
	}
	p, err := insta.NewFromFS(os.DirFS("testdata"), "abnf_uri.txt", opts...)
	if err != nil {
		t.Fatal(err)
	}
	if got := p.String(); got != want {
		t.Errorf("NewFromFS:\ngot  %s\nwant %s", got, want)
	}
}

func TestABNFURI(t *testing.T) {
	p := abnfFromFile(t, "testdata/abnf_uri.txt")
	for _, tt := range []struct{ input, want string }{
		{"http://www.google.com", `[:URI [:SCHEME [:ALPHA "h"] [:ALPHA "t"] [:ALPHA "t"] [:ALPHA "p"]] ":" [:HIER-PART "//" [:AUTHORITY [:HOST [:REG-NAME [:UNRESERVED [:ALPHA "w"]] [:UNRESERVED [:ALPHA "w"]] [:UNRESERVED [:ALPHA "w"]] [:UNRESERVED "."] [:UNRESERVED [:ALPHA "g"]] [:UNRESERVED [:ALPHA "o"]] [:UNRESERVED [:ALPHA "o"]] [:UNRESERVED [:ALPHA "g"]] [:UNRESERVED [:ALPHA "l"]] [:UNRESERVED [:ALPHA "e"]] [:UNRESERVED "."] [:UNRESERVED [:ALPHA "c"]] [:UNRESERVED [:ALPHA "o"]] [:UNRESERVED [:ALPHA "m"]]]]] [:PATH-ABEMPTY]]]`},
		{"ftp://ftp.is.co.za/rfc/rfc1808.txt", `[:URI [:SCHEME [:ALPHA "f"] [:ALPHA "t"] [:ALPHA "p"]] ":" [:HIER-PART "//" [:AUTHORITY [:HOST [:REG-NAME [:UNRESERVED [:ALPHA "f"]] [:UNRESERVED [:ALPHA "t"]] [:UNRESERVED [:ALPHA "p"]] [:UNRESERVED "."] [:UNRESERVED [:ALPHA "i"]] [:UNRESERVED [:ALPHA "s"]] [:UNRESERVED "."] [:UNRESERVED [:ALPHA "c"]] [:UNRESERVED [:ALPHA "o"]] [:UNRESERVED "."] [:UNRESERVED [:ALPHA "z"]] [:UNRESERVED [:ALPHA "a"]]]]] [:PATH-ABEMPTY "/" [:SEGMENT [:PCHAR [:UNRESERVED [:ALPHA "r"]]] [:PCHAR [:UNRESERVED [:ALPHA "f"]]] [:PCHAR [:UNRESERVED [:ALPHA "c"]]]] "/" [:SEGMENT [:PCHAR [:UNRESERVED [:ALPHA "r"]]] [:PCHAR [:UNRESERVED [:ALPHA "f"]]] [:PCHAR [:UNRESERVED [:ALPHA "c"]]] [:PCHAR [:UNRESERVED [:DIGIT "1"]]] [:PCHAR [:UNRESERVED [:DIGIT "8"]]] [:PCHAR [:UNRESERVED [:DIGIT "0"]]] [:PCHAR [:UNRESERVED [:DIGIT "8"]]] [:PCHAR [:UNRESERVED "."]] [:PCHAR [:UNRESERVED [:ALPHA "t"]]] [:PCHAR [:UNRESERVED [:ALPHA "x"]]] [:PCHAR [:UNRESERVED [:ALPHA "t"]]]]]]]`},
		{"mailto:John.Doe@example.com", `[:URI [:SCHEME [:ALPHA "m"] [:ALPHA "a"] [:ALPHA "i"] [:ALPHA "l"] [:ALPHA "t"] [:ALPHA "o"]] ":" [:HIER-PART [:PATH-ROOTLESS [:SEGMENT-NZ [:PCHAR [:UNRESERVED [:ALPHA "J"]]] [:PCHAR [:UNRESERVED [:ALPHA "o"]]] [:PCHAR [:UNRESERVED [:ALPHA "h"]]] [:PCHAR [:UNRESERVED [:ALPHA "n"]]] [:PCHAR [:UNRESERVED "."]] [:PCHAR [:UNRESERVED [:ALPHA "D"]]] [:PCHAR [:UNRESERVED [:ALPHA "o"]]] [:PCHAR [:UNRESERVED [:ALPHA "e"]]] [:PCHAR "@"] [:PCHAR [:UNRESERVED [:ALPHA "e"]]] [:PCHAR [:UNRESERVED [:ALPHA "x"]]] [:PCHAR [:UNRESERVED [:ALPHA "a"]]] [:PCHAR [:UNRESERVED [:ALPHA "m"]]] [:PCHAR [:UNRESERVED [:ALPHA "p"]]] [:PCHAR [:UNRESERVED [:ALPHA "l"]]] [:PCHAR [:UNRESERVED [:ALPHA "e"]]] [:PCHAR [:UNRESERVED "."]] [:PCHAR [:UNRESERVED [:ALPHA "c"]]] [:PCHAR [:UNRESERVED [:ALPHA "o"]]] [:PCHAR [:UNRESERVED [:ALPHA "m"]]]]]]]`},
		{"tel:+1-816-555-1212", `[:URI [:SCHEME [:ALPHA "t"] [:ALPHA "e"] [:ALPHA "l"]] ":" [:HIER-PART [:PATH-ROOTLESS [:SEGMENT-NZ [:PCHAR [:SUB-DELIMS "+"]] [:PCHAR [:UNRESERVED [:DIGIT "1"]]] [:PCHAR [:UNRESERVED "-"]] [:PCHAR [:UNRESERVED [:DIGIT "8"]]] [:PCHAR [:UNRESERVED [:DIGIT "1"]]] [:PCHAR [:UNRESERVED [:DIGIT "6"]]] [:PCHAR [:UNRESERVED "-"]] [:PCHAR [:UNRESERVED [:DIGIT "5"]]] [:PCHAR [:UNRESERVED [:DIGIT "5"]]] [:PCHAR [:UNRESERVED [:DIGIT "5"]]] [:PCHAR [:UNRESERVED "-"]] [:PCHAR [:UNRESERVED [:DIGIT "1"]]] [:PCHAR [:UNRESERVED [:DIGIT "2"]]] [:PCHAR [:UNRESERVED [:DIGIT "1"]]] [:PCHAR [:UNRESERVED [:DIGIT "2"]]]]]]]`},
		{"telnet://192.0.2.16:80/", `[:URI [:SCHEME [:ALPHA "t"] [:ALPHA "e"] [:ALPHA "l"] [:ALPHA "n"] [:ALPHA "e"] [:ALPHA "t"]] ":" [:HIER-PART "//" [:AUTHORITY [:HOST [:REG-NAME [:UNRESERVED [:DIGIT "1"]] [:UNRESERVED [:DIGIT "9"]] [:UNRESERVED [:DIGIT "2"]] [:UNRESERVED "."] [:UNRESERVED [:DIGIT "0"]] [:UNRESERVED "."] [:UNRESERVED [:DIGIT "2"]] [:UNRESERVED "."] [:UNRESERVED [:DIGIT "1"]] [:UNRESERVED [:DIGIT "6"]]]] ":" [:PORT [:DIGIT "8"] [:DIGIT "0"]]] [:PATH-ABEMPTY "/" [:SEGMENT]]]]`},
		{"urn:oasis:names:specification:docbook:dtd:xml:4.1.2", `[:URI [:SCHEME [:ALPHA "u"] [:ALPHA "r"] [:ALPHA "n"]] ":" [:HIER-PART [:PATH-ROOTLESS [:SEGMENT-NZ [:PCHAR [:UNRESERVED [:ALPHA "o"]]] [:PCHAR [:UNRESERVED [:ALPHA "a"]]] [:PCHAR [:UNRESERVED [:ALPHA "s"]]] [:PCHAR [:UNRESERVED [:ALPHA "i"]]] [:PCHAR [:UNRESERVED [:ALPHA "s"]]] [:PCHAR ":"] [:PCHAR [:UNRESERVED [:ALPHA "n"]]] [:PCHAR [:UNRESERVED [:ALPHA "a"]]] [:PCHAR [:UNRESERVED [:ALPHA "m"]]] [:PCHAR [:UNRESERVED [:ALPHA "e"]]] [:PCHAR [:UNRESERVED [:ALPHA "s"]]] [:PCHAR ":"] [:PCHAR [:UNRESERVED [:ALPHA "s"]]] [:PCHAR [:UNRESERVED [:ALPHA "p"]]] [:PCHAR [:UNRESERVED [:ALPHA "e"]]] [:PCHAR [:UNRESERVED [:ALPHA "c"]]] [:PCHAR [:UNRESERVED [:ALPHA "i"]]] [:PCHAR [:UNRESERVED [:ALPHA "f"]]] [:PCHAR [:UNRESERVED [:ALPHA "i"]]] [:PCHAR [:UNRESERVED [:ALPHA "c"]]] [:PCHAR [:UNRESERVED [:ALPHA "a"]]] [:PCHAR [:UNRESERVED [:ALPHA "t"]]] [:PCHAR [:UNRESERVED [:ALPHA "i"]]] [:PCHAR [:UNRESERVED [:ALPHA "o"]]] [:PCHAR [:UNRESERVED [:ALPHA "n"]]] [:PCHAR ":"] [:PCHAR [:UNRESERVED [:ALPHA "d"]]] [:PCHAR [:UNRESERVED [:ALPHA "o"]]] [:PCHAR [:UNRESERVED [:ALPHA "c"]]] [:PCHAR [:UNRESERVED [:ALPHA "b"]]] [:PCHAR [:UNRESERVED [:ALPHA "o"]]] [:PCHAR [:UNRESERVED [:ALPHA "o"]]] [:PCHAR [:UNRESERVED [:ALPHA "k"]]] [:PCHAR ":"] [:PCHAR [:UNRESERVED [:ALPHA "d"]]] [:PCHAR [:UNRESERVED [:ALPHA "t"]]] [:PCHAR [:UNRESERVED [:ALPHA "d"]]] [:PCHAR ":"] [:PCHAR [:UNRESERVED [:ALPHA "x"]]] [:PCHAR [:UNRESERVED [:ALPHA "m"]]] [:PCHAR [:UNRESERVED [:ALPHA "l"]]] [:PCHAR ":"] [:PCHAR [:UNRESERVED [:DIGIT "4"]]] [:PCHAR [:UNRESERVED "."]] [:PCHAR [:UNRESERVED [:DIGIT "1"]]] [:PCHAR [:UNRESERVED "."]] [:PCHAR [:UNRESERVED [:DIGIT "2"]]]]]]]`},
		{"ldap://[2001:db8::7]/c=GB?objectClass?one", `[:URI [:SCHEME [:ALPHA "l"] [:ALPHA "d"] [:ALPHA "a"] [:ALPHA "p"]] ":" [:HIER-PART "//" [:AUTHORITY [:HOST [:IP-LITERAL "[" [:IPV6ADDRESS [:H16 [:HEXDIG "2"] [:HEXDIG "0"] [:HEXDIG "0"] [:HEXDIG "1"]] ":" [:H16 [:HEXDIG "d"] [:HEXDIG "b"] [:HEXDIG "8"]] "::" [:H16 [:HEXDIG "7"]]] "]"]]] [:PATH-ABEMPTY "/" [:SEGMENT [:PCHAR [:UNRESERVED [:ALPHA "c"]]] [:PCHAR [:SUB-DELIMS "="]] [:PCHAR [:UNRESERVED [:ALPHA "G"]]] [:PCHAR [:UNRESERVED [:ALPHA "B"]]]]]] "?" [:QUERY [:PCHAR [:UNRESERVED [:ALPHA "o"]]] [:PCHAR [:UNRESERVED [:ALPHA "b"]]] [:PCHAR [:UNRESERVED [:ALPHA "j"]]] [:PCHAR [:UNRESERVED [:ALPHA "e"]]] [:PCHAR [:UNRESERVED [:ALPHA "c"]]] [:PCHAR [:UNRESERVED [:ALPHA "t"]]] [:PCHAR [:UNRESERVED [:ALPHA "C"]]] [:PCHAR [:UNRESERVED [:ALPHA "l"]]] [:PCHAR [:UNRESERVED [:ALPHA "a"]]] [:PCHAR [:UNRESERVED [:ALPHA "s"]]] [:PCHAR [:UNRESERVED [:ALPHA "s"]]] "?" [:PCHAR [:UNRESERVED [:ALPHA "o"]]] [:PCHAR [:UNRESERVED [:ALPHA "n"]]] [:PCHAR [:UNRESERVED [:ALPHA "e"]]]]]`},
	} {
		checkABNFParse(t, p, tt.input, tt.want)
	}
}

func TestABNFPhoneURI(t *testing.T) {
	p := abnfFromFile(t, "testdata/phone_uri.txt")
	const input = "tel:+1-201-555-0123"
	const want = `[:TELEPHONE-URI "tel:" [:TELEPHONE-SUBSCRIBER [:GLOBAL-NUMBER [:GLOBAL-NUMBER-DIGITS "+" [:DIGIT "1"]` +
		` [:PHONEDIGIT [:VISUAL-SEPARATOR "-"]] [:PHONEDIGIT [:DIGIT "2"]] [:PHONEDIGIT [:DIGIT "0"]] [:PHONEDIGIT [:DIGIT "1"]]` +
		` [:PHONEDIGIT [:VISUAL-SEPARATOR "-"]] [:PHONEDIGIT [:DIGIT "5"]] [:PHONEDIGIT [:DIGIT "5"]] [:PHONEDIGIT [:DIGIT "5"]]` +
		` [:PHONEDIGIT [:VISUAL-SEPARATOR "-"]] [:PHONEDIGIT [:DIGIT "0"]] [:PHONEDIGIT [:DIGIT "1"]] [:PHONEDIGIT [:DIGIT "2"]]` +
		` [:PHONEDIGIT [:DIGIT "3"]]]]]]`
	checkABNFParse(t, p, input, want)
}

func TestABNFGerman(t *testing.T) {
	p := newABNF(t, `
; a parser for the German programming language
; http://esolangs.org/wiki/German

S = <*1space> (A / B) *(<space> (A / B)) <*1space>
A = #'BEER'
B = #'SCHNITZEL'
space = #'\s+'
`)
	checkABNFParse(t, p, ` BEER SCHNITZEL BEER BEER SCHNITZEL SCHNITZEL
                     BEER BEER BEER `,
		`[:S [:A "BEER"] [:B "SCHNITZEL"] [:A "BEER"] [:A "BEER"] [:B "SCHNITZEL"] [:B "SCHNITZEL"] [:A "BEER"] [:A "BEER"] [:A "BEER"]]`)
}

func TestABNFLookaheadABC(t *testing.T) {
	p := newABNF(t, `
		S = &(A 'c') 1*'a' B
		A = 'a' [A] 'b'
		<B> = 'b' [B] 'c'`)
	checkABNFParse(t, p, "aaaabbbbcccc", `[:S "a" "a" "a" "a" "b" "b" "b" "b" "c" "c" "c" "c"]`)

	tree, err := p.Parse("aaabbbc", insta.Total())
	if err == nil {
		t.Error("total parse: no error")
	}
	const want = `[:S "a" "a" "a" "b" "b" "b" "c" [:instaparse/failure ""] [:instaparse/failure ""]]`
	if got := tree.String(); got != want {
		t.Errorf("total parse:\ngot  %s\nwant %s", got, want)
	}
}

func TestABNFRepetitionRules(t *testing.T) {
	p := newABNF(t, `
		S = A B C D E FG
		A = *'a'
		B = 2*'b'
		C = *2'c'
		D = 2'd'
		E = 2*4'e'
		FG = 2('f' 'g')`)
	for _, input := range []string{"aabbccddeefgfg", "bbbbbbddeeeefgfg", "bbcddeefgfg"} {
		if _, err := p.Parse(input); err != nil {
			t.Errorf("Parse(%q): %v", input, err)
		}
	}
	for _, input := range []string{"", "bccddeefgfg", "aaaabbbbcccddeefgfg", "aabbccddeefg", "aabbccddeeffgg"} {
		checkABNFParse(t, p, input, "")
	}
}

func TestABNFUnicode(t *testing.T) {
	const poop = "\U0001F4A9"
	for _, tt := range []struct{ grammar, input, want string }{
		{`S = %x1F4A9`, poop, `[:S "` + poop + `"]`},
		{`S = %x1F4A9`, poop + poop, ""},
		{`S = %x1F4A9`, poop[:1], ""},
		{`S = %x1F4A9`, poop[1:], ""},
		{`S = %x1F4A8-1F4A9`, poop, `[:S "` + poop + `"]`},
		{`S = %x1F4A8-1F4A9`, poop + poop, ""},
		{`S = %x1F4A8-1F4A9`, poop[:1], ""},
		{`S = %x1F4A8-1F4A9`, poop[1:], ""},
		{`S = %x1F4A9.1F4A9.1F4A9`, poop + poop + poop, `[:S "` + poop + `" "` + poop + `" "` + poop + `"]`},
		{`S = %x1F4A9.1F4A9.1F4A9`, poop, ""},
		{`S = 1*%x0-10FFFF`, "aé\U0010FFFF", "[:S \"a\" \"é\" \"\U0010FFFF\"]"},
		{`S = #'\p{Greek}+' ; Ωμέγα`, "λόγος", `[:S "λόγος"]`},
	} {
		checkABNFParse(t, newABNF(t, tt.grammar), tt.input, tt.want)
	}

	trees, err := newABNF(t, `S = %x1F4A9`).ParseAll(poop)
	if err != nil || len(trees) != 1 {
		t.Errorf("ParseAll = %v, %v; want a single tree", trees, err)
	}
}

func TestABNFExprCombined(t *testing.T) {
	g := insta.Grammar{{Name: "S", Expr: insta.Must(insta.ABNFExpr("A / B"))}}
	g = append(g, insta.Must(insta.ParseABNF("<A> = 1*'a'"))...)
	g = append(g, insta.Rule{Name: "B", Expr: insta.Must(insta.ABNFExpr("'='"))})
	p := insta.Must(insta.NewFromGrammar(g))
	checkABNFParse(t, p, "aAaa", `[:S "a" "a" "a" "a"]`)
	checkABNFParse(t, p, "=", `[:S [:B "="]]`)
}

func TestABNFExpr(t *testing.T) {
	upper := insta.WithUppercaseRules()
	for _, tt := range []struct {
		rhs  string
		opts []insta.Option
		want string // Go syntax
	}{
		{rhs: `'x'`, want: `insta.StringCI("x")`},
		{rhs: "\n 'x' ; comment", want: `insta.StringCI("x")`},
		{rhs: `'x'`, opts: []insta.Option{insta.WithStringCI(false)}, want: `insta.String("x")`},
		{rhs: `foo`, want: `insta.NT("foo")`},
		{rhs: `foo`, opts: []insta.Option{upper}, want: `insta.NT("FOO")`},
		// An option for the input format has no effect.
		{rhs: `*a`, opts: []insta.Option{insta.WithInputFormat(insta.EBNF)}, want: `insta.Star(insta.NT("a"))`},
	} {
		e, err := insta.ABNFExpr(tt.rhs, tt.opts...)
		if err != nil {
			t.Errorf("ABNFExpr(%q): %v", tt.rhs, err)
		} else if got := e.GoString(); got != tt.want {
			t.Errorf("ABNFExpr(%q) = %s, want %s", tt.rhs, got, tt.want)
		}
	}
	// Core rules are the caller's business.
	e := insta.Must(insta.ABNFExpr("DIGIT"))
	if _, err := insta.NewFromGrammar(insta.Grammar{{Name: "S", Expr: e}}); err == nil {
		t.Error("grammar with undefined DIGIT was accepted")
	}
}

// TestABNFNotation checks the expression that each construct stands for.
func TestABNFNotation(t *testing.T) {
	for _, tt := range []struct{ rhs, want string }{
		{`a / b/c`, `a | b | c`},
		{`a b  c`, `a b c`},
		{`a b / c`, `a b | c`},
		{`a (b / c)`, `a (b | c)`},
		{`( a )`, `a`},
		{`[a b]`, `(a b)?`},
		{`[ a / b ]`, `(a | b)?`},
		{`<a>`, `<a>`},
		{`< a b > c`, `<a b> c`},
		{`&a b`, `&a b`},
		{`& (a b) c`, `&(a b) c`},
		{`!a b`, `!a b`},
		{`! 'x' b`, `!"x" b`},
		{`*!a`, `(!a)*`},

		{`*a`, `a*`},
		{`* a`, `a*`},
		{`0*a`, `a*`},
		{`1*a`, `a+`},
		{`*1a`, `a?`},
		{`0*1a`, `a?`},
		{`3a`, `a{3}`},
		{`3*3a`, `a{3}`},
		{`1a`, `a{1}`},
		{`0a`, `a{0}`},
		{`2*a`, `a{2,}`},
		{`*5a`, `a{0,5}`},
		{`2*5 a`, `a{2,5}`},
		{`2*5(a b)`, `(a b){2,5}`},
		{`2[a]`, `a?{2}`},

		{`"a'b"`, `"a'b"`},
		{`'a"b'`, `"a\"b"`},
		{`"\n"`, `"\\n"`},
		{`"; no comment"`, `"; no comment"`},
		{`""`, `ε`},
		{`'' a`, `a`},

		{`#'a+'`, `#"a+"`},
		{`#"a+"`, `#"a+"`},
		{`#'it\'s'`, `#"it's"`},
		{`#"\"\d"`, `#"\"\d"`},

		{`%b1000001`, `%x0041`},
		{`%d65`, `%x0041`},
		{`%x41`, `%x0041`},
		{`%X4a`, `%x004a`},
		{`%d0000000000065`, `%x0041`},
		{`%d13.10`, `%x000d %x000a`},
		{`%b1.10.11`, `%x0001 %x0002 %x0003`},
		{`%x30-39`, `%x0030-0039`},
		{`%b0-1`, `%x0000-0001`},
		{`%d97-97`, `%x0061`},
		{`%x0-10FFFF`, `%x0000-10ffff`},
		{`2%x41.42`, `(%x0041 %x0042){2}`},

		{"a ; one\n ; two\r\n b", `a b`},
		{"a;c\n b", `a b`},
		{"a ; one\r b", `a b`},
		{"( ; one\n a ; two\n / ; three\n b ; four\n )", `a | b`},
		{"a\n\tb", `a b`},
		{`a ;`, `a`},
	} {
		e, err := insta.ABNFExpr(tt.rhs)
		if err != nil {
			t.Errorf("ABNFExpr(%q): %v", tt.rhs, err)
		} else if got := e.String(); got != tt.want {
			t.Errorf("ABNFExpr(%q) = %s, want %s", tt.rhs, got, tt.want)
		}
	}
}

func TestABNFRules(t *testing.T) {
	upper := insta.WithUppercaseRules()
	for _, tt := range []struct {
		name  string
		rules string
		opts  []insta.Option
		want  string
	}{
		{"simple", "a = b\nb = 'x'", nil, "a = b\nb = \"x\""},
		{"one line", "a=b b=c c='x'", nil, "a = b\nb = c\nc = \"x\""},
		{"comments", "; head\na = 'x' ; tail\n; between\nb = 'y'\n;end", nil, "a = \"x\"\nb = \"y\""},
		{"crlf", "a = 'x'\r\nb = 'y'\r\n", nil, "a = \"x\"\nb = \"y\""},
		{"hidden tag", "<a> = 'x'\n< b > = <'y'>", nil, "<a> = \"x\"\n<b> = <\"y\">"},
		{"incremental", "a = 'x'\nb = 'z'\na =/ 'y'", nil, "a = \"x\" | \"y\"\nb = \"z\""},
		{"repeated", "a = 'x'\na = 'y'", nil, "a = \"x\" | \"y\""},
		{"only incremental", "a =/ 'x'", nil, "a = \"x\""},
		{"hidden first", "<a> = 'x'\na =/ 'y'", nil, "<a> = \"x\" | \"y\""},
		{"hidden second", "a = 'x'\n<a> =/ 'y'", nil, "<a> = \"x\" | \"y\""},
		{"hidden both", "<a> = 'x'\n<a> =/ 'y'", nil, "<a> = \"x\" | \"y\""},
		{"hidden content", "a = <'x'>\na =/ 'y'", nil, "a = <\"x\"> | \"y\""},
		{"case-sensitive names", "a = A\nA = 'x'", nil, "a = A\nA = \"x\""},
		{"uppercase names", "foo = Bar\nbAR = 'x'\nFoo =/ 'y'", []insta.Option{upper}, "FOO = BAR | \"y\"\nBAR = \"x\""},
		{"core", "a = SP / b\nb = DIGIT SP", nil, "a = SP | b\nb = DIGIT SP\nDIGIT = #\"[0-9]\"\nSP = \" \""},
		{"core in lower case", "a = digit", []insta.Option{upper}, "A = DIGIT\nDIGIT = #\"[0-9]\""},
		{"core redefined", "a = DIGIT\nDIGIT = '0'", nil, "a = DIGIT\nDIGIT = \"0\""},
		{"core extended", "a = DIGIT\nDIGIT =/ '0'", nil, "a = DIGIT\nDIGIT = \"0\""},
		{"undefined", "a = b", nil, "a = b"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			g, err := insta.ParseABNF(tt.rules, tt.opts...)
			if err != nil {
				t.Fatal(err)
			}
			if got := g.String(); got != tt.want {
				t.Errorf("got\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

func TestABNFTrees(t *testing.T) {
	for _, tt := range []struct{ grammar, input, want string }{
		{"S = a / b\na = 'x'\nb = 'y'", "Y", `[:S [:b "y"]]`},
		{"S = a\n<a> = 'x'\na =/ 'y'", "y", `[:S "y"]`},
		{"S = 'a' <','> 'b'", "a,b", `[:S "a" "b"]`},
		{"S = !'ab' 1*ALPHA", "ac", `[:S [:ALPHA "a"] [:ALPHA "c"]]`},
		{"S = !'ab' 1*ALPHA", "abc", ""},
		{"S = 0'x' 'y'", "y", `[:S "y"]`},
		{"S = 0'x' 'y'", "xy", ""},
		{"S = 2*3'x'", "x", ""},
		{"S = 2*3'x'", "xxx", `[:S "x" "x" "x"]`},
		{"S = 2*3'x'", "xxxx", ""},
		{"S = %x61", "A", ""},
		{"S = ''", "", `[:S]`},
		{"start = [start] 'a'", "aa", `[:start [:start "a"] "a"]`},
	} {
		checkABNFParse(t, newABNF(t, tt.grammar), tt.input, tt.want)
	}
}

func TestABNFCharRange(t *testing.T) {
	p := newABNF(t, "S = %d42-91")
	for r := rune(0); r < 128; r++ {
		_, err := p.Parse(string(r))
		if got, want := err == nil, 42 <= r && r <= 91; got != want {
			t.Errorf("%q: accepted = %t, want %t", r, got, want)
		}
	}
}

func TestABNFCoreCharacters(t *testing.T) {
	in := func(set string) func(rune) bool {
		return func(r rune) bool { return strings.ContainsRune(set, r) }
	}
	const digits = "0123456789"
	for name, want := range map[string]func(rune) bool{
		"ALPHA":  func(r rune) bool { return 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' },
		"BIT":    in("01"),
		"CHAR":   func(r rune) bool { return 0x01 <= r && r <= 0x7F },
		"CR":     in("\r"),
		"CTL":    func(r rune) bool { return r <= 0x1F || r == 0x7F },
		"DIGIT":  in(digits),
		"DQUOTE": in(`"`),
		"HEXDIG": in(digits + "abcdefABCDEF"),
		"HTAB":   in("\t"),
		"LF":     in("\n"),
		"LWSP":   in(" \t"),
		"OCTET":  func(r rune) bool { return r <= 0xFF },
		"SP":     in(" "),
		"VCHAR":  func(r rune) bool { return 0x21 <= r && r <= 0x7E },
		"WSP":    in(" \t"),
	} {
		p := newABNF(t, "<S> = "+name)
		for r := rune(0); r <= 0x17F; r++ {
			tree, err := p.Parse(string(r))
			if got := err == nil; got != want(r) {
				t.Errorf("%s: %q accepted = %t, want %t", name, r, got, want(r))
			}
			if err == nil && (tree.Text() != string(r) || tree.Child(name) == nil) {
				t.Errorf("%s: %q parsed as %s", name, r, tree)
			}
		}
	}
}

func TestABNFCoreSequences(t *testing.T) {
	for _, tt := range []struct{ rule, input, want string }{
		{"CRLF", "\r\n", `[:S [:CRLF "\r\n"]]`},
		{"CRLF", "\n", ""},
		{"LWSP", "", `[:S [:LWSP]]`},
		{"LWSP", "\r\n \r\n\t", `[:S [:LWSP "\r\n" " " "\r\n" "\t"]]`},
		{"LWSP", "\r\n", ""},
	} {
		checkABNFParse(t, newABNF(t, "S = "+tt.rule), tt.input, tt.want)
	}
}

func TestStringCI(t *testing.T) {
	const grammar = "S = 'Hi'"
	ebnf, abnf := insta.WithInputFormat(insta.EBNF), insta.WithInputFormat(insta.ABNF)
	ci, cs := insta.WithStringCI(true), insta.WithStringCI(false)
	fromExpr := func(e *insta.Expr, err error) *insta.Parser {
		return insta.Must(insta.NewFromGrammar(insta.Grammar{{Name: "S", Expr: insta.Must(e, err)}}))
	}
	for _, tt := range []struct {
		name   string
		parser *insta.Parser
		ci     bool
	}{
		{"EBNF", insta.MustNew(grammar, ebnf), false},
		{"EBNF sensitive", insta.MustNew(grammar, ebnf, cs), false},
		{"EBNF insensitive", insta.MustNew(grammar, ebnf, ci), true},
		{"EBNFExpr", fromExpr(insta.EBNFExpr("'Hi'")), false},
		{"EBNFExpr insensitive", fromExpr(insta.EBNFExpr("'Hi'", ci)), true},
		{"ABNF", insta.MustNew(grammar, abnf), true},
		{"ABNF sensitive", insta.MustNew(grammar, abnf, cs), false},
		{"ABNF insensitive", insta.MustNew(grammar, abnf, ci), true},
		{"ABNFExpr", fromExpr(insta.ABNFExpr("'Hi'")), true},
		{"ABNFExpr sensitive", fromExpr(insta.ABNFExpr("'Hi'", cs)), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			checkABNFParse(t, tt.parser, "Hi", `[:S "Hi"]`)
			want := ""
			if tt.ci {
				want = `[:S "Hi"]`
			}
			checkABNFParse(t, tt.parser, "hi", want)
		})
	}
}

func TestABNFSyntaxErrors(t *testing.T) {
	for _, tt := range []struct {
		rules        string
		line, column int
	}{
		{"", 1, 1},
		{"; only a comment", 1, 17},
		{"a", 1, 2},
		{"a = ", 1, 5},
		{"a = b\nc = ?", 2, 5},
		{"a = 'x' |", 1, 9},
		{"a = (b", 1, 7},
		{"a = 'x", 1, 5},
		{"a = 'ü'", 1, 5},
		{"a = b(c)", 1, 6},
		{"a = 2 * b", 1, 7},
		{"a = %b2", 1, 5},
		{"a = %b12", 1, 8},
		{"a = %x41-", 1, 9},
		{"a = %x41-42.43", 1, 12},
		{"a_b = 'x'", 1, 2},
		{"1a = 'x'", 1, 1},
	} {
		_, err := insta.ParseABNF(tt.rules)
		if _, ok := errors.AsType[*insta.GrammarError](err); !ok {
			t.Errorf("ParseABNF(%q): error %v is not a *GrammarError", tt.rules, err)
		}
		pe, ok := errors.AsType[*insta.ParseError](err)
		if !ok {
			t.Errorf("ParseABNF(%q): error %v is not a *ParseError", tt.rules, err)
		} else if pe.Pos.Line != tt.line || pe.Pos.Column != tt.column {
			t.Errorf("ParseABNF(%q): %v, want line %d, column %d", tt.rules, err, tt.line, tt.column)
		}
	}
	_, err := insta.ABNFExpr("a = b")
	if _, ok := errors.AsType[*insta.ParseError](err); !ok {
		t.Errorf("ABNFExpr of a rule: error %v is not a *ParseError", err)
	}
}

func TestABNFValueErrors(t *testing.T) {
	const huge = "99999999999999999999"
	for _, tt := range []struct{ rhs, want string }{
		{"%x110000", "%x110000: 110000 is not a Unicode code point"},
		{"%d" + huge, "not a Unicode code point"},
		{"%x41.110000", "not a Unicode code point"},
		{"%x41-110000", "not a Unicode code point"},
		{"%x110000-110001", "not a Unicode code point"},
		{"%x39-30", "character range %x39-30: minimum exceeds maximum"},
		{"3*2'x'", "repetition 3*2: minimum exceeds maximum"},
		{"1*0'x'", "minimum exceeds maximum"},
		{huge + "'x'", "repetition count " + huge + " out of range"},
		{huge + "*'x'", "out of range"},
		{"*" + huge + "'x'", "out of range"},
		{"'a' [<3*2'x'>]", "minimum exceeds maximum"},
	} {
		_, exprErr := insta.ABNFExpr(tt.rhs)
		_, rulesErr := insta.ParseABNF("s = " + tt.rhs)
		for _, err := range []error{exprErr, rulesErr} {
			if _, ok := errors.AsType[*insta.GrammarError](err); !ok {
				t.Errorf("%s: error %v is not a *GrammarError", tt.rhs, err)
			} else if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("%s: error %q does not mention %q", tt.rhs, err, tt.want)
			}
		}
		if ge, ok := errors.AsType[*insta.GrammarError](rulesErr); ok && ge.Rule != "s" {
			t.Errorf("%s: error is for rule %q, want s", tt.rhs, ge.Rule)
		}
	}
}

func TestABNFBuildErrors(t *testing.T) {
	for _, tt := range []struct{ rules, want string }{
		{"a = b", "b occurs on the right-hand side"},
		{"a = digit", "digit occurs on the right-hand side"},
		{"a = #'('", "missing closing )"},
	} {
		_, err := insta.New(tt.rules, insta.WithInputFormat(insta.ABNF))
		if ge, ok := errors.AsType[*insta.GrammarError](err); !ok || ge.Rule != "a" {
			t.Errorf("New(%q): error %v is not a *GrammarError for rule a", tt.rules, err)
		} else if !strings.Contains(err.Error(), tt.want) {
			t.Errorf("New(%q): error %q does not mention %q", tt.rules, err, tt.want)
		}
	}
}

// FuzzParseABNF checks that no grammar text causes a panic. Run it with
// -fuzzminimizetime=10x, or minimizing takes up most of the time.
func FuzzParseABNF(f *testing.F) {
	for _, name := range []string{"testdata/abnf_uri.txt", "testdata/phone_uri.txt"} {
		text, err := os.ReadFile(name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(string(text))
	}
	for _, seed := range []string{
		"",
		"S = &(A 'c') 1*'a' B\nA = 'a' [A] 'b'\n<B> = 'b' [B] 'c'",
		"a = 2*4'x' / 3\"y\" / *1b ; comment\r\nb =/ !<DIGIT> #'\\d+' #\"\\\"\"",
		"a = %b1.0 / %d48-57 / %X10FFFF",
		"a = %x110000 / %x2-1 / 3*2b / 99999999999999999999b",
		"a = #'('",
		"a = ''\nA = ALPHA LWSP",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, rules string) {
		for _, opts := range [][]insta.Option{nil, {insta.WithUppercaseRules(), insta.WithStringCI(false)}} {
			_, err := insta.New(rules, append(opts, insta.WithInputFormat(insta.ABNF))...)
			if _, ok := errors.AsType[*insta.GrammarError](err); err != nil && !ok {
				t.Errorf("error %v is not a *GrammarError", err)
			}
			g, err := insta.ParseABNF(rules, opts...)
			if err != nil {
				continue
			}
			if len(g) == 0 {
				t.Error("no rules and no error")
			}
			if s := g.String(); utf8.ValidString(rules) && !utf8.ValidString(s) {
				t.Errorf("grammar prints as invalid UTF-8: %q", s)
			}
		}
		if _, err := insta.ABNFExpr(rules); err != nil {
			if _, ok := errors.AsType[*insta.GrammarError](err); !ok {
				t.Errorf("error %v is not a *GrammarError", err)
			}
		}
	})
}
