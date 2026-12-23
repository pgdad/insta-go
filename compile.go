package insta

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// A pnode is a compiled expression. Compilation interns expressions, so that
// two pnodes of a program are the same pointer exactly if they are
// structurally equal, except for regexps, which are always kept separate. The
// engine relies on this to share work between equal expressions wherever they
// occur in the grammar.
type pnode struct {
	op       op
	hide     bool
	red      reduction
	tag      string // tag for reduceTag
	text     string
	lo, hi   rune
	min, max int
	kids     []*pnode
	target   *pnode // body of the rule that an opNT refers to
	matcher  Matcher
	expr     *Expr // for messages
	id       int

	// waitsFor holds, for an opNeg, the ordered choices and negative
	// lookaheads that its operand may depend on.
	waitsFor map[*pnode]bool
}

// A reduction says what becomes of a rule body's result.
type reduction uint8

const (
	reduceNone reduction = iota // not a rule body
	reduceRaw                   // splice into the parent
	reduceTag                   // wrap in a node
)

// A program is a compiled grammar.
type program struct {
	refs     map[string]*pnode // an opNT node for each rule
	interned map[string]*pnode
	regexp   func(string) (Matcher, error)
}

func compile(g Grammar, compileRegexp func(string) (Matcher, error)) (*program, error) {
	pr := &program{
		refs:     make(map[string]*pnode, len(g)),
		interned: make(map[string]*pnode),
		regexp:   compileRegexp,
	}
	for _, r := range g {
		ref, err := pr.intern(NT(r.Name), reduceNone, "")
		if err != nil {
			return nil, &GrammarError{Rule: r.Name, Err: err}
		}
		pr.refs[r.Name] = ref
	}
	bodies := make(map[string]*pnode, len(g))
	for _, r := range g {
		red := reduceTag
		if r.Expr.hideTag {
			red = reduceRaw
		}
		body, err := pr.intern(r.Expr, red, r.Name)
		if err != nil {
			return nil, &GrammarError{Rule: r.Name, Err: err}
		}
		bodies[r.Name] = body
	}
	for _, n := range pr.interned {
		if n.op == opNT {
			n.target = bodies[n.text]
		}
	}
	for _, n := range pr.interned {
		if n.op == opNeg {
			n.waitsFor = n.kids[0].deferring()
		}
	}
	return pr, nil
}

// deferring returns the nodes reachable from n that use fallbacks.
func (n *pnode) deferring() map[*pnode]bool {
	found := make(map[*pnode]bool)
	seen := make(map[*pnode]bool)
	var visit func(*pnode)
	visit = func(n *pnode) {
		if n == nil || seen[n] {
			return
		}
		seen[n] = true
		if n.op == opOrd || n.op == opNeg {
			found[n] = true
		}
		visit(n.target)
		for _, k := range n.kids {
			visit(k)
		}
	}
	visit(n)
	return found
}

func (pr *program) intern(e *Expr, red reduction, tag string) (*pnode, error) {
	if red != reduceTag {
		tag = ""
	}
	n := &pnode{
		op: e.op, hide: e.hide, red: red, tag: tag, text: e.text,
		lo: e.lo, hi: e.hi, min: e.min, max: e.max, matcher: e.matcher, expr: e,
	}
	var key strings.Builder
	fmt.Fprintf(&key, "%d %t %d %q %q %d %d %d %d %d", e.op, e.hide, red, tag, e.text, e.lo, e.hi, e.min, e.max, e.id)
	if e.op == opRegexp {
		// Regexps are only equal to themselves, as in instaparse. The
		// engine does not report the failure of a full request if the
		// same expression was requested in the plain version before, so
		// #'b*' #'b*' would fail without saying what was expected.
		fmt.Fprintf(&key, " %p", e)
	}
	for _, k := range e.kids {
		kid, err := pr.intern(k, reduceNone, "")
		if err != nil {
			return nil, err
		}
		n.kids = append(n.kids, kid)
		key.WriteByte(' ')
		key.WriteString(strconv.Itoa(kid.id))
	}
	if old, ok := pr.interned[key.String()]; ok {
		return old, nil
	}
	if e.op == opRegexp {
		m, err := pr.regexp(e.text)
		if err != nil {
			return nil, fmt.Errorf("regexp %s: %w", quoteRegexp(e.text), err)
		}
		n.matcher = m
	}
	n.id = len(pr.interned)
	pr.interned[key.String()] = n
	return n, nil
}

// reMatcher implements Matcher with package regexp.
type reMatcher struct{ re *regexp.Regexp }

func (m reMatcher) MatchPrefix(s string) (int, bool) {
	loc := m.re.FindStringIndex(s)
	if loc == nil {
		return 0, false
	}
	return loc[1], true
}

func compileStdRegexp(pattern string) (Matcher, error) {
	pattern = expandUnicodeEscapes(pattern)
	// Compile the pattern alone first, for the sake of the error message
	// and so that unbalanced parentheses cannot escape the group below.
	if _, err := regexp.Compile(pattern); err != nil {
		return nil, err
	}
	re, err := regexp.Compile(`\A(?:` + pattern + `)`)
	if err != nil {
		// The pattern ends in a \Q quotation without \E.
		re, err = regexp.Compile(`\A(?:` + pattern + `\E)`)
	}
	if err != nil {
		return nil, err
	}
	return reMatcher{re}, nil
}

// expandUnicodeEscapes rewrites \uXXXX, which package regexp does not know, to
// \x{XXXX}.
func expandUnicodeEscapes(pattern string) string {
	if !strings.Contains(pattern, `\u`) {
		return pattern
	}
	var b strings.Builder
	for i := 0; i < len(pattern); i++ {
		if pattern[i] != '\\' || i+1 == len(pattern) {
			b.WriteByte(pattern[i])
			continue
		}
		i++
		if pattern[i] == 'u' && i+4 < len(pattern) {
			if _, err := strconv.ParseUint(pattern[i+1:i+5], 16, 16); err == nil {
				b.WriteString(`\x{` + pattern[i+1:i+5] + `}`)
				i += 4
				continue
			}
		}
		b.WriteByte('\\')
		b.WriteByte(pattern[i])
	}
	return b.String()
}
