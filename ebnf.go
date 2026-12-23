package insta

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"unicode/utf16"
)

// ebnfParser returns the parser for the EBNF notation, which is itself an
// ordinary insta parser. The rule names are those of instaparse.
var ebnfParser = sync.OnceValue(func() *Parser { return newEBNFParser(isRuleNameRune) })

// ebnfNamespacedParser is the variant for [WithNamespacedRules].
var ebnfNamespacedParser = sync.OnceValue(func() *Parser {
	return newEBNFParser(func(i int, r rune) bool {
		return isRuleNameRune(i, r) || i > 0 && (r == '/' || r == '.')
	})
})

// isRuleNameRune reports whether r may appear at index i of a rule name.
func isRuleNameRune(i int, r rune) bool {
	return !strings.ContainsRune(", \r\t\n<>(){}[]+*?:=|'\"#&!;./", r)
}

// Named tokens rather than plain Regexps, for the sake of error messages.
var (
	stringLiteral = Match("string", Must(compileStdRegexp(`'[^'\\]*(?:\\.[^'\\]*)*'|"[^"\\]*(?:\\.[^"\\]*)*"`)))
	regexpLiteral = Match("regexp", Must(compileStdRegexp(`#'[^'\\]*(?:\\.[^'\\]*)*'|#"[^"\\]*(?:\\.[^"\\]*)*"`)))
)

func newEBNFParser(isName func(i int, r rune) bool) *Parser {
	// name matches a whole word that could be a rule name.
	name := func(s string) int {
		for i, r := range s {
			if !isName(i, r) {
				return i
			}
		}
		return len(s)
	}
	isEpsilon := func(word string) bool {
		switch word {
		case "Epsilon", "epsilon", "EPSILON", "eps", "ε":
			return true
		}
		return false
	}
	ruleName := MatcherFunc(func(s string) (int, bool) {
		n := name(s)
		return n, n > 0 && !isEpsilon(s[:n])
	})
	epsilonName := MatcherFunc(func(s string) (int, bool) {
		n := name(s)
		return n, isEpsilon(s[:n])
	})
	insideComment := MatcherFunc(func(s string) (int, bool) {
		for i := range len(s) {
			if strings.HasPrefix(s[i:], "(*") || strings.HasPrefix(s[i:], "*)") {
				return i, true
			}
		}
		return len(s), true
	})

	ws := Hide(NT("opt-whitespace"))
	tok := func(s string) *Expr { return Hide(String(s)) }
	body := NT("alt-or-ord")
	between := func(open, close string) *Expr { return Cat(tok(open), ws, body, ws, tok(close)) }
	postfix := func(s string) *Expr { return Cat(NT("factor"), ws, tok(s)) }
	separated := func(sep string) *Expr { return Cat(ws, tok(sep), ws, NT("cat")) }

	return Must(NewFromGrammar(Grammar{
		{"rules-or-expr", HideTag(Alt(NT("rules"), body))},
		{"rules", HideTag(Cat(ws, Plus(NT("rule"))))},
		{"comment", Cat(String("(*"), NT("inside-comment"), String("*)"))},
		{"inside-comment", Cat(Match("comment text", insideComment),
			Star(Cat(NT("comment"), Match("comment text", insideComment))))},
		{"opt-whitespace", Cat(Regexp(`[,\s]*`), Star(Cat(NT("comment"), Regexp(`[,\s]*`))))},
		{"rule-separator", Alt(String(":"), String(":="), String("::="), String("="))},
		{"rule", Cat(Alt(NT("nt"), NT("hide-nt")), ws, Hide(NT("rule-separator")), ws, body,
			ws, Opt(Cat(Hide(Alt(String(";"), String("."))), ws)))},
		{"nt", Match("rule name", ruleName)},
		{"hide-nt", Cat(tok("<"), ws, NT("nt"), ws, tok(">"))},
		{"alt-or-ord", HideTag(Alt(NT("alt"), NT("ord")))},
		{"alt", Cat(NT("cat"), Star(separated("|")))},
		{"ord", Cat(NT("cat"), Plus(separated("/")))},
		{"paren", between("(", ")")},
		{"hide", between("<", ">")},
		{"cat", Plus(Cat(ws, Alt(NT("factor"), NT("look"), NT("neg")), ws))},
		{"string", stringLiteral},
		{"regexp", regexpLiteral},
		{"opt", Alt(between("[", "]"), postfix("?"))},
		{"star", Alt(between("{", "}"), postfix("*"))},
		{"plus", postfix("+")},
		{"look", Cat(tok("&"), ws, NT("factor"))},
		{"neg", Cat(tok("!"), ws, NT("factor"))},
		{"epsilon", Match("epsilon", epsilonName)},
		{"factor", HideTag(Alt(NT("nt"), NT("string"), NT("regexp"), NT("opt"), NT("star"),
			NT("plus"), NT("paren"), NT("hide"), NT("epsilon")))},
	}))
}

// ParseEBNF converts rules in EBNF notation to a [Grammar], for combining with
// other rules. The options [WithStringCI] and [WithNamespacedRules] apply.
func ParseEBNF(rules string, opts ...Option) (Grammar, error) {
	c := newConfig(opts)
	c.input = EBNF
	return c.parseGrammar(rules)
}

