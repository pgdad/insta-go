package insta

import "errors"

// ParseABNF converts rules in ABNF notation to a [Grammar], for combining with
// other rules. The options [WithStringCI] and [WithUppercaseRules] apply.
func ParseABNF(rules string, opts ...Option) (Grammar, error) {
	c := newConfig(opts)
	c.input = ABNF
	return c.parseGrammar(rules)
}

// ABNFExpr converts the right-hand side of a rule in ABNF notation to an
// expression. The options [WithStringCI] and [WithUppercaseRules] apply.
func ABNFExpr(rhs string, opts ...Option) (*Expr, error) {
	return nil, errors.New("not implemented")
}

func (c *config) parseABNF(rules string) (Grammar, error) {
	return nil, errors.New("not implemented")
}
