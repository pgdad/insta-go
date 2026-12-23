// Package insta builds parsers from context-free grammars. It is a Go port of
// the Clojure library instaparse (https://github.com/Engelberg/instaparse).
//
// Write a grammar in ordinary EBNF (or ABNF) notation and get back a working
// parser. Any context-free grammar is accepted, including left-recursive,
// right-recursive and ambiguous ones, because the engine is a general GLL
// parser rather than an LL or LALR one:
//
//	p := insta.MustNew(`
//	    S  = AB*
//	    AB = A B
//	    A  = 'a'+
//	    B  = 'b'+`)
//	tree, err := p.Parse("aaabb")
//	// tree prints as [:S [:AB [:A "a" "a" "a"] [:B "b" "b"]]]
//
// # Results
//
// [Parser.Parse] returns one tree, and [Parser.Parses] iterates lazily over
// every possible tree. A [Node] has a tag (the name of the rule that produced
// it), children, and the span of input it covers. If the text does not match,
// the error is a [*ParseError] that says where and what was expected.
//
// # Regular expressions
//
// Regular expressions in grammars use the syntax of package regexp, plus the
// \uXXXX escape. Lookaround and backreferences are therefore unavailable by
// default; use the grammar's own & and ! lookahead operators, or plug in
// another engine with [WithRegexpCompiler].
//
// # Concurrency
//
// A [Parser], an [Expr] and a [Grammar] are not modified after construction, so
// a single Parser may be used by many goroutines at once.
package insta
