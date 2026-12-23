package main

import (
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
)

type kind int

const (
	terminal kind = iota // literal or regexp
	epsilon
	ruleRef
	cat
	alt
	ord
	opt
	star
	plus
	look
	neg
	hide
)

// An expr is a node of a random grammar. It is deliberately independent of
// the package under test.
type expr struct {
	kind kind
	text string // notation of a terminal, name of a rule
	kids []*expr

	examples []string // terminal: some texts that match
}

type rule struct {
	name    string
	hideTag bool
	body    *expr
}

// A grammar is a list of rules, the start rule first.
type grammar []rule

var terminals = []*expr{
	{text: `'a'`, examples: []string{"a"}},
	{text: `'b'`, examples: []string{"b"}},
	{text: `'c'`, examples: []string{"c"}},
	{text: `"ab"`, examples: []string{"ab"}},
	{text: `'aa'`, examples: []string{"aa"}},
	{text: `#'a+'`, examples: []string{"a", "aa"}},
	{text: `#'[ab]'`, examples: []string{"a", "b"}},
	{text: `#"[a-c]+"`, examples: []string{"b", "ac", "cab"}},
	{text: `#'b*'`, examples: []string{"", "b", "bb"}},
	{text: `#'a|ab'`, examples: []string{"a"}},
	{text: `#'c?'`, examples: []string{"", "c"}},
}

// compound lists the kinds of expression that are not terminals, some of them
// more than once to make them more likely.
var compound = []kind{
	cat, cat, cat, cat, alt, alt, alt, ord, opt, opt, star, star, plus, plus, look, neg, hide,
}

func randomGrammar(r *rand.Rand) grammar {
	names := []string{"S", "A", "B", "C"}[:1+r.IntN(4)]
	g := make(grammar, len(names))
	for i, name := range names {
		g[i] = rule{name: name, hideTag: r.IntN(5) == 0, body: randomExpr(r, names, 3)}
	}
	return g
}

func randomExpr(r *rand.Rand, names []string, depth int) *expr {
	if depth == 0 || r.IntN(4) == 0 {
		switch n := r.IntN(20); {
		case n == 0:
			return &expr{kind: epsilon}
		case n < 10:
			return &expr{kind: ruleRef, text: names[r.IntN(len(names))]}
		}
		return terminals[r.IntN(len(terminals))]
	}
	e := &expr{kind: compound[r.IntN(len(compound))]}
	n := 1
	switch e.kind {
	case cat, alt, ord:
		n = 2 + r.IntN(2)
	}
	for range n {
		e.kids = append(e.kids, randomExpr(r, names, depth-1))
	}
	return e
}

// randomInputs returns distinct texts, of which some probably match.
func (g grammar) randomInputs(r *rand.Rand) []string {
	const maxLen = 8
	inputs := []string{""}
	add := func(s string) {
		if len(s) <= maxLen && !slices.Contains(inputs, s) {
			inputs = append(inputs, s)
		}
	}
	for range 5 {
		fuel := 40
		s, ok := g.derive(r, g[0].body, &fuel)
		if !ok {
			continue
		}
		add(s)
		if s != "" && r.IntN(2) == 0 { // damage it
			i := r.IntN(len(s))
			add(s[:i] + string("abc"[r.IntN(3)]) + s[i+r.IntN(2):])
		}
	}
	for range 3 {
		b := make([]byte, 1+r.IntN(6))
		for i := range b {
			b[i] = "aaabbc"[r.IntN(6)]
		}
		add(string(b))
	}
	return inputs
}

// derive returns a random text that e matches, if lookahead is ignored. It
// gives up when fuel runs out.
func (g grammar) derive(r *rand.Rand, e *expr, fuel *int) (string, bool) {
	if *fuel--; *fuel < 0 {
		return "", false
	}
	repeat := 1
	switch e.kind {
	case terminal:
		return e.examples[r.IntN(len(e.examples))], true
	case epsilon, look, neg:
		return "", true
	case ruleRef:
		return g.derive(r, g.body(e.text), fuel)
	case alt, ord:
		return g.derive(r, e.kids[r.IntN(len(e.kids))], fuel)
	case opt:
		repeat = r.IntN(2)
	case star:
		repeat = r.IntN(3)
	case plus:
		repeat = 1 + r.IntN(2)
	}
	var b strings.Builder
	for range repeat {
		for _, k := range e.kids {
			s, ok := g.derive(r, k, fuel)
			if !ok {
				return "", false
			}
			b.WriteString(s)
		}
	}
	return b.String(), true
}

