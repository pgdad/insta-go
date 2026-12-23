package insta

import (
	"errors"
	"fmt"
	"slices"
)

// A Rule gives a name to an expression.
type Rule struct {
	Name string
	Expr *Expr
}

// A Grammar is a list of rules. The first rule is the start rule unless
// [WithStart] says otherwise. If a name is defined more than once, the last
// definition is the one that counts, so a rule can be overridden by appending
// a new definition.
type Grammar []Rule

// Lookup returns the expression that the named rule stands for, or nil if the
// grammar has no such rule.
func (g Grammar) Lookup(name string) *Expr {
	for _, r := range slices.Backward(g) {
		if r.Name == name {
			return r.Expr
		}
	}
	return nil
}

// A GrammarError reports why a parser could not be built from a grammar.
type GrammarError struct {
	Rule string // name of the offending rule, if known
	Err  error  // a *ParseError if the notation itself is malformed
}

func (e *GrammarError) Error() string {
	if e.Rule != "" {
		return fmt.Sprintf("invalid grammar: rule %s: %v", e.Rule, e.Err)
	}
	return fmt.Sprintf("invalid grammar: %v", e.Err)
}

// Unwrap returns the underlying error.
func (e *GrammarError) Unwrap() error { return e.Err }

// dedupe returns g with one rule per name. Each name keeps the position of its
// first definition and the expression of its last.
func (g Grammar) dedupe() Grammar {
	pos := make(map[string]int, len(g))
	out := make(Grammar, 0, len(g))
	for _, r := range g {
		if i, ok := pos[r.Name]; ok {
			out[i].Expr = r.Expr
			continue
		}
		pos[r.Name] = len(out)
		out = append(out, r)
	}
	return out
}

func (g Grammar) mapExprs(f func(*Expr) *Expr) Grammar {
	out := make(Grammar, len(g))
	for i, r := range g {
		out[i] = Rule{r.Name, f(r.Expr)}
	}
	return out
}

// check reports the first structural mistake in g.
func (g Grammar) check() error {
	if len(g) == 0 {
		return &GrammarError{Err: errors.New("no rules")}
	}
	defined := make(map[string]bool, len(g))
	for _, r := range g {
		defined[r.Name] = true
	}
	for _, r := range g {
		if r.Name == "" {
			return &GrammarError{Err: errors.New("rule without a name")}
		}
		if err := r.Expr.check(defined); err != nil {
			return &GrammarError{Rule: r.Name, Err: err}
		}
	}
	return nil
}

func (e *Expr) check(defined map[string]bool) error {
	if e == nil {
		return errors.New("nil expression")
	}
	switch e.op {
	case opNT:
		if !defined[e.text] {
			return fmt.Errorf("%s occurs on the right-hand side of the grammar, but not on the left", e.text)
		}
	case opChar:
		if e.lo > e.hi {
			return fmt.Errorf("character range %s: minimum exceeds maximum", e)
		}
	case opRep:
		if e.min < 0 || e.max < Unbounded || e.max != Unbounded && e.min > e.max {
			return fmt.Errorf("invalid repetition count {%d,%d}", e.min, e.max)
		}
	case opMatch:
		if e.matcher == nil {
			return fmt.Errorf("token %s has a nil Matcher", e.text)
		}
	}
	for _, k := range e.kids {
		if err := k.check(defined); err != nil {
			return err
		}
	}
	return nil
}

// references appends to names each rule name that e mentions.
func (e *Expr) references(names []string) []string {
	if e == nil {
		return names
	}
	if e.op == opNT {
		return append(names, e.text)
	}
	for _, k := range e.kids {
		names = k.references(names)
	}
	return names
}

// withWhitespace returns g changed so that text matched by ws may appear
// before any token, and at the end of the text matched by the start rule.
func (g Grammar) withWhitespace(start string, ws *Parser) Grammar {
	skip := Hide(Opt(NT(ws.start)))
	out := make(Grammar, 0, len(g)+len(ws.grammar))
	for _, r := range g {
		e := r.Expr.autoWhitespace(skip)
		if r.Name == start {
			e = Cat(e.withHideTag(false), skip).withHideTag(e.hideTag)
		}
		out = append(out, Rule{r.Name, e})
	}
	for _, r := range ws.grammar {
		if r.Name == ws.start {
			r.Expr = HideTag(r.Expr)
		}
		out = append(out, r)
	}
	return out.dedupe()
}
