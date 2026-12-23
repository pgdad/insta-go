package insta_test

// The tutorial and the README show these examples; docs_test.go keeps them in
// step. After changing an example, run
//
//	go test -run TestDocs -update .

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing/fstest"

	insta "github.com/pgdad/insta-go"
	"github.com/pgdad/insta-go/viz"
)

func Example() {
	// Addition and subtraction, grouping to the left as usual.
	p, err := insta.New(`
		expr   = number | add | sub
		add    = expr <'+'> number
		sub    = expr <'-'> number
		number = #'[0-9]+'`)
	if err != nil {
		panic(err)
	}
	tree, err := p.Parse("7-4+2")
	if err != nil {
		panic(err)
	}
	fmt.Println(tree)
	// Output:
	// [:expr [:add [:expr [:sub [:expr [:number "7"]] [:number "4"]]] [:number "2"]]]
}

func ExampleNew() {
	p, err := insta.New(`
		S  = AB*
		AB = A B
		A  = 'a'+
		B  = 'b'+`)
	if err != nil {
		panic(err)
	}
	tree, err := p.Parse("aaaaabbbaaaabb")
	if err != nil {
		panic(err)
	}
	fmt.Println(tree)
	// Output:
	// [:S [:AB [:A "a" "a" "a" "a" "a"] [:B "b" "b" "b"]] [:AB [:A "a" "a" "a" "a"] [:B "b" "b"]]]
}

func ExampleNew_notation() {
	p := insta.MustNew(`
		S:={AB}  ;
		AB ::= (A, B)
		A : "a" + ;
		B ='b' + ; (* a comment (* with another one inside *) *)`)
	fmt.Println(p)
	// Output:
	// S = AB*
	// AB = A B
	// A = "a"+
	// B = "b"+
}

func ExampleNew_error() {
	_, err := insta.New(`
		S = A B
		A = 'a'`)
	fmt.Println(err)

	// If the notation itself is malformed, the cause is a *ParseError.
	_, err = insta.New(`S = 'a' | | 'b'`)
	var pe *insta.ParseError
	if errors.As(err, &pe) {
		fmt.Printf("malformed at line %d, column %d\n", pe.Pos.Line, pe.Pos.Column)
	}
	// Output:
	// invalid grammar: rule S: B occurs on the right-hand side of the grammar, but not on the left
	// malformed at line 1, column 11
}

func ExampleNew_escapes() {
	// In a raw string literal the grammar's escapes need no doubling.
	p := insta.MustNew(`
		line   = quoted <'\t'> path <'\n'>
		quoted = <'"'> #'[^"]*' <'"'>
		path   = #'[a-z\\]+'`)
	tree, _ := p.Parse("\"it's\"\tc\\temp\n")
	fmt.Println(tree)
	fmt.Println(tree.Child("path").Text())
	// Output:
	// [:line [:quoted "it's"] [:path "c\\temp"]]
	// c\temp
}

func ExampleMustNew() {
	greeting := insta.MustNew(`greeting = 'hello' | 'hi'`)
	fmt.Println(greeting.Parse("hi"))
	// Output:
	// [:greeting "hi"] <nil>
}

func ExampleNewFromFile() {
	p, err := insta.NewFromFile("testdata/docs/ab.ebnf")
	if err != nil {
		panic(err)
	}
	fmt.Println(p)
	// Output:
	// S = AB*
	// AB = A B
	// A = "a"+
	// B = "b"+
}

func ExampleNewFromFS() {
	// In a real program this would more likely be an embed.FS.
	fsys := fstest.MapFS{
		"greeting.ebnf": {Data: []byte(`greeting = 'hello' | 'hi'`)},
	}
	p, err := insta.NewFromFS(fsys, "greeting.ebnf")
	if err != nil {
		panic(err)
	}
	fmt.Println(p.Parse("hello"))
	// Output:
	// [:greeting "hello"] <nil>
}

func ExampleNewFromReader() {
	p, err := insta.NewFromReader(strings.NewReader(`greeting = 'hello' | 'hi'`))
	if err != nil {
		panic(err)
	}
	fmt.Println(p.Parse("hello"))
	// Output:
	// [:greeting "hello"] <nil>
}

func ExampleNode() {
	p := insta.MustNew(`
		pairs = (pair <#'\s*'>)*
		pair  = key <'='> value
		key   = #'\w+'
		value = #'\w+'`)
	tree, err := p.Parse("host=localhost port=8080")
	if err != nil {
		panic(err)
	}
	for pair := range tree.Nodes() {
		key, value := pair.Child("key"), pair.Child("value")
		fmt.Printf("%s: %s -> %s\n", pair.Tag, key.Text(), value.Text())
	}
	// Output:
	// pair: host -> localhost
	// pair: port -> 8080
}

func ExampleNode_All() {
	p := insta.MustNew(`
		list = <'('> (list | atom)* <')'>
		atom = #'\w+' <#'\s*'>`)
	tree, _ := p.Parse("(a (b c)(d))")
	for n := range tree.All() {
		if n.Tag == "atom" {
			fmt.Println(n.Text())
		}
	}
	// Output:
	// a
	// b
	// c
	// d
}

