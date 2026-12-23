package insta

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"unicode"
)

// coreRules are the rules that RFC 5234 makes available in every ABNF grammar.
// None of them refers to another rule. LWSP is as in instaparse, which accepts
// less than the RFC does.
var coreRules = Grammar{
	{"ALPHA", Regexp(`[a-zA-Z]`)},
	{"BIT", Regexp(`[01]`)},
	{"CHAR", Regexp(`[\x01-\x7F]`)},
	{"CR", String("\r")},
	{"CRLF", String("\r\n")},
	{"CTL", Regexp(`[\x00-\x1F\x7F]`)},
	{"DIGIT", Regexp(`[0-9]`)},
	{"DQUOTE", String(`"`)},
	{"HEXDIG", Regexp(`[0-9a-fA-F]`)},
	{"HTAB", String("\t")},
	{"LF", String("\n")},
	{"LWSP", Alt(String(" "), String("\t"), Star(Cat(String("\r\n"), Alt(String(" "), String("\t")))))},
	{"OCTET", Regexp(`[\x00-\xFF]`)},
	{"SP", String(" ")},
	{"VCHAR", Regexp(`[\x21-\x7E]`)},
	{"WSP", Alt(String(" "), String("\t"))},
}

// abnfParser returns the parser for the ABNF notation, which is itself an
// ordinary insta parser.
var abnfParser = sync.OnceValue(func() *Parser {
	// White space includes comments. Between the parts of a concatenation
	// it is mandatory.
	ws := Hide(Regexp(`(?:\s|;[^\r\n]*)*`))
	gap := Hide(Regexp(`(?:\s|;[^\r\n]*)+`))

	tok := func(s string) *Expr { return Hide(String(s)) }
	between := func(open string, e *Expr, close string) *Expr {
		return Cat(tok(open), ws, e, ws, tok(close))
	}
	separated := func(e, sep *Expr) *Expr { return Cat(e, Star(Cat(sep, e))) }
	// number matches a value such as %d10, %d13.10 or %d48-57.
	number := func(base, digit string) *Expr {
		n := digit + "+"
		return Regexp("%" + base + n + `(?:(?:\.` + n + ")+|-" + n + ")?")
	}
	body := NT("alternation")

	return Must(NewFromGrammar(Grammar{
		{"rulelist", Cat(ws, Plus(NT("rule")))},
		{"rhs", Cat(ws, body, ws)},
		{"rule", Cat(Alt(NT("rulename"), NT("hide-tag")), ws, Alt(tok("="), tok("=/")), ws, body, ws)},
		{"rulename", Regexp(`[a-zA-Z][-a-zA-Z0-9]*`)},
		{"hide-tag", between("<", NT("rulename"), ">")},
		{"alternation", separated(NT("concatenation"), Cat(ws, tok("/"), ws))},
		{"concatenation", separated(NT("repetition"), gap)},
		{"repetition", Cat(Opt(Cat(NT("repeat"), ws)), NT("element"))},
		{"repeat", Regexp(`[0-9]*\*[0-9]*|[0-9]+`)},
		{"element", HideTag(Alt(NT("rulename"), NT("group"), NT("option"), NT("hide"), NT("look"),
			NT("neg"), NT("char-val"), NT("num-val"), NT("regexp")))},
		{"group", between("(", body, ")")},
		{"option", between("[", body, "]")},
		{"hide", between("<", body, ">")},
		{"look", Cat(tok("&"), ws, NT("element"))},
		{"neg", Cat(tok("!"), ws, NT("element"))},
		{"char-val", Alt(Regexp(`"[ !#-~]*"`), Regexp(`'[ -&(-~]*'`))},
		{"num-val", Alt(number("[bB]", "[01]"), number("[dD]", "[0-9]"), number("[xX]", "[0-9a-fA-F]"))},
		{"regexp", Alt(Regexp(`#'[^'\\]*(?:\\.[^'\\]*)*'`), Regexp(`#"[^"\\]*(?:\\.[^"\\]*)*"`))},
	}))
})

// ParseABNF converts rules in ABNF notation to a [Grammar], for combining with
// other rules. The options [WithStringCI] and [WithUppercaseRules] apply.
//
// Several definitions of the same rule, whether written with = or =/, are
// alternatives. The core rules of RFC 5234, such as ALPHA and DIGIT, are
// appended to the result if the rules refer to them without defining them.
func ParseABNF(rules string, opts ...Option) (Grammar, error) {
	c := newConfig(opts)
	c.input = ABNF
	return c.parseGrammar(rules)
}

// ABNFExpr converts the right-hand side of a rule in ABNF notation to an
// expression. The options [WithStringCI] and [WithUppercaseRules] apply.
//
// The expression may refer to core rules such as DIGIT, but it is up to the
// caller to define them.
func ABNFExpr(rhs string, opts ...Option) (*Expr, error) {
	c := newConfig(opts)
	c.input = ABNF
	tree, err := abnfParser().Parse(rhs, Start("rhs"))
	if err != nil {
		return nil, &GrammarError{Err: err}
	}
	e, err := c.abnfExpr(tree.Child("alternation"))
	if err != nil {
		return nil, &GrammarError{Err: err}
	}
	return e, nil
}

