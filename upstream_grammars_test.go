package insta

import (
	"testing"
)

// The parsers defined at the top of instaparse's core_test.cljc.
var coreGrammars = map[string]string{
	"as-and-bs": `S = AB*
		AB = A B
		A = 'a'+
		B = 'b'+`,
	"as-and-bs-regex": `S = AB*
		AB = A B
		A = #'a'+
		B = #'b'+`,
	"as-and-bs-alternative": `S:={AB}  ;
		AB ::= (A, B)
		A : "a" + ;
		B ='b' + ;`,
	"as-and-bs-variation1": `S = AB*
		AB = 'a'+ 'b'+`,
	"as-and-bs-variation2": `S = ('a'+ 'b'+)*`,
	"paren-ab": `paren-wrapped = '(' seq-of-A-or-B ')'
		seq-of-A-or-B = ('a' | 'b')*`,
	"paren-ab-hide-parens": `paren-wrapped = <'('> seq-of-A-or-B <')'>
		seq-of-A-or-B = ('a' | 'b')*`,
	"paren-ab-manually-flattened": `paren-wrapped = <'('> ('a' | 'b')* <')'>`,
	"paren-ab-hide-tag": `paren-wrapped = <'('> seq-of-A-or-B <')'>
		<seq-of-A-or-B> = ('a' | 'b')*`,
	"paren-ab-hide-both-tags": `<paren-wrapped> = <'('> seq-of-A-or-B <')'>
		<seq-of-A-or-B> = ('a' | 'b')*`,
	"addition": `plus = plus <'+'> plus | num
		num = #'[0-9]'+`,
	"addition-e": `plus = plus <'+'> plus | num
		num = '0'|'1'|'2'|'3'|'4'|'5'|'6'|'7'|'8'|'9'`,
	"words-and-numbers": `sentence = token (<whitespace> token)*
		<token> = word | number
		whitespace = #'\s+'
		word = #'[a-zA-Z]+'
		number = #'[0-9]+'`,
	"words-and-numbers-one-character-at-a-time": `sentence = token (<whitespace> token)*
		<token> = word | number
		whitespace = #'\s+'
		word = letter+
		number = digit+
		<letter> = #'[a-zA-Z]'
		<digit> = #'[0-9]'`,
	"ambiguous": `S = A A
		A = 'a'*`,
	"not-ambiguous": `S = A A
		A = #'a*'`,
	"repeated-a":                 `S = 'a'+`,
	"lookahead-example":          `S = &'ab' ('a' | 'b')+`,
	"negative-lookahead-example": `S = !'ab' ('a' | 'b')+`,
	"abc": `S = &(A 'c') 'a'+ B
		A = 'a' A? 'b'
		<B> = 'b' B? 'c'`,
	"ambiguous-tokenizer": `sentence = token (<whitespace> token)*
		<token> = keyword | identifier
		whitespace = #'\s+'
		identifier = #'[a-zA-Z]+'
		keyword = 'cond' | 'defn'`,
	"unambiguous-tokenizer": `sentence = token (<whitespace> token)*
		<token> = keyword | !keyword identifier
		whitespace = #'\s+'
		identifier = #'[a-zA-Z]+'
		keyword = 'cond' | 'defn'`,
	"unambiguous-tokenizer-improved": `sentence = token (<whitespace> token)*
		<token> = keyword | !keyword identifier
		whitespace = #'\s+'
		end-of-string = !#'[\s\S]'
		identifier = #'[a-zA-Z]+'
		keyword = ('cond' | 'defn') &(whitespace | end-of-string)`,
	"unambiguous-tokenizer-improved2": `sentence = token (<whitespace> token)*
		<token> = keyword | !(keyword (whitespace | end-of-string)) identifier
		whitespace = #'\s+'
		end-of-string = !#'[\s\S]'
		identifier = #'[a-zA-Z]+'
		keyword = 'cond' | 'defn'`,
	"unambiguous-tokenizer-improved3": `sentence = token (<whitespace> token)*
		<token> = keyword | !keyword identifier
		whitespace = #'\s+'
		identifier = #'[a-zA-Z]+'
		keyword = #'cond\b' | #'defn\b'`,
	"preferential-tokenizer": `sentence = token (<whitespace> token)*
		<token> = keyword / identifier
		whitespace = #'\s+'
		identifier = #'[a-zA-Z]+'
		keyword = 'cond' | 'defn'`,
	"ord-test": `S = Even / Odd
		Even = 'aa'*
		Odd = 'a'+`,
	"ord2-test": `S = token (<ws> token)*
		ws = #'\s+'
		keyword = 'hello' | 'bye'
		identifier = #'\S+'
		token = keyword / identifier
		`,
	"even-odd": `S = Even | Odd
		eos = !#'.'
		Even = 'aa'*
		Odd = !(Even eos) 'a'+`,
	"arithmetic": `expr = add-sub
		<add-sub> = mul-div | add | sub
		add = add-sub <'+'> mul-div
		sub = add-sub <'-'> mul-div
		<mul-div> = term | mul | div
		mul = mul-div <'*'> term
		div = mul-div <'/'> term
		<term> = number | <'('> add-sub <')'>
		number = #'[0-9]+'`,
	"whitespace": `whitespace = #'\s+'`,
	"words-and-numbers-tokens": `sentence = token+
		<token> = word | number
		word = #'[a-zA-Z]+'
		number = #'[0-9]+'`,
	"foo-digits": `S = A B
		<A> = 'foo'
		<B> = #'\d+'`,
	"whitespace-or-comments-v1": `ws-or-comment = #'\s+' | comment
		comment = '(*' inside-comment* '*)'
		inside-comment =  ( !('*)' | '(*') #'.' ) | comment`,
	"whitespace-or-comments-v2": `ws-or-comments = #'\s+' | comments
		comments = comment+
		comment = '(*' inside-comment* '*)'
		inside-comment =  !( '*)' | '(*' ) #'.' | comment`,
	"whitespace-or-comments": `ws-or-comments = #'\s+' | comments
		comments = comment+
		comment = '(*' inside-comment* '*)'
		inside-comment =  !'*)' !'(*' #'.' | comment`,
	"eat-a": `Aeater = #'[a]'+`,
	"int-or-double": `ws = #'\s+';
		Int = #'[0-9]+';
		Double = #'[0-9]+\.[0-9]*|\.[0-9]+';
		<ConstExpr> = Int | Double;
		Input = ConstExpr <ws> ConstExpr;`,
	"case-insensitive-regexp": `S = #'(?i)a+'`,
	"range": `Regex = (CharNonRange | Range) +
		Range = Char <'-'> Char
		CharNonRange = Char ! ('-' Char)
		Char = #'[-x]' | 'c' (! 'd') 'x'`,
}

func coreParser(t testing.TB, name string, opts ...Option) *Parser {
	t.Helper()
	src, ok := coreGrammars[name]
	if !ok {
		t.Fatalf("no grammar %q", name)
	}
	p, err := New(src, opts...)
	if err != nil {
		t.Fatalf("grammar %s: %v", name, err)
	}
	return p
}