func ExampleNode_Equal() {
	p := insta.MustNew(`S = <' '>* 'a' <' '>*`)
	x, _ := p.Parse("a")
	y, _ := p.Parse("  a ")
	fmt.Println(x.Equal(y)) // positions do not matter
	fmt.Println(x.Equal(insta.NewNode("S", "a")))
	fmt.Println(x.Equal(insta.NewNode("S", "b")))
	// Output:
	// true
	// true
	// false
}

func ExampleNode_Format() {
	p := insta.MustNew(`S = A B; A = 'a'+; B = 'b'+`)
	tree, _ := p.Parse("aab")
	fmt.Println(tree.Format(insta.Hiccup))
	fmt.Println(tree.Format(insta.Enlive))
	// Output:
	// [:S [:A "a" "a"] [:B "b"]]
	// {:tag :S, :content ({:tag :A, :content ("a" "a")} {:tag :B, :content ("b")})}
}

func ExampleNode_Span() {
	p := insta.MustNew(`
		S  = AB*
		AB = A B
		A  = 'a'+
		B  = 'b'+`)
	text := "aaaabbbaabbab"
	tree, _ := p.Parse(text)
	for n := range tree.Nodes() {
		start, end, _ := n.Span()
		fmt.Println(start, end, text[start:end])
	}
	// Output:
	// 0 7 aaaabbb
	// 7 11 aabb
	// 11 13 ab
}

func ExampleWithOutputFormat() {
	p := insta.MustNew(`S = A B; A = 'a'+; B = 'b'+`, insta.WithOutputFormat(insta.Enlive))
	fmt.Println(p.Parse("aab"))
	// Output:
	// {:tag :S, :content ({:tag :A, :content ("a" "a")} {:tag :B, :content ("b")})} <nil>
}

func ExampleNew_treeStructure() {
	p := insta.MustNew(`
		S  = AB*
		AB = 'a'+ 'b'+`)
	fmt.Println(p.Parse("aabab"))

	p = insta.MustNew(`S = ('a'+ 'b'+)*`)
	fmt.Println(p.Parse("aabab"))
	// Output:
	// [:S [:AB "a" "a" "b"] [:AB "a" "b"]] <nil>
	// [:S "a" "a" "b" "a" "b"] <nil>
}

func ExampleNew_hideContent() {
	p := insta.MustNew(`
		wrapped = '(' letters ')'
		letters = ('a' | 'b')*`)
	fmt.Println(p.Parse("(aba)"))

	p = insta.MustNew(`
		wrapped = <'('> letters <')'>
		letters = ('a' | 'b')*`)
	fmt.Println(p.Parse("(aba)"))
	// Output:
	// [:wrapped "(" [:letters "a" "b" "a"] ")"] <nil>
	// [:wrapped [:letters "a" "b" "a"]] <nil>
}

func ExampleNew_hideTags() {
	p := insta.MustNew(`
		wrapped   = <'('> letters <')'>
		<letters> = ('a' | 'b')*`)
	fmt.Println(p.Parse("(aba)"))
	// Output:
	// [:wrapped "a" "b" "a"] <nil>
}

func ExampleUnhide() {
	p := insta.MustNew(`
		<wrapped> = <'('> letters <')'>
		<letters> = ('a' | 'b')*`)
	fmt.Println(p.Parse("(aba)"))
	fmt.Println(p.Parse("(aba)", insta.Unhide(insta.UnhideContent)))
	fmt.Println(p.Parse("(aba)", insta.Unhide(insta.UnhideTags)))
	fmt.Println(p.Parse("(aba)", insta.Unhide(insta.UnhideAll)))
	// Output:
	// ("a" "b" "a") <nil>
	// ("(" "a" "b" "a" ")") <nil>
	// [:wrapped [:letters "a" "b" "a"]] <nil>
	// [:wrapped "(" [:letters "a" "b" "a"] ")"] <nil>
}

func ExampleNew_recursion() {
	right := insta.MustNew(`S = 'a' S | Epsilon`)
	fmt.Println(right.Parse("aaaa"))

	left := insta.MustNew(`S = S 'a' | Epsilon`)
	fmt.Println(left.Parse("aaaa"))

	repeated := insta.MustNew(`S = 'a'*`)
	fmt.Println(repeated.Parse("aaaa"))
	// Output:
	// [:S "a" [:S "a" [:S "a" [:S "a" [:S]]]]] <nil>
	// [:S [:S [:S [:S [:S] "a"] "a"] "a"] "a"] <nil>
	// [:S "a" "a" "a" "a"] <nil>
}

func ExampleNew_infiniteRecursion() {
	p := insta.MustNew(`S = S`)
	_, err := p.Parse("a")
	fmt.Println(err)
	// Output:
	// parse error at line 1, column 1
}

func ExampleParser_Parse() {
	p := insta.MustNew(`S = 'a' 'b'`)
	tree, err := p.Parse("ab")
	fmt.Println(tree, err)
	tree, err = p.Parse("ac")
	fmt.Println(tree, err)
	// Output:
	// [:S "a" "b"] <nil>
	// nil parse error at line 1, column 2: expected "b" (followed by end-of-string)
}