// EBNFExpr converts the right-hand side of a rule in EBNF notation to an
// expression. The options [WithStringCI] and [WithNamespacedRules] apply.
func EBNFExpr(rhs string, opts ...Option) (*Expr, error) {
	c := newConfig(opts)
	c.input = EBNF
	tree, err := c.ebnfParser().Parse(rhs, Start("alt-or-ord"))
	if err != nil {
		return nil, &GrammarError{Err: err}
	}
	e, err := c.ebnfExpr(tree.Children[0].(*Node))
	if err != nil {
		return nil, &GrammarError{Err: err}
	}
	return e, nil
}

// parseGrammar parses rules in the configured notation.
func (c *config) parseGrammar(rules string) (Grammar, error) {
	if c.input == ABNF {
		return c.parseABNF(rules)
	}
	tree, err := c.ebnfParser().Parse(rules, Start("rules"))
	if err != nil {
		return nil, &GrammarError{Err: err}
	}
	var g Grammar
	for rule := range tree.Nodes() {
		name, hide := rule.Children[0].(*Node), false
		if name.Tag == "hide-nt" {
			name, hide = name.Child("nt"), true
		}
		e, err := c.ebnfExpr(rule.Children[1].(*Node))
		if err != nil {
			return nil, &GrammarError{Rule: name.Text(), Err: err}
		}
		if hide {
			e = HideTag(e)
		}
		g = append(g, Rule{name.Text(), e})
	}
	return g, nil
}

func (c *config) ebnfParser() *Parser {
	if c.namespaced {
		return ebnfNamespacedParser()
	}
	return ebnfParser()
}

// ebnfExpr converts a tree produced by the EBNF parser.
func (c *config) ebnfExpr(n *Node) (*Expr, error) {
	switch n.Tag {
	case "nt":
		return NT(n.Text()), nil
	case "string":
		s, err := unquote(n.Text())
		if err != nil {
			return nil, err
		}
		return c.literal(s), nil
	case "regexp":
		return Regexp(unquoteRegexp(n.Text())), nil
	case "epsilon":
		return Epsilon(), nil
	}

	var kids []*Expr
	for k := range n.Nodes() {
		e, err := c.ebnfExpr(k)
		if err != nil {
			return nil, err
		}
		kids = append(kids, e)
	}
	switch n.Tag {
	case "alt":
		return Alt(kids...), nil
	case "ord":
		return Ord(kids...), nil
	case "cat":
		return Cat(kids...), nil
	case "paren":
		return kids[0], nil
	case "hide":
		return Hide(kids[0]), nil
	case "opt":
		return Opt(kids[0]), nil
	case "star":
		return Star(kids[0]), nil
	case "plus":
		return Plus(kids[0]), nil
	case "look":
		return Look(kids[0]), nil
	case "neg":
		return Neg(kids[0]), nil
	}
	return nil, fmt.Errorf("unexpected syntax node %s", n.Tag)
}

// unquote interprets a string literal in single or double quotes, including the
// quotes. The escapes are those of Clojure, and \'.
func unquote(lit string) (string, error) {
	s := lit[1 : len(lit)-1]
	if !strings.Contains(s, `\`) {
		return s, nil
	}
	var b strings.Builder
	for s != "" {
		if s[0] != '\\' {
			b.WriteByte(s[0])
			s = s[1:]
			continue
		}
		if len(s) == 1 {
			return "", fmt.Errorf("unfinished escape sequence in %s", lit)
		}
		c := s[1]
		s = s[2:]
		switch {
		case strings.IndexByte(`'"\`, c) >= 0:
			b.WriteByte(c)
		case c == 'n':
			b.WriteByte('\n')
		case c == 't':
			b.WriteByte('\t')
		case c == 'r':
			b.WriteByte('\r')
		case c == 'b':
			b.WriteByte('\b')
		case c == 'f':
			b.WriteByte('\f')
		case c == 'u':
			r, err := hex4(s)
			if err != nil {
				return "", fmt.Errorf(`invalid \u escape in %s`, lit)
			}
			s = s[4:]
			if utf16.IsSurrogate(r) && strings.HasPrefix(s, `\u`) {
				if r2, err := hex4(s[2:]); err == nil && utf16.IsSurrogate(r2) {
					r = utf16.DecodeRune(r, r2)
					s = s[6:]
				}
			}
			b.WriteRune(r)
		case '0' <= c && c <= '7':
			digits := string(c)
			for len(digits) < 3 && s != "" && '0' <= s[0] && s[0] <= '7' {
				digits += s[:1]
				s = s[1:]
			}
			v, err := strconv.ParseUint(digits, 8, 8)
			if err != nil {
				return "", fmt.Errorf(`octal escape \%s out of range in %s`, digits, lit)
			}
			b.WriteRune(rune(v))
		default:
			return "", fmt.Errorf(`unsupported escape sequence \%c in %s`, c, lit)
		}
	}
	return b.String(), nil
}

func hex4(s string) (rune, error) {
	if len(s) < 4 {
		return 0, errors.New("too short")
	}
	v, err := strconv.ParseUint(s[:4], 16, 16)
	return rune(v), err
}

// unquoteRegexp returns the pattern of a regexp literal such as #'[a-z]+'. Only
// an escaped single quote is changed; everything else is up to the regular
// expression engine.
func unquoteRegexp(lit string) string {
	s := lit[2 : len(lit)-1]
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			if s[i] != '\'' {
				b.WriteByte('\\')
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
