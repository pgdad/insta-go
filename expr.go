package insta

import (
	"sync/atomic"
)

type op uint8

const (
	opEpsilon op = iota
	opString
	opStringCI
	opChar
	opRegexp
	opMatch
	opNT
	opCat
	opAlt
	opOrd
	opOpt
	opPlus
	opStar
	opRep
	opLook
	opNeg
)

// Unbounded, given as the max argument of [Rep], means "no upper limit".
const Unbounded = -1

// An Expr is a parsing expression: the right-hand side of a rule, or a part of
// one. Build them with the combinator functions such as [Cat], [Alt] and
// [String], or from notation with [EBNFExpr] and [ABNFExpr].
//
// An Expr is immutable, and may be shared between expressions and grammars.
// Mistakes such as an invalid regular expression are reported when the Expr is
// used to build a [Parser].
type Expr struct {
	op       op
	hide     bool // drop the result from the tree
	hideTag  bool // as a rule body: splice the result into the parent
	text     string
	lo, hi   rune
	min, max int
	kids     []*Expr
	matcher  Matcher

	// id tells apart opMatch and opRegexp expressions that look the same.
	// Matchers need not be comparable. Equal regexps are kept separate, as
	// in instaparse, because the engine does not report the failure of a
	// full request if the same expression was already requested in the plain
	// version: #'b*' #'b*' would fail without saying what was expected.
	id uint64
}

// A Matcher recognizes a token at the start of a string. MatchPrefix returns
// the length in bytes of the prefix of s that matches, and whether there was a
// match at all; a match may be empty.
//
// A Matcher must be safe for concurrent use.
type Matcher interface {
	MatchPrefix(s string) (n int, ok bool)
}

// MatcherFunc adapts an ordinary function to the [Matcher] interface.
type MatcherFunc func(s string) (n int, ok bool)

// MatchPrefix calls f(s).
func (f MatcherFunc) MatchPrefix(s string) (int, bool) { return f(s) }

var epsilon = &Expr{op: opEpsilon}

// isEpsilon reports whether e is a plain epsilon, with nothing hidden.
func (e *Expr) isEpsilon() bool {
	return e != nil && e.op == opEpsilon && !e.hide && !e.hideTag
}

// Epsilon matches the empty string.
func Epsilon() *Expr { return epsilon }

// String matches s exactly. String("") is [Epsilon].
func String(s string) *Expr {
	if s == "" {
		return epsilon
	}
	return &Expr{op: opString, text: s}
}

// StringCI matches s without regard to case, using Unicode simple case
// folding. The parse tree contains s as it is written here, not as it was
// written in the input.
func StringCI(s string) *Expr {
	if s == "" {
		return epsilon
	}
	return &Expr{op: opStringCI, text: s}
}

// Char matches the single character r.
func Char(r rune) *Expr { return CharRange(r, r) }

// CharRange matches any single character from lo to hi, inclusive.
func CharRange(lo, hi rune) *Expr { return &Expr{op: opChar, lo: lo, hi: hi} }

// Regexp matches the regular expression pattern at the current position.
// Regexp("") is [Epsilon].
func Regexp(pattern string) *Expr {
	if pattern == "" {
		return epsilon
	}
	return &Expr{op: opRegexp, text: pattern, id: exprIDs.Add(1)}
}

var exprIDs atomic.Uint64

// Match recognizes a token with arbitrary Go code. The name describes the
// token in error messages and when the grammar is printed.
func Match(name string, m Matcher) *Expr {
	return &Expr{op: opMatch, text: name, matcher: m, id: exprIDs.Add(1)}
}

// NT refers to the rule (non-terminal) called name.
func NT(name string) *Expr { return &Expr{op: opNT, text: name} }

// Cat matches each of exprs in sequence.
func Cat(exprs ...*Expr) *Expr {
	kids := dropEpsilons(exprs)
	switch len(kids) {
	case 0:
		return epsilon
	case 1:
		return kids[0]
	}
	return &Expr{op: opCat, kids: kids}
}