func ExampleParser_ParseAll() {
	p := insta.MustNew(`
		S = A A
		A = 'a'*`)
	trees, err := p.ParseAll("aaa")
	if err != nil {
		panic(err)
	}
	fmt.Println(len(trees), "parses")
	for _, tree := range trees {
		fmt.Println(tree)
	}
	// Unordered output:
	// 4 parses
	// [:S [:A "a"] [:A "a" "a"]]
	// [:S [:A "a" "a" "a"] [:A]]
	// [:S [:A "a" "a"] [:A "a"]]
	// [:S [:A] [:A "a" "a" "a"]]
}

func ExampleParser_Parses() {
	// The number of parses grows exponentially with the length of the text,
	// but the iterator computes only those that are asked for.
	p := insta.MustNew(`S = S S | 'a'`)
	n := 0
	for tree, err := range p.Parses(strings.Repeat("a", 30)) {
		if err != nil {
			panic(err)
		}
		n++
		if tree.Text() != strings.Repeat("a", 30) {
			panic("not a parse of the text")
		}
		if n == 100 {
			break
		}
	}
	fmt.Println("looked at", n)
	// Output:
	// looked at 100
}

func ExampleRegexp() {
	// A regexp gives a single, greedy match: the first A leaves nothing for
	// the second one.
	p := insta.MustNew(`
		S = A A
		A = #'a*'`)
	trees, _ := p.ParseAll("aaa")
	fmt.Println(trees)

	// This fails for the same reason. The regexp takes the final b as well,
	// and there is no second attempt with a shorter match.
	p = insta.MustNew(`S = #'[ab]+' 'b'`)
	_, err := p.Parse("abb")
	fmt.Println(err)

	// With the repetition in the grammar, all possibilities are explored.
	p = insta.MustNew(`S = #'[ab]'+ 'b'`)
	fmt.Println(p.Parse("abb"))
	// Output:
	// [[:S [:A "aaa"] [:A ""]]]
	// parse error at line 1, column 4: expected "b" (followed by end-of-string)
	// [:S "a" "b" "b"] <nil>
}

func ExampleRegexp_anchors() {
	// The engine sees only the text that is left, so at the beginning of a
	// pattern, ^ and \b always hold.
	p := insta.MustNew(`S = 'x' #'\bfoo'`)
	fmt.Println(p.Parse("xfoo"))

	// At the end of a pattern, \b does what one would expect.
	p = insta.MustNew(`S = #'if\b' #'.*'`)
	_, err := p.Parse("iffy")
	fmt.Println(err)
	// Output:
	// [:S "x" "foo"] <nil>
	// parse error at line 1, column 1: expected #"if\b"
}

func ExampleRegexp_tokens() {
	p := insta.MustNew(`
		sentence   = token (<whitespace> token)*
		<token>    = word | number
		whitespace = #'\s+'
		word       = #'[a-zA-Z]+'
		number     = #'[0-9]+'`)
	fmt.Println(p.Parse("abc 123 def"))
	// Output:
	// [:sentence [:word "abc"] [:number "123"] [:word "def"]] <nil>
}

func ExamplePartial() {
	p := insta.MustNew(`S = 'a'+`)
	trees, _ := p.ParseAll("aaab", insta.Partial())
	for _, tree := range trees {
		fmt.Println(tree)
	}
	// Unordered output:
	// [:S "a"]
	// [:S "a" "a"]
	// [:S "a" "a" "a"]
}

func ExampleLook() {
	p := insta.MustNew(`S = &'ab' ('a' | 'b')+`)
	fmt.Println(p.Parse("abaaab"))
	_, err := p.Parse("bbaaab")
	fmt.Println(err)
	// Output:
	// [:S "a" "b" "a" "a" "a" "b"] <nil>
	// parse error at line 1, column 1: expected "ab"
}

func ExampleLook_contextSensitive() {
	// As many a's as b's as c's, which no context-free grammar can express.
	p := insta.MustNew(`
		S   = &(A 'c') 'a'+ B
		A   = 'a' A? 'b'
		<B> = 'b' B? 'c'`)
	fmt.Println(p.Parse("aaabbbccc"))
	_, err := p.Parse("aaabbbcc")
	fmt.Println(err)
	// Output:
	// [:S "a" "a" "a" "b" "b" "b" "c" "c" "c"] <nil>
	// parse error at line 1, column 9: expected "c" (followed by end-of-string)
}

func ExampleNeg() {
	p := insta.MustNew(`S = !'ab' ('a' | 'b')+`)
	fmt.Println(p.Parse("bbaaab"))
	_, err := p.Parse("abaaab")
	fmt.Println(err)
	// Output:
	// [:S "b" "b" "a" "a" "a" "b"] <nil>
	// parse error at line 1, column 1: expected NOT "ab"
}

func ExampleNeg_keywords() {
	const grammar = `
		sentence   = token (<whitespace> token)*
		whitespace = #'\s+'
		identifier = #'[a-z]+'
		keyword    = 'if' | 'then'`

	ambiguous := insta.MustNew(grammar + `
		<token> = keyword | identifier`)
	trees, _ := ambiguous.ParseAll("if ready then iffy")
	fmt.Println(len(trees), "parses")

	better := insta.MustNew(grammar + `
		<token> = keyword | !(keyword !#'[a-z]') identifier`)
	trees, _ = better.ParseAll("if ready then iffy")
	fmt.Println(len(trees), "parse")
	fmt.Println(trees[0])
	// Output:
	// 4 parses
	// 1 parse
	// [:sentence [:keyword "if"] [:identifier "ready"] [:keyword "then"] [:identifier "iffy"]]
}

