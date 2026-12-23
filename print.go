package insta

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// String returns e in EBNF notation. Expressions that have no EBNF equivalent
// (bounded repetition, character ranges and [Match] tokens) are shown in a
// readable but not re-parsable form, and [StringCI] looks like [String].
func (e *Expr) String() string {
	if e == nil {
		return "<nil>"
	}
	if e.hide {
		return "<" + e.bare() + ">"
	}
	return e.bare()
}

// bare formats e without regard to e.hide.
func (e *Expr) bare() string {
	// These need parentheses as the operand of a prefix or postfix operator.
	compound := []op{opAlt, opOrd, opCat, opLook, opNeg}
	switch e.op {
	case opEpsilon:
		return "ε"
	case opString, opStringCI:
		return quote(e.text)
	case opChar:
		if e.lo == e.hi {
			return fmt.Sprintf("%%x%04x", e.lo)
		}
		return fmt.Sprintf("%%x%04x-%04x", e.lo, e.hi)
	case opRegexp:
		return quoteRegexp(e.text)
	case opMatch, opNT:
		return e.text
	case opOpt:
		return e.kids[0].paren(compound...) + "?"
	case opPlus:
		return e.kids[0].paren(compound...) + "+"
	case opStar:
		return e.kids[0].paren(compound...) + "*"
	case opRep:
		var count string
		switch {
		case e.min == e.max:
			count = strconv.Itoa(e.min)
		case e.max == Unbounded:
			count = strconv.Itoa(e.min) + ","
		default:
			count = fmt.Sprintf("%d,%d", e.min, e.max)
		}
		return e.kids[0].paren(compound...) + "{" + count + "}"
	case opLook:
		return "&" + e.kids[0].paren(compound...)
	case opNeg:
		return "!" + e.kids[0].paren(compound...)
	case opAlt:
		return e.join(" | ", opOrd)
	case opOrd:
		return e.join(" / ", opAlt)
	case opCat:
		return e.join(" ", opAlt, opOrd)
	}
	panic("insta: unknown expression kind")
}

// paren formats e, in parentheses if it is one of ops.
func (e *Expr) paren(ops ...op) string {
	if e != nil && !e.hide && slices.Contains(ops, e.op) {
		return "(" + e.String() + ")"
	}
	return e.String()
}

func (e *Expr) join(sep string, parens ...op) string {
	parts := make([]string, len(e.kids))
	for i, k := range e.kids {
		parts[i] = k.paren(parens...)
	}
	return strings.Join(parts, sep)
}

// String returns r in EBNF notation.
func (r Rule) String() string {
	if r.Expr != nil && r.Expr.hideTag {
		return "<" + r.Name + "> = " + r.Expr.String()
	}
	return r.Name + " = " + r.Expr.String()
}

// String returns g in EBNF notation, one rule per line.
func (g Grammar) String() string {
	lines := make([]string, len(g))
	for i, r := range g {
		lines[i] = r.String()
	}
	return strings.Join(lines, "\n")
}

// GoString returns a Go expression that builds e, as used by the %#v verb.
// It is meant for generating code. Expressions containing [Match] tokens have
// no such representation; for them the result is not valid Go.
func (e *Expr) GoString() string {
	if e == nil {
		return "nil"
	}
	var s string
	kids := func() string {
		parts := make([]string, len(e.kids))
		for i, k := range e.kids {
			parts[i] = k.GoString()
		}
		return strings.Join(parts, ", ")
	}
	switch e.op {
	case opEpsilon:
		s = "insta.Epsilon()"
	case opString:
		s = fmt.Sprintf("insta.String(%q)", e.text)
	case opStringCI:
		s = fmt.Sprintf("insta.StringCI(%q)", e.text)
	case opChar:
		if e.lo == e.hi {
			s = fmt.Sprintf("insta.Char(%#x)", e.lo)
		} else {
			s = fmt.Sprintf("insta.CharRange(%#x, %#x)", e.lo, e.hi)
		}
	case opRegexp:
		s = fmt.Sprintf("insta.Regexp(%q)", e.text)
	case opMatch:
		s = fmt.Sprintf("insta.Match(%q, ?)", e.text)
	case opNT:
		s = fmt.Sprintf("insta.NT(%q)", e.text)
	case opRep:
		s = fmt.Sprintf("insta.Rep(%d, %d, %s)", e.min, e.max, kids())
	default:
		name := map[op]string{
			opCat: "Cat", opAlt: "Alt", opOrd: "Ord", opOpt: "Opt",
			opPlus: "Plus", opStar: "Star", opLook: "Look", opNeg: "Neg",
		}[e.op]
		s = "insta." + name + "(" + kids() + ")"
	}
	if e.hide {
		s = "insta.Hide(" + s + ")"
	}
	if e.hideTag {
		s = "insta.HideTag(" + s + ")"
	}
	return s
}

// quote formats s as a string literal of the grammar notation, which is also
// how strings in trees are shown.
func quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, c := range []byte(s) {
		switch c {
		case '"', '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		case '\n':
			b.WriteString(`\n`)
		case '\t':
			b.WriteString(`\t`)
		case '\r':
			b.WriteString(`\r`)
		case '\f':
			b.WriteString(`\f`)
		case '\b':
			b.WriteString(`\b`)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// quoteRegexp formats pattern as a regexp literal of the grammar notation.
func quoteRegexp(pattern string) string {
	var b strings.Builder
	b.WriteString(`#"`)
	escaped := false
	for _, c := range []byte(pattern) {
		if escaped {
			b.WriteByte(c)
			escaped = false
			continue
		}
		switch c {
		case '\\':
			escaped = true
			b.WriteByte(c)
		case '"':
			b.WriteString(`\"`)
		case '\n':
			b.WriteString(`\n`)
		case '\t':
			b.WriteString(`\t`)
		case '\r':
			b.WriteString(`\r`)
		case '\f':
			b.WriteString(`\f`)
		case '\v':
			b.WriteString(`\v`)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte('"')
	return b.String()
}