// Alt matches any one of exprs. The choice is unordered: if several match,
// the grammar is ambiguous, and which parse comes first is unspecified.
func Alt(exprs ...*Expr) *Expr {
	switch {
	case len(dropEpsilons(exprs)) == 0:
		return epsilon
	case len(exprs) == 1:
		return exprs[0]
	}
	return &Expr{op: opAlt, kids: append([]*Expr(nil), exprs...)}
}

// Ord matches one of exprs, preferring earlier ones. Unlike the ordered choice
// of a PEG, later alternatives are still tried if the preferred one does not
// lead to a parse of the whole text.
func Ord(exprs ...*Expr) *Expr {
	if len(exprs) == 0 {
		return epsilon
	}
	first, rest := exprs[0], exprs[1:]
	if first.isEpsilon() {
		rest = dropEpsilons(rest)
	}
	if len(rest) == 0 {
		return first
	}
	return &Expr{op: opOrd, kids: []*Expr{first, Ord(rest...)}}
}

// Opt matches e or nothing.
func Opt(e *Expr) *Expr { return wrap(opOpt, e) }

// Plus matches one or more repetitions of e.
func Plus(e *Expr) *Expr { return wrap(opPlus, e) }

// Star matches zero or more repetitions of e.
func Star(e *Expr) *Expr { return wrap(opStar, e) }

// Rep matches from min to max repetitions of e, inclusive. If max is
// [Unbounded] there is no upper limit.
func Rep(min, max int, e *Expr) *Expr {
	if e.isEpsilon() {
		return epsilon
	}
	return &Expr{op: opRep, min: min, max: max, kids: []*Expr{e}}
}

// Look is positive lookahead: it succeeds if e matches at the current
// position, but consumes nothing.
func Look(e *Expr) *Expr { return &Expr{op: opLook, kids: []*Expr{e}} }

// Neg is negative lookahead: it succeeds, consuming nothing, if e does not
// match at the current position.
func Neg(e *Expr) *Expr { return &Expr{op: opNeg, kids: []*Expr{e}} }

// Hide matches e but leaves the result out of the parse tree.
func Hide(e *Expr) *Expr {
	if e == nil {
		return nil
	}
	c := *e
	c.hide = true
	return &c
}

// HideTag, wrapped around the whole right-hand side of a rule, makes the rule
// add its content directly to the parent node instead of creating a node.
func HideTag(e *Expr) *Expr { return e.withHideTag(true) }

func (e *Expr) withHideTag(hide bool) *Expr {
	if e == nil || e.hideTag == hide {
		return e
	}
	c := *e
	c.hideTag = hide
	return &c
}

func wrap(o op, e *Expr) *Expr {
	if e.isEpsilon() {
		return epsilon
	}
	return &Expr{op: o, kids: []*Expr{e}}
}

func dropEpsilons(exprs []*Expr) []*Expr {
	var kept []*Expr
	for _, e := range exprs {
		if !e.isEpsilon() {
			kept = append(kept, e)
		}
	}
	return kept
}

// mapKids returns a copy of e with f applied to its direct subexpressions.
func (e *Expr) mapKids(f func(*Expr) *Expr) *Expr {
	if len(e.kids) == 0 {
		return e
	}
	c := *e
	c.kids = make([]*Expr, len(e.kids))
	for i, k := range e.kids {
		c.kids[i] = f(k)
	}
	return &c
}

// unhideContent undoes Hide throughout e.
func (e *Expr) unhideContent() *Expr {
	c := *e.mapKids((*Expr).unhideContent)
	c.hide = false
	return &c
}

// autoWhitespace inserts ws in front of every terminal of e.
func (e *Expr) autoWhitespace(ws *Expr) *Expr {
	switch e.op {
	case opNT, opEpsilon:
		return e
	case opString, opStringCI, opChar, opRegexp, opMatch:
		// The tag of a rule belongs to the whole right-hand side, so it
		// has to move from the terminal to the new sequence.
		return Cat(ws, e.withHideTag(false)).withHideTag(e.hideTag)
	}
	return e.mapKids(func(k *Expr) *Expr { return k.autoWhitespace(ws) })
}