func ExampleOrd() {
	p := insta.MustNew(`
		sentence   = token (<whitespace> token)*
		<token>    = keyword / identifier
		whitespace = #'\s+'
		identifier = #'[a-z]+'
		keyword    = 'if' | 'then'`)
	fmt.Println(p.Parse("if ready then go"))

	// The other parses still exist.
	trees, _ := p.ParseAll("if ready then go")
	fmt.Println(len(trees), "parses")
	// Output:
	// [:sentence [:keyword "if"] [:identifier "ready"] [:keyword "then"] [:identifier "go"]] <nil>
	// 4 parses
}

func ExampleParseError() {
	p := insta.MustNew(`
		list   = <'['> number (<','> number)* <']'>
		number = #'[0-9]+'`, insta.WithAutoWhitespace(insta.StandardWhitespace()))
	_, err := p.Parse("[1,\n 22; 3]")

	var pe *insta.ParseError
	if errors.As(err, &pe) {
		fmt.Println("line", pe.Pos.Line, "column", pe.Pos.Column, "offset", pe.Pos.Offset)
		fmt.Printf("%q\n", pe.LineText)
		for _, x := range pe.Expected {
			fmt.Println(x)
		}
	}
	// Output:
	// line 2 column 4 offset 7
	// " 22; 3]"
	// "]"
	// #"\s+"
	// ","
}

func ExampleParseError_Detail() {
	p := insta.MustNew(`
		list   = <'['> number (<','> number)* <']'>
		number = #'[0-9]+'`)
	_, err := p.Parse("[1,22;3]")
	fmt.Println(err)
	fmt.Println()

	var pe *insta.ParseError
	if errors.As(err, &pe) {
		fmt.Print(pe.Detail())
	}
	// Output:
	// parse error at line 1, column 6: expected "]" (followed by end-of-string) or ","
	//
	// Parse error at line 1, column 6:
	// [1,22;3]
	//      ^
	// Expected one of:
	// "]" (followed by end-of-string)
	// ","
}

func ExampleTotal() {
	p := insta.MustNew(`S = 'a'+`)
	tree, err := p.Parse("aaaabaaa", insta.Total())
	fmt.Println(tree)
	fmt.Println(err)
	// Output:
	// [:S "a" "a" "a" "a" [:instaparse/failure "baaa"]]
	// parse error at line 1, column 5: expected "a"
}

func ExampleTotal_context() {
	// The closing quote after "b" is missing. The error is only noticed at
	// the end of the text, but the tree shows where things went wrong.
	p := insta.MustNew(`
		words = (word <' '*>)*
		word  = <'"'> #'[^"]*' <'"'>`)
	text := `"a" "b "c" "d"`
	tree, err := p.Parse(text, insta.Total(), insta.Unhide(insta.UnhideContent))
	fmt.Println(err)
	fmt.Println(tree)
	// Output:
	// parse error at line 1, column 9: expected "\"" or " "
	// [:words [:word "\"" "a" "\""] " " [:word "\"" "b " "\""] [:instaparse/failure "c\" \"d\""]]
}

func ExampleStart() {
	p := insta.MustNew(`
		S  = AB*
		AB = A B
		A  = 'a'+
		B  = 'b'+`)
	fmt.Println(p.Parse("aabb", insta.Start("AB")))
	fmt.Println(p.Parse("aaa", insta.Start("A")))

	_, err := p.Parse("aaa", insta.Start("C"))
	fmt.Println(err, errors.Is(err, insta.ErrUnknownRule))
	// Output:
	// [:AB [:A "a" "a"] [:B "b" "b"]] <nil>
	// [:A "a" "a" "a"] <nil>
	// start rule: unknown rule: C true
}

func ExampleWithStart() {
	p := insta.MustNew(`
		A = 'a'+
		S = A 'b'`, insta.WithStart("S"))
	fmt.Println(p.StartRule())
	fmt.Println(p.Parse("aab"))
	// Output:
	// S
	// [:S [:A "a" "a"] "b"] <nil>
}

func ExampleNewFromGrammar() {
	p, err := insta.NewFromGrammar(insta.Grammar{
		{Name: "S", Expr: insta.Cat(
			insta.Look(insta.Cat(insta.NT("A"), insta.String("c"))),
			insta.Plus(insta.String("a")),
			insta.NT("B"))},
		{Name: "A", Expr: insta.Cat(insta.String("a"), insta.Opt(insta.NT("A")), insta.String("b"))},
		{Name: "B", Expr: insta.HideTag(
			insta.Cat(insta.String("b"), insta.Opt(insta.NT("B")), insta.String("c")))},
	})
	if err != nil {
		panic(err)
	}
	fmt.Println(p)
	fmt.Println(p.Parse("aabbcc"))
	// Output:
	// S = &(A "c") "a"+ B
	// A = "a" A? "b"
	// <B> = "b" B? "c"
	// [:S "a" "a" "b" "b" "c" "c"] <nil>
}