func (g grammar) body(name string) *expr {
	i := slices.IndexFunc(g, func(r rule) bool { return r.name == name })
	return g[i].body
}

// paradoxical reports whether some negative lookahead !x or ordered
// choice x / y depends on itself: parsing x may involve parsing the same
// expression again at the same position. Neither instaparse nor this module
// assigns a meaning to such grammars, an example of which is S = !S 'a'.
func (g grammar) paradoxical() bool {
	nullable := g.nullableRules()
	var check func(e *expr) bool
	check = func(e *expr) bool {
		var subjects []*expr
		switch e.kind {
		case neg:
			subjects = e.kids
		case ord:
			subjects = e.kids[:len(e.kids)-1]
		}
		seen := make(map[*expr]bool)
		for _, s := range subjects {
			g.leftmost(s, nullable, seen)
		}
		return seen[e] || slices.ContainsFunc(e.kids, check)
	}
	return slices.ContainsFunc(g, func(r rule) bool { return check(r.body) })
}

// leftmost adds to seen all compound expressions that may be parsed at the
// position where e starts.
func (g grammar) leftmost(e *expr, nullable map[string]bool, seen map[*expr]bool) {
	if e.kind == terminal || seen[e] {
		return
	}
	seen[e] = true
	if e.kind == ruleRef {
		g.leftmost(g.body(e.text), nullable, seen)
		return
	}
	for _, k := range e.kids {
		g.leftmost(k, nullable, seen)
		if e.kind == cat && !k.nullable(nullable) {
			return
		}
	}
}

// nullableRules returns the rules that may match without consuming input.
func (g grammar) nullableRules() map[string]bool {
	rules := make(map[string]bool)
	for changed := true; changed; {
		changed = false
		for _, r := range g {
			if !rules[r.name] && r.body.nullable(rules) {
				rules[r.name] = true
				changed = true
			}
		}
	}
	return rules
}

func (e *expr) nullable(rules map[string]bool) bool {
	isNullable := func(k *expr) bool { return k.nullable(rules) }
	switch e.kind {
	case terminal:
		return slices.Contains(e.examples, "")
	case ruleRef:
		return rules[e.text]
	case epsilon, opt, star, look, neg:
		return true
	case alt, ord:
		return slices.ContainsFunc(e.kids, isNullable)
	default:
		return !slices.ContainsFunc(e.kids, func(k *expr) bool { return !isNullable(k) })
	}
}

func (g grammar) String() string {
	lines := make([]string, len(g))
	for i, r := range g {
		name := r.name
		if r.hideTag {
			name = "<" + name + ">"
		}
		lines[i] = name + " = " + r.body.String()
	}
	return strings.Join(lines, "\n")
}

var word = regexp.MustCompile(`^\w+$`)

func (e *expr) String() string {
	parts := make([]string, len(e.kids))
	for i, k := range e.kids {
		parts[i] = k.String()
		// Lookahead cannot be the operand of a prefix or postfix operator.
		if len(k.kids) > 1 || len(e.kids) == 1 && (k.kind == look || k.kind == neg) {
			parts[i] = "(" + parts[i] + ")"
		}
	}
	switch e.kind {
	case epsilon:
		return "epsilon"
	case cat:
		return strings.Join(parts, " ")
	case alt:
		return strings.Join(parts, " | ")
	case ord:
		return strings.Join(parts, " / ")
	case opt:
		if word.MatchString(parts[0]) { // use both notations
			return "[" + parts[0] + "]"
		}
		return parts[0] + "?"
	case star:
		if word.MatchString(parts[0]) {
			return "{" + parts[0] + "}"
		}
		return parts[0] + "*"
	case plus:
		return parts[0] + "+"
	case look:
		return "&" + parts[0]
	case neg:
		return "!" + parts[0]
	case hide:
		return "<" + parts[0] + ">"
	default:
		return e.text
	}
}
