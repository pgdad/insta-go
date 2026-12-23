package insta

import "sync"

// StandardWhitespace returns a parser for whitespace, for use with
// [WithAutoWhitespace].
var StandardWhitespace = sync.OnceValue(func() *Parser { return MustNew(`whitespace = #'\s+'`) })

// CommaWhitespace returns a parser that treats commas as whitespace, for use
// with [WithAutoWhitespace].
var CommaWhitespace = sync.OnceValue(func() *Parser { return MustNew(`whitespace = #'[,\s]+'`) })