func ExampleParseEBNF() {
	// The rules for A and B are written in EBNF, S is built by hand.
	rules, err := insta.ParseEBNF(`
		A = 'a'*
		B = 'b'+`)
	if err != nil {
		panic(err)
	}
	g := insta.Grammar{{Name: "S", Expr: insta.Alt(insta.NT("A"), insta.NT("B"))}}
	p := insta.Must(insta.NewFromGrammar(append(g, rules...)))
	fmt.Println(p)
	fmt.Println(p.Parse("bbb"))
	// Output:
	// S = A | B
	// A = "a"*
	// B = "b"+
	// [:S [:B "b" "b" "b"]] <nil>
}

func ExampleEBNFExpr() {
	// A list with a configurable separator.
	list := func(item, separator string) *insta.Expr {
		rest := insta.Star(insta.Cat(insta.Hide(insta.String(separator)), insta.NT(item)))
		return insta.Cat(insta.NT(item), rest)
	}
	p := insta.Must(insta.NewFromGrammar(insta.Grammar{
		{Name: "row", Expr: list("cell", ";")},
		{Name: "cell", Expr: insta.Must(insta.EBNFExpr(`#'[^;"]*' | <'"'> #'[^"]*' <'"'>`))},
	}))
	fmt.Println(p.Parse(`a;"b;c";d`))
	// Output:
	// [:row [:cell "a"] [:cell "b;c"] [:cell "d"]] <nil>
}

func ExampleGrammar() {
	base := insta.Must(insta.ParseEBNF(`
		list   = <'('> item* <')'>
		item   = number <' '*>
		number = #'[0-9]+'`))

	// The last definition of a rule wins, so this replaces item.
	extended := append(base, insta.Must(insta.ParseEBNF(`
		item = (number | list) <' '*>`))...)

	p := insta.Must(insta.NewFromGrammar(extended))
	fmt.Println(p)
	fmt.Println(p.Parse("(1 (2 3))"))
	// Output:
	// list = <"("> item* <")">
	// item = (number | list) <" "*>
	// number = #"[0-9]+"
	// [:list [:item [:number "1"]] [:item [:list [:item [:number "2"]] [:item [:number "3"]]]]] <nil>
}

func ExampleRep() {
	p := insta.Must(insta.NewFromGrammar(insta.Grammar{
		{Name: "color", Expr: insta.Cat(insta.Hide(insta.Char('#')), insta.Rep(3, 3, insta.NT("byte")))},
		{Name: "byte", Expr: insta.Rep(2, 2, insta.NT("hex"))},
		{Name: "hex", Expr: insta.HideTag(insta.Alt(insta.CharRange('0', '9'), insta.CharRange('a', 'f')))},
	}))
	fmt.Println(p)
	fmt.Println(p.Parse("#ff8000"))
	// Output:
	// color = <%x0023> byte{3}
	// byte = hex{2}
	// <hex> = %x0030-0039 | %x0061-0066
	// [:color [:byte "f" "f"] [:byte "8" "0"] [:byte "0" "0"]] <nil>
}

func ExampleMatch() {
	// A Go string literal, recognized by the standard library.
	goString := insta.MatcherFunc(func(s string) (int, bool) {
		lit, err := strconv.QuotedPrefix(s)
		return len(lit), err == nil
	})
	p := insta.Must(insta.NewFromGrammar(insta.Grammar{
		{Name: "print", Expr: insta.Cat(insta.Hide(insta.String("print ")), insta.NT("string"))},
		{Name: "string", Expr: insta.Match("Go string literal", goString)},
	}))
	tree, _ := p.Parse(`print "say \"hi\""`)
	fmt.Println(tree.Child("string").Text())

	_, err := p.Parse(`print hi`)
	fmt.Println(err)
	// Output:
	// "say \"hi\""
	// parse error at line 1, column 7: expected Go string literal (followed by end-of-string)
}

func ExampleExpr_GoString() {
	e := insta.Must(insta.EBNFExpr(`'a' B* | <#'\d+'>`))
	fmt.Printf("%#v\n", e)
	// Output:
	// insta.Alt(insta.Cat(insta.String("a"), insta.Star(insta.NT("B"))), insta.Hide(insta.Regexp("\\d+")))
}

func ExampleWithNamespacedRules() {
	p := insta.MustNew(`
		S                = my.lang/pair*
		my.lang/pair     = letters/A / letters/B
		letters/A        = 'a'+ 'b'
		letters/B        = 'b'+`, insta.WithNamespacedRules())
	fmt.Println(p.Parse("aabb"))
	// Output:
	// [:S [:my.lang/pair [:letters/A "a" "a" "b"]] [:my.lang/pair [:letters/B "b"]]] <nil>
}

func ExampleWithStringCI() {
	p := insta.MustNew(`S = 'select' #'\s+' 'all'`, insta.WithStringCI(true))
	fmt.Println(p.Parse("SELECT All"))
	// Output:
	// [:S "select" " " "all"] <nil>
}

func ExampleStringCI() {
	// Only the keyword ignores case, and the regexp shows what was written.
	p := insta.Must(insta.NewFromGrammar(insta.Grammar{
		{Name: "S", Expr: insta.Cat(insta.StringCI("select"), insta.String(" x "), insta.Regexp("(?i)from"))},
	}))
	fmt.Println(p.Parse("Select x From"))
	_, err := p.Parse("Select X From")
	fmt.Println(err)
	// Output:
	// [:S "select" " x " "From"] <nil>
	// parse error at line 1, column 7: expected " x "
}

