package insta

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ExpectKind classifies an [Expectation].
type ExpectKind uint8

// The kinds of expectation.
const (
	ExpectString ExpectKind = iota // a literal string
	ExpectRegexp                   // text matching a regular expression
	ExpectChar                     // a character from a range
	ExpectToken                    // a token recognized by a Matcher
	ExpectNot                      // anything but an expression
	ExpectEOF                      // the end of the text
)

// An Expectation is something that would have allowed a failed parse to
// continue.
type Expectation struct {
	Kind ExpectKind

	// Value is the text of a string, the pattern of a regular expression,
	// the name of a token, or otherwise grammar notation for what was
	// expected. For ExpectNot it is what was not allowed. It is empty for
	// ExpectEOF.
	Value string

	// ThenEOF means that the text also had to end after the match.
	ThenEOF bool
}

// String describes e in grammar notation.
func (e Expectation) String() string {
	var s string
	switch e.Kind {
	case ExpectString:
		s = quote(e.Value)
	case ExpectRegexp:
		s = quoteRegexp(e.Value)
	case ExpectNot:
		s = "NOT " + e.Value
	case ExpectEOF:
		s = "end-of-string"
	default:
		s = e.Value
	}
	if e.ThenEOF {
		s += " (followed by end-of-string)"
	}
	return s
}

// A ParseError reports that a text does not match a grammar. It describes the
// furthest position that the parser was able to reach.
type ParseError struct {
	Pos      Position
	LineText string        // the line that contains Pos, without line ending
	Expected []Expectation // the alternatives at Pos, without duplicates
}

// Error describes the failure on one line. See [ParseError.Detail] for a more
// readable description.
func (e *ParseError) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "parse error at line %d, column %d", e.Pos.Line, e.Pos.Column)
	for i, x := range e.Expected {
		switch {
		case i == 0:
			b.WriteString(": expected ")
		case i == len(e.Expected)-1:
			b.WriteString(" or ")
		default:
			b.WriteString(", ")
		}
		b.WriteString(x.String())
	}
	return b.String()
}

// Detail describes the failure on several lines, showing the offending line of
// text and a caret that marks the position in it.
func (e *ParseError) Detail() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Parse error at line %d, column %d:\n%s\n%s\n",
		e.Pos.Line, e.Pos.Column, e.LineText, marker(e.LineText, e.Pos.Column))
	switch len(e.Expected) {
	case 0:
	case 1:
		b.WriteString("Expected:\n")
	default:
		b.WriteString("Expected one of:\n")
	}
	for _, x := range e.Expected {
		b.WriteString(x.String())
		b.WriteByte('\n')
	}
	return b.String()
}

// marker returns a line with a caret under the given column of line. It keeps
// whitespace, so that tabs do not spoil the alignment.
func marker(line string, column int) string {
	var b strings.Builder
	for _, r := range line {
		if column <= 1 {
			break
		}
		if !unicode.IsSpace(r) {
			r = ' '
		}
		b.WriteRune(r)
		column--
	}
	b.WriteByte('^')
	return b.String()
}

// parseError describes the furthest failure of p.
func (p *parse) parseError() *ParseError {
	pos := Position{Line: 1, Column: 1}.advance(p.text[:p.furthest])
	err := &ParseError{Pos: pos, LineText: lineAt(p.text, p.furthest)}
	seen := make(map[Expectation]bool)
	for _, full := range []bool{true, false} {
		for _, r := range p.order {
			if r.full != full {
				continue
			}
			x := Expectation{Kind: r.kind, ThenEOF: r.full}
			switch r.kind {
			case ExpectEOF:
			case ExpectNot, ExpectChar:
				x.Value = r.expr.expr.String()
			default:
				x.Value = r.expr.text
			}
			if !seen[x] {
				seen[x] = true
				err.Expected = append(err.Expected, x)
			}
		}
	}
	return err
}

// advance returns the position reached from pos by reading text. LF, CRLF and
// a lone CR all end a line.
func (pos Position) advance(text string) Position {
	pos.Offset += len(text)
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		i += size
		switch {
		case r == '\n', r == '\r' && !strings.HasPrefix(text[i:], "\n"):
			pos.Line++
			pos.Column = 1
		default:
			pos.Column++
		}
	}
	return pos
}

// lineAt returns the line of text that contains offset.
func lineAt(text string, offset int) string {
	start := strings.LastIndexAny(text[:offset], "\r\n") + 1
	line := text[start:]
	if end := strings.IndexAny(line, "\r\n"); end >= 0 {
		line = line[:end]
	}
	return line
}