func (c *config) parseABNF(rules string) (Grammar, error) {
	tree, err := abnfParser().Parse(rules, Start("rulelist"))
	if err != nil {
		return nil, &GrammarError{Err: err}
	}
	var g Grammar
	index := make(map[string]int) // of each rule in g
	for rule := range tree.Nodes() {
		left := rule.Children[0].(*Node)
		name, hide := c.abnfRuleName(left), left.Tag == "hide-tag"
		e, err := c.abnfExpr(rule.Child("alternation"))
		if err != nil {
			return nil, &GrammarError{Rule: name, Err: err}
		}
		i, ok := index[name]
		if !ok {
			index[name] = len(g)
			g = append(g, Rule{name, e.withHideTag(hide)})
			continue
		}
		old := g[i].Expr
		g[i].Expr = Alt(old.withHideTag(false), e).withHideTag(hide || old.hideTag)
	}
	return g.withCoreRules(), nil
}

// withCoreRules appends to g the core rules that it uses but does not define.
func (g Grammar) withCoreRules() Grammar {
	var names []string
	for _, r := range g {
		names = r.Expr.references(names)
	}
	missing := make(map[string]bool)
	for _, name := range names {
		missing[name] = true
	}
	for _, r := range g {
		delete(missing, r.Name)
	}
	for _, r := range coreRules {
		if missing[r.Name] {
			g = append(g, r)
		}
	}
	return g
}

func (c *config) abnfRuleName(n *Node) string {
	if c.upperRules {
		return strings.ToUpper(n.Text())
	}
	return n.Text()
}

// abnfExpr converts a tree produced by the ABNF parser.
func (c *config) abnfExpr(n *Node) (*Expr, error) {
	switch n.Tag {
	case "rulename":
		return NT(c.abnfRuleName(n)), nil
	case "char-val":
		s := n.Text()
		return c.literal(s[1 : len(s)-1]), nil
	case "num-val":
		return abnfNumber(n.Text())
	case "regexp":
		return Regexp(unquoteRegexp(n.Text())), nil
	}

	var kids []*Expr
	for k := range n.Nodes() {
		if k.Tag == "repeat" {
			continue
		}
		e, err := c.abnfExpr(k)
		if err != nil {
			return nil, err
		}
		kids = append(kids, e)
	}
	switch n.Tag {
	case "alternation":
		return Alt(kids...), nil
	case "concatenation":
		return Cat(kids...), nil
	case "repetition":
		if repeat := n.Child("repeat"); repeat != nil {
			return abnfRepeat(repeat.Text(), kids[0])
		}
		return kids[0], nil
	case "group":
		return kids[0], nil
	case "option":
		return Opt(kids[0]), nil
	case "hide":
		return Hide(kids[0]), nil
	case "look":
		return Look(kids[0]), nil
	case "neg":
		return Neg(kids[0]), nil
	}
	return nil, fmt.Errorf("unexpected syntax node %s", n.Tag)
}

// abnfRepeat repeats e as often as count says, which is of the form n or n*m,
// where both n and m are optional in the latter.
func abnfRepeat(count string, e *Expr) (*Expr, error) {
	low, high, ranged := strings.Cut(count, "*")
	if !ranged {
		high = low
	}
	min, max := 0, Unbounded
	var err error
	if low != "" {
		if min, err = strconv.Atoi(low); err != nil {
			return nil, fmt.Errorf("repetition count %s out of range", low)
		}
	}
	if high != "" {
		if max, err = strconv.Atoi(high); err != nil {
			return nil, fmt.Errorf("repetition count %s out of range", high)
		}
	}
	switch {
	case max != Unbounded && min > max:
		return nil, fmt.Errorf("repetition %s: minimum exceeds maximum", count)
	case min == 0 && max == Unbounded:
		return Star(e), nil
	case min == 1 && max == Unbounded:
		return Plus(e), nil
	case min == 0 && max == 1:
		return Opt(e), nil
	}
	return Rep(min, max, e), nil
}

// abnfNumber converts a numeric value: a character such as %x41, a sequence of
// them such as %d13.10, or a range such as %x30-39.
func abnfNumber(lit string) (*Expr, error) {
	base := map[byte]int{'b': 2, 'd': 10, 'x': 16}[lit[1]|0x20]
	parse := func(digits string) (rune, error) {
		v, err := strconv.ParseInt(digits, base, 32)
		if err != nil || v > unicode.MaxRune {
			return 0, fmt.Errorf("%s: %s is not a Unicode code point", lit, digits)
		}
		return rune(v), nil
	}
	if first, last, ok := strings.Cut(lit[2:], "-"); ok {
		lo, err := parse(first)
		if err != nil {
			return nil, err
		}
		hi, err := parse(last)
		if err != nil {
			return nil, err
		}
		if lo > hi {
			return nil, fmt.Errorf("character range %s: minimum exceeds maximum", lit)
		}
		return CharRange(lo, hi), nil
	}
	var chars []*Expr
	for digits := range strings.SplitSeq(lit[2:], ".") {
		r, err := parse(digits)
		if err != nil {
			return nil, err
		}
		chars = append(chars, Char(r))
	}
	return Cat(chars...), nil
}