func ExampleWithAutoWhitespace() {
	p := insta.MustNew(`
		sentence = token+
		<token>  = word | number
		word     = #'[a-zA-Z]+'
		number   = #'[0-9]+'`, insta.WithAutoWhitespace(insta.StandardWhitespace()))
	fmt.Println(p.Parse(" abc 123   45 de "))
	fmt.Println(p.Parse(" abc 123   45 de ", insta.Unhide(insta.UnhideContent)))
	fmt.Println(p)
	// Output:
	// [:sentence [:word "abc"] [:number "123"] [:number "45"] [:word "de"]] <nil>
	// [:sentence [:word " " "abc"] [:number " " "123"] [:number "   " "45"] [:word " " "de"] " "] <nil>
	// sentence = token+ <whitespace?>
	// <token> = word | number
	// word = <whitespace?> #"[a-zA-Z]+"
	// number = <whitespace?> #"[0-9]+"
	// <whitespace> = #"\s+"
}

func ExampleWithAutoWhitespace_comments() {
	// The whitespace parser has to match everything that may stand between
	// two tokens at once, hence the repetition.
	space := insta.MustNew(`
		space   = (#'\s+' | comment)+
		comment = '(*' (comment | !'*)' !'(*' #'(?s).')* '*)'`)
	p := insta.MustNew(`
		sentence = word+
		word     = #'[a-zA-Z]+'`, insta.WithAutoWhitespace(space))
	fmt.Println(p.Parse("abc (* one *) (* (* two *) *) def"))
	// Output:
	// [:sentence [:word "abc"] [:word "def"]] <nil>
}

func ExampleWithAutoWhitespace_spans() {
	p := insta.MustNew(`
		words = word+
		word  = #'[a-z]+'`, insta.WithAutoWhitespace(insta.StandardWhitespace()))
	text := "abc  def"
	tree, _ := p.Parse(text)
	for n := range tree.Nodes() {
		start, end, _ := n.Span()
		// The skipped whitespace belongs to the rule. The token itself is
		// at the end.
		token := end - len(n.Text())
		fmt.Printf("%q %q\n", text[start:end], text[token:end])
	}
	// Output:
	// "abc" "abc"
	// "  def" "def"
}

func ExampleCommaWhitespace() {
	p := insta.MustNew(`
		vector = <'['> number* <']'>
		number = #'[0-9]+'`, insta.WithAutoWhitespace(insta.CommaWhitespace()))
	fmt.Println(p.Parse("[1, 2 3,,4]"))
	// Output:
	// [:vector [:number "1"] [:number "2"] [:number "3"] [:number "4"]] <nil>
}

func ExampleWithRegexpCompiler() {
	// An "engine" that understands one kind of pattern: until:X matches
	// everything before X. A real one would wrap a regexp package.
	compile := func(pattern string) (insta.Matcher, error) {
		end, ok := strings.CutPrefix(pattern, "until:")
		if !ok {
			return nil, fmt.Errorf("unsupported pattern %q", pattern)
		}
		return insta.MatcherFunc(func(s string) (int, bool) {
			i := strings.Index(s, end)
			return i, i >= 0
		}), nil
	}
	p := insta.MustNew(`comment = <'/*'> #'until:*/' <'*/'>`, insta.WithRegexpCompiler(compile))
	fmt.Println(p.Parse("/* 2 * 3 / 4 */"))
	// Output:
	// [:comment " 2 * 3 / 4 "] <nil>
}

func ExampleTrace() {
	p := insta.MustNew(`S = 'a'+ 'b'`)
	_, err := p.Parse("ab", insta.Trace(os.Stdout))
	if err != nil {
		panic(err)
	}
	// Output:
	// Initiating full parse: S at index 0 (ab)
	// Initiating full parse: "a"+ "b" at index 0 (ab)
	// Initiating parse: "a"+ at index 0 (ab)
	// Initiating parse: "a" at index 0 (ab)
	// Result for "a" at index 0 (ab) => ("a")
	// Result for "a"+ at index 0 (ab) => ("a")
	// Initiating full parse: "b" at index 1 (b)
	// Result for "b" at index 1 (b) => ("b")
	// Result for "a"+ "b" at index 0 (ab) => ("a" "b")
	// Result for S at index 0 (ab) => ([:S "a" "b"])
	// Successful parse.
}

func ExampleOptimizeMemory() {
	p := insta.MustNew(`
		log   = entry+
		entry = level <' '> text <'\n'>
		level = 'INFO' | 'WARN'
		text  = #'.*'`)
	log := strings.Repeat("INFO all is well\nWARN or is it\n", 5000)
	tree, err := p.Parse(log, insta.OptimizeMemory())
	if err != nil {
		panic(err)
	}
	fmt.Println(len(tree.Children), tree.Children[1])
	// Output:
	// 10000 [:entry [:level "WARN"] [:text "or is it"]]
}

