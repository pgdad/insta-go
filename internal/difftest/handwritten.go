package main

import "strings"

const arithmetic = `
	expr = add-sub
	<add-sub> = mul-div | add | sub
	add = add-sub <'+'> mul-div
	sub = add-sub <'-'> mul-div
	<mul-div> = term | mul | div
	mul = mul-div <'*'> term
	div = mul-div <'/'> term
	<term> = number | <'('> add-sub <')'>
	number = #'[0-9]+'`

const jsonGrammar = `
	<value> = ws (object | array | string | number | true | false | null) ws
	object = <'{'> (ws | pair (<','> pair)*) <'}'>
	pair = ws string ws <':'> value
	array = <'['> (ws | value (<','> value)*) <']'>
	string = <'"'> (#'[^"\\]+' | escape)* <'"'>
	escape = #'\\["\\/bfnrt]' | #'\\u[0-9a-fA-F]{4}'
	number = #'-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?'
	true = <'true'>
	false = <'false'>
	null = <'null'>
	<ws> = <#'[ \t\r\n]*'>`

// handwritten are cases that resemble real use, many of them adapted from the
// documentation of instaparse.
var handwritten = []testCase{
	{
		Name:    "as and bs",
		Grammar: "S = AB*\nAB = A B\nA = 'a'+\nB = 'b'+",
		Inputs:  []string{"", "aaaaabbbaaaabb", "ab", "a", "b", "abc", "aabba", strings.Repeat("aab", 30)},
	},
	{
		Name:    "arithmetic",
		Grammar: arithmetic,
		Inputs: []string{
			"1-2/(3-4)+5*6", "1", "", "1+", "(1", "1)", "((((7))))", "1+2*3-4/5", "1 + 2", "+", "1++2",
			"12*(34+56)*(78-9)/(1)", "1-2-3-4-5-6-7-8-9-10",
		},
	},
	{
		Name:       "arithmetic with whitespace",
		Grammar:    arithmetic,
		Whitespace: ":standard",
		Inputs:     []string{" 1 - 2 / (3 - 4)\n + 5 * 6 ", "1 2", "", "  ", "1 +\n\n\t* 2", "(1 ) ", "1\r\n+\r\nx"},
	},
	{
		Name:    "ambiguous arithmetic",
		Grammar: "E = E '+' E | E '*' E | 'n'",
		Inputs:  []string{"n", "n+n", "n+n*n", "n*n+n*n", "n+n+n+n+n", "n+", "n+n*", "n n"},
	},
	{
		Name:    "JSON",
		Grammar: jsonGrammar,
		Inputs: []string{
			`{}`, `[]`, `[ ]`, `{"a": [1, 2.5, -3e10], "b": {"c": null, "d": true}, "e": "x\n\u00e9\"y"}`,
			` "text" `, `0`, `01`, `[1,]`, `{"a" 1}`, `{"a": tru}`, "[1,\n 2,\n 3 4]", `"unfinished`, `"bad \x escape"`,
			`[[[[[]]]]]`, "", `["é", "日本語", "😀", ?]`,
		},
	},
	{
		Name: "tokenizer with ordered choice",
		Grammar: `tokens = token (<space> token)*
			<token> = keyword / identifier
			space = #'\s+'
			keyword = 'cond' | 'defn'
			identifier = #'[a-zA-Z]+'`,
		Inputs: []string{"defn my cond", "cond", "condition", "defn defn", "", "1", "a 1", "a  b\tc\nd", "a "},
	},
	{
		Name: "tokenizer with negative lookahead",
		Grammar: `token = !keyword-only identifier | keyword
			keyword-only = keyword !letter
			keyword = 'cond' | 'defn'
			<letter> = #'[a-z]'
			identifier = letter+`,
		Inputs: []string{"cond", "condition", "defn", "def", "x", "", "4", "co nd"},
	},
	{
		Name: "words and numbers",
		Grammar: `sentence = token (<whitespace> token)*
			<token> = word | number
			whitespace = #'\s+'
			word = #'[a-zA-Z]+'
			number = #'[0-9]+'`,
		Inputs: []string{"abc 123 def", "abc", "123", "abc  123", "abc 12x", " abc", "", "a\nb\r\nc\rd !", "ab\tc?"},
	},
	{
		Name:       "words and numbers with whitespace parser",
		Grammar:    "sentence = (word | number)+\nword = #'[a-zA-Z]+'\nnumber = #'[0-9]+'",
		Whitespace: ":comma",
		Inputs:     []string{"abc 123 def", "abc,, 123 , def,", "45de", ",", "", "a;b"},
	},
	{
		Name:    "words and numbers with nested comments",
		Grammar: "sentence = (word | number)+\nword = #'[a-zA-Z]+'\nnumber = #'[0-9]+'",
		Whitespace: `ws-or-comments = #'\s+' | comments
			comments = comment+
			comment = '(*' inside-comment* '*)'
			inside-comment = !('*)' | '(*') #'.' | comment`,
		Inputs: []string{
			"abc 123 (* 456 *) def", "abc(* 1 (* 2 *) 3 *)def", "(**)", "a (* b", "a *) b", "a", "", "(* x *) 1 (*(**)*)",
		},
	},
	{
		Name:    "a^n b^n c^n",
		Grammar: "S = &(A 'c') 'a'+ B\nA = 'a' A? 'b'\n<B> = 'b' B? 'c'",
		Inputs:  []string{"abc", "aabbcc", "aaabbbccc", "aabbc", "aabbbccc", "", "aaabbbcc"},
	},
	{
		Name:    "negative lookahead in front of a repetition",
		Grammar: "S = !'ab' ('a' | 'b')+",
		Inputs:  []string{"ab", "aab", "ba", "abab", "", "aaaab", "c"},
	},
	{
		Name:    "ordered choice of repetitions",
		Grammar: "S = 'a'* / 'a'+ 'b'?\nT = A / B\nA = 'x'\nB = #'x'",
		Inputs:  []string{"", "aa", "aab", "b"},
	},
	{
		Name:    "ambiguous splits",
		Grammar: "S = A A\nA = 'a'*",
		Inputs:  []string{"", "a", "aaaaaa", "aab"},
	},
	{
		Name:    "palindromes",
		Grammar: "P = 'a' P 'a' | 'b' P 'b' | 'a' | 'b' | epsilon",
		Inputs:  []string{"", "abba", "ababa", "abab", "aaaaaaa", "bac"},
	},
	{
		Name:    "balanced parentheses",
		Grammar: "S = P*\nP = <'('> P* <')'>",
		Inputs:  []string{"", "()", "(()(()))()", "(()", "())", "(a)"},
	},
	{
		Name: "configuration file",
		Grammar: `<config> = (section | setting | blank)*
			section = <'['> name <']'> <eol>
			setting = name <ws '=' ws> value <eol>
			name = #'\w+'
			value = #'[^\r\n;]*'
			<blank> = <ws (';' #'[^\r\n]*')? nl>
			<eol> = ws (';' #'[^\r\n]*')? (nl | !#'(?s).')
			nl = #'\r\n|\r|\n'
			ws = #'[ \t]*'`,
		Inputs: []string{
			"[a]\nx = 1\ny= two words ; comment\n\n[b]\r\nz =\r\n", "x = 1", "[a", "\n\n x", "[a]\r\n[b]\r\r\nx y",
			"; only a comment\n", "",
		},
	},
	{
		Name:     "case-insensitive strings",
		Grammar:  "query = <'select'> column <'FROM'> table\ncolumn = ' ' #'\\w+' ' '\ntable = <' '> ('Users' | \"Orders\")",
		StringCI: true,
		Inputs:   []string{"SELECT x FROM users", "select x from Orders", "Select x From", "select", "", "sELECT x fROM oRDERS"},
	},
	{
		Name:    "start rule",
		Grammar: "S = A B\n<A> = 'a'\nB = 'b' | A",
		Start:   "B",
		Inputs:  []string{"a", "b", "ab", ""},
	},
	{
		Name:    "hidden start rule",
		Grammar: "<S> = 'a'* B <'c'>\nB = 'b'",
		Inputs:  []string{"aabc", "bc", "aab", "", "aabcc"},
	},
	{
		Name: "notation",
		Grammar: `(* all the ways (* nested *) to write things *)
			S : {A} [B] ; A ::= 'it\'s' | "say \"x\"" . B := (#"\"" | #'\'' | '\t\\') & 'z' 'z'
			C = ε | Epsilon | EPSILON S = A? B`,
		Inputs: []string{"it's\"z", "say \"x\"'z", "\t\\z", "'", "", "it's"},
	},
	{
		Name:    "Unicode",
		Grammar: "S = (word | <#'\\s+'> | '→' | \"\\u00e9\" | '😀')+\nword = #'[α-ω]+'",
		Inputs: []string{
			"αβγ → é", "α😀β", "αβγ x", "→→\nα\néé!", "\u2003α", "", "日本", "😀α x", "😀😀\n😀😀z",
		},
	},
	{
		Name:    "infinitely ambiguous",
		Grammar: "S = S | S S | 'a' | epsilon",
		Inputs:  []string{"", "a", "aa", "b"},
	},
	{
		Name:    "left, right and mutual recursion",
		Grammar: "S = L R M\nL = L 'a' | 'a'\nR = 'b' R | 'b'\nM = N 'c' | 'c'\nN = M 'd' | 'd'",
		Inputs:  []string{"abc", "aaabbbcdc", "abdcdcdc", "ab", "abcd", "aabbd", ""},
	},
	{
		Name:    "Markdown-like repetition with header",
		Grammar: "doc = title para+\ntitle = <'# '> line\npara = !'# ' line\n<line> = #'[^\\n]+' <'\\n'>",
		Inputs:  []string{"# T\none\ntwo\n", "# T\n", "# T\none\n# two\n", "one\n", "", "# T\none\ntwo"},
	},
}