func ExampleParser_concurrent() {
	p := insta.MustNew(`sum = number (<'+'> number)*; number = #'[0-9]+'`)
	texts := []string{"1", "1+2", "1+2+3"}
	trees := make([]*insta.Node, len(texts))

	var wg sync.WaitGroup
	for i, text := range texts {
		wg.Go(func() { trees[i], _ = p.Parse(text) })
	}
	wg.Wait()
	for _, tree := range trees {
		fmt.Println(tree)
	}
	// Output:
	// [:sum [:number "1"]]
	// [:sum [:number "1"] [:number "2"]]
	// [:sum [:number "1"] [:number "2"] [:number "3"]]
}

func Example_visualize() {
	p := insta.MustNew(`S = A B; A = 'a'+; B = 'b'`)
	tree, _ := p.Parse("aab")
	fmt.Print(viz.DOT(tree))
	// Output:
	// digraph {
	// 	graph [ordering=out];
	// 	n0 [label="S\n[0 3]"];
	// 	n1 [label="A\n[0 2]"];
	// 	n2 [label="\"a\""];
	// 	n1 -> n2;
	// 	n3 [label="\"a\""];
	// 	n1 -> n3;
	// 	n0 -> n1;
	// 	n4 [label="B\n[2 3]"];
	// 	n5 [label="\"b\""];
	// 	n4 -> n5;
	// 	n0 -> n4;
	// }
}

func ExampleNode_MarshalJSON() {
	const grammar = `S = A B; A = 'a'+; B = 'b'+`

	tree, _ := insta.MustNew(grammar).Parse("aab")
	b, _ := json.Marshal(tree)
	fmt.Println(string(b))

	tree, _ = insta.MustNew(grammar, insta.WithOutputFormat(insta.Enlive)).Parse("aab")
	b, _ = json.MarshalIndent(tree.Child("B"), "", "  ")
	fmt.Println(string(b))
	// Output:
	// ["S",["A","a","a"],["B","b"]]
	// {
	//   "tag": "B",
	//   "content": [
	//     "b"
	//   ],
	//   "start": 2,
	//   "end": 3
	// }
}

func ExampleTransform() {
	p := insta.MustNew(`
		sentence   = token (<whitespace> token)*
		<token>    = word | number
		whitespace = #'\s+'
		word       = #'[a-z]'+
		number     = #'[0-9]'+`)
	tree, err := p.Parse("abc 123 def")
	if err != nil {
		panic(err)
	}
	fmt.Println(tree)

	result, err := insta.Transform(tree, map[string]insta.TransformFunc{
		"word": insta.Join,
		"number": func(children []any) (any, error) {
			digits, err := insta.Join(children)
			if err != nil {
				return nil, err
			}
			return strconv.Atoi(digits.(string))
		},
	})
	if err != nil {
		panic(err)
	}
	// There is no function for sentence, so it is still a node.
	fmt.Println(result)
	fmt.Printf("%T %T\n", result, result.(*insta.Node).Children[1])
	// Output:
	// [:sentence [:word "a" "b" "c"] [:number "1" "2" "3"] [:word "d" "e" "f"]]
	// [:sentence "abc" 123 "def"]
	// *insta.Node int
}

func ExampleTransform_evaluator() {
	p := insta.MustNew(`
		expr      = add-sub
		<add-sub> = mul-div | add | sub
		add       = add-sub <'+'> mul-div
		sub       = add-sub <'-'> mul-div
		<mul-div> = term | mul | div
		mul       = mul-div <'*'> term
		div       = mul-div <'/'> term
		<term>    = number | <'('> add-sub <')'>
		number    = #'[0-9]+'`)
	eval := map[string]insta.TransformFunc{
		"expr":   insta.Identity,
		"number": insta.Func1(strconv.Atoi),
		"add":    insta.Func2(func(a, b int) (int, error) { return a + b, nil }),
		"sub":    insta.Func2(func(a, b int) (int, error) { return a - b, nil }),
		"mul":    insta.Func2(func(a, b int) (int, error) { return a * b, nil }),
		"div": insta.Func2(func(a, b int) (int, error) {
			if b == 0 {
				return 0, errors.New("division by zero")
			}
			return a / b, nil
		}),
	}

	tree, _ := p.Parse("1-2/(3-4)+5*6")
	fmt.Println(tree)
	fmt.Println(insta.Transform(tree, eval))

	tree, _ = p.Parse("1/(2-2)")
	_, err := insta.Transform(tree, eval)
	fmt.Println(err)
	// Output:
	// [:expr [:add [:sub [:number "1"] [:div [:number "2"] [:sub [:number "3"] [:number "4"]]]] [:mul [:number "5"] [:number "6"]]]]
	// 33 <nil>
	// transforming div at offset 0: division by zero
}

func ExampleTransform_hiddenRoot() {
	p := insta.MustNew(`
		<numbers> = number (<' '> number)*
		number    = #'[0-9]+'`)
	tree, _ := p.Parse("1 22")
	result, _ := insta.Transform(tree, map[string]insta.TransformFunc{
		"number": insta.Func1(strconv.Atoi),
	})
	// The root has no tag, so no function applies to it: it stays a node.
	fmt.Println(result.(*insta.Node).Children)
	// Output:
	// [1 22]
}

func ExampleTransformError() {
	p := insta.MustNew(`
		numbers = number (<#'\s+'> number)*
		number  = #'[0-9]+'`)
	tree, _ := p.Parse("1 22 99999999999999999999")
	_, err := insta.Transform(tree, map[string]insta.TransformFunc{
		"number": insta.Func1(strconv.Atoi),
	})

	var te *insta.TransformError
	if errors.As(err, &te) {
		fmt.Println(te.Tag, te.Start.Offset)
	}
	fmt.Println(errors.Is(err, strconv.ErrRange))
	// Output:
	// number 5
	// true
}

func ExampleFuncN() {
	p := insta.MustNew(`
		sum    = number (<'+'> number)*
		number = #'[0-9]+'`)
	tree, _ := p.Parse("1+2+3+4")
	fmt.Println(insta.Transform(tree, map[string]insta.TransformFunc{
		"number": insta.Func1(strconv.Atoi),
		"sum": insta.FuncN(func(numbers ...int) (int, error) {
			total := 0
			for _, n := range numbers {
				total += n
			}
			return total, nil
		}),
	}))
	// Output:
	// 10 <nil>
}

func ExampleAddLineColumn() {
	p := insta.MustNew(`
		lines  = (word <#'\s*'>)*
		word   = #'\S+'`)
	text := "This is line 1\nThis is line 2"
	tree, _ := p.Parse(text)

	insta.AddLineColumn(tree, text)
	n := tree.Children[5].(*insta.Node)
	fmt.Println(n)
	fmt.Printf("start %+v\n", n.Start)
	fmt.Printf("end   %+v\n", n.End)
	// Output:
	// [:word "is"]
	// start {Offset:20 Line:2 Column:6}
	// end   {Offset:22 Line:2 Column:8}
}

func ExampleAddLineColumnFrom() {
	p := insta.MustNew(`words = (word <#'\s*'>)*; word = #'\S+'`)
	text := "one two\nthree"
	tree, _ := p.Parse(text)

	// The text begins at line 5, column 10 of some larger document.
	insta.AddLineColumnFrom(tree, text, 5, 10)
	for n := range tree.Nodes() {
		fmt.Printf("%d:%d %s\n", n.Start.Line, n.Start.Column, n.Text())
	}
	// Output:
	// 5:10 one
	// 5:14 two
	// 6:1 three
}

func ExampleWithInputFormat() {
	p := insta.MustNew(`
		date  = year "-" month "-" day ; as in RFC 3339
		year  = 4DIGIT
		month = 2DIGIT
		day   = 2DIGIT`, insta.WithInputFormat(insta.ABNF))
	fmt.Println(p.Parse("2024-02-29"))
	// Output:
	// [:date [:year [:DIGIT "2"] [:DIGIT "0"] [:DIGIT "2"] [:DIGIT "4"]] "-" [:month [:DIGIT "0"] [:DIGIT "2"]] "-" [:day [:DIGIT "2"] [:DIGIT "9"]]] <nil>
}

func ExampleABNFExpr() {
	// Unlike ParseABNF, ABNFExpr does not supply the core rules.
	p := insta.Must(insta.NewFromGrammar(insta.Grammar{
		{Name: "color", Expr: insta.Must(insta.ABNFExpr(`"#" 3*6HEXDIG`))},
		{Name: "HEXDIG", Expr: insta.HideTag(insta.Regexp("[0-9A-Fa-f]"))},
	}))
	fmt.Println(p.Parse("#Fa0"))
	// Output:
	// [:color "#" "F" "a" "0"] <nil>
}

func ExampleParseABNF() {
	g := insta.Must(insta.ParseABNF(`
		number = 1*digit
		digit  = %x30-39`))
	g = append(g, insta.Must(insta.ParseEBNF(`sum = number (<'+'> number)*`))...)
	p := insta.Must(insta.NewFromGrammar(g, insta.WithStart("sum")))
	fmt.Println(p.Parse("12+3"))
	// Output:
	// [:sum [:number [:digit "1"] [:digit "2"]] [:number [:digit "3"]]] <nil>
}

func ExampleWithUppercaseRules() {
	p := insta.MustNew(`
		Greeting = hello " " NAME
		Hello    = "hello"
		name     = 1*ALPHA`,
		insta.WithInputFormat(insta.ABNF), insta.WithUppercaseRules())
	fmt.Println(p.Parse("Hello Bob"))
	// Output:
	// [:GREETING [:HELLO "hello"] " " [:NAME [:ALPHA "B"] [:ALPHA "o"] [:ALPHA "b"]]] <nil>
}

func ExampleParser_records() {
	// One small parse per line, instead of one large parse.
	p := insta.MustNew(`
		record = field (<','> field)*
		field  = #'[^,]*'`)
	var input io.Reader = strings.NewReader("a,b\nc,,d\n")
	lines := bufio.NewScanner(input)
	for n := 1; lines.Scan(); n++ {
		tree, err := p.Parse(lines.Text())
		if err != nil {
			panic(err)
		}
		insta.AddLineColumnFrom(tree, lines.Text(), n, 1)
		fmt.Println(tree.Start.Line, tree)
	}
	// Output:
	// 1 [:record [:field "a"] [:field "b"]]
	// 2 [:record [:field "c"] [:field ""] [:field "d"]]
}
