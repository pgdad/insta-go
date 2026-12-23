package insta

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"iter"
	"os"
	"sync"
)

// ErrUnknownRule is reported, wrapped, if a start rule is not defined.
var ErrUnknownRule = errors.New("unknown rule")

// A Parser parses text according to a grammar. It is safe for concurrent use.
type Parser struct {
	grammar Grammar
	start   string
	output  OutputFormat

	// programs holds the compiled grammar for each UnhideMode.
	programs [UnhideAll + 1]func() (*program, error)
}

// New builds a parser from a grammar in EBNF notation, or in the notation set
// with [WithInputFormat]. If the grammar is invalid the error is a
// [*GrammarError].
func New(grammar string, opts ...Option) (*Parser, error) {
	c := newConfig(opts)
	g, err := c.parseGrammar(grammar)
	if err != nil {
		return nil, err
	}
	return c.build(g)
}

// MustNew is like [New] but panics if the grammar is invalid. It simplifies the
// initialization of global variables.
func MustNew(grammar string, opts ...Option) *Parser {
	return Must(New(grammar, opts...))
}

// Must returns v, or panics if err is not nil. It can be wrapped around calls
// such as [NewFromGrammar] or [ParseEBNF] in the initialization of variables.
func Must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// NewFromGrammar builds a parser from rules made with combinators.
func NewFromGrammar(g Grammar, opts ...Option) (*Parser, error) {
	return newConfig(opts).build(g)
}

// NewFromReader is like [New], with the grammar read from r.
func NewFromReader(r io.Reader, opts ...Option) (*Parser, error) {
	b, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("reading grammar: %w", err)
	}
	return New(string(b), opts...)
}

// NewFromFile is like [New], with the grammar read from the named file.
func NewFromFile(name string, opts ...Option) (*Parser, error) {
	b, err := os.ReadFile(name)
	return newFromFile(name, b, err, opts)
}

// NewFromFS is like [New], with the grammar read from the named file of fsys.
// It works well together with the embed package.
func NewFromFS(fsys fs.FS, name string, opts ...Option) (*Parser, error) {
	b, err := fs.ReadFile(fsys, name)
	return newFromFile(name, b, err, opts)
}

func newFromFile(name string, b []byte, err error, opts []Option) (*Parser, error) {
	if err != nil {
		return nil, fmt.Errorf("reading grammar: %w", err)
	}
	p, err := New(string(b), opts...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return p, nil
}

func (c *config) build(g Grammar) (*Parser, error) {
	g = g.dedupe()
	if err := g.check(); err != nil {
		return nil, err
	}
	p := &Parser{grammar: g, start: c.start, output: c.output}
	if p.start == "" {
		p.start = g[0].Name
	}
	if g.Lookup(p.start) == nil {
		return nil, &GrammarError{Err: fmt.Errorf("start rule: %w: %s", ErrUnknownRule, p.start)}
	}
	if c.whitespace != nil {
		p.grammar = g.withWhitespace(p.start, c.whitespace)
	}
	for mode := range p.programs {
		p.programs[mode] = sync.OnceValues(func() (*program, error) {
			return compile(p.unhidden(UnhideMode(mode)), c.regexp)
		})
	}
	if _, err := p.programs[0](); err != nil {
		return nil, err
	}
	return p, nil
}

func (p *Parser) unhidden(mode UnhideMode) Grammar {
	g := p.grammar
	if mode&UnhideContent != 0 {
		g = g.mapExprs((*Expr).unhideContent)
	}
	if mode&UnhideTags != 0 {
		g = g.mapExprs(func(e *Expr) *Expr { return e.withHideTag(false) })
	}
	return g
}

// Grammar returns the parser's rules. The caller may modify the slice.
func (p *Parser) Grammar() Grammar { return append(Grammar(nil), p.grammar...) }

// StartRule returns the name of the start rule.
func (p *Parser) StartRule() string { return p.start }

// String returns the grammar in EBNF notation, with the start rule first. If
// it contains only constructs that EBNF can express (see [Expr.String]), it can
// be passed to [New] to get an equivalent parser.
func (p *Parser) String() string {
	g := make(Grammar, 0, len(p.grammar))
	g = append(g, Rule{p.start, p.grammar.Lookup(p.start)})
	for _, r := range p.grammar {
		if r.Name != p.start {
			g = append(g, r)
		}
	}
	return g.String()
}

// Parse parses text and returns the first tree found.
//
// If the text does not match the grammar, the error is a [*ParseError] and the
// tree is nil, unless the option [Total] is given. If the grammar is ambiguous,
// it is unspecified which of the possible trees is returned.
func (p *Parser) Parse(text string, opts ...ParseOption) (*Node, error) {
	c, ref, err := p.prepare(opts)
	if err != nil {
		return nil, err
	}
	if c.optimize && !c.partial && !c.total {
		if rep := repetitionOf(ref.target); rep != nil {
			if val, ok := rep.parse(text, c.trace); ok {
				return p.export(ref, result{val, len(text)}), nil
			}
		}
	}
	var tree *Node
	p.parses(text, c, ref)(func(t *Node, e error) bool {
		tree, err = t, e
		return false
	})
	return tree, err
}

// Parses returns an iterator over all parses of text. Each tree is computed
// only when the iterator advances to it, so it is fine to look at just a few
// parses of a highly ambiguous text. The order is unspecified.
//
// If there is no parse, the iterator yields a single pair with the error that
// [Parser.Parse] would return. With the option [Total], that error accompanies
// each of the resulting trees.
func (p *Parser) Parses(text string, opts ...ParseOption) iter.Seq2[*Node, error] {
	return func(yield func(*Node, error) bool) {
		c, ref, err := p.prepare(opts)
		if err != nil {
			yield(nil, err)
			return
		}
		for tree, err := range p.parses(text, c, ref) {
			if !yield(tree, err) {
				return
			}
		}
	}
}

// ParseAll returns all parses of text as a slice. Highly ambiguous grammars can
// have an exponential number of parses; consider [Parser.Parses] for them.
func (p *Parser) ParseAll(text string, opts ...ParseOption) ([]*Node, error) {
	var trees []*Node
	var err error
	for tree, e := range p.Parses(text, opts...) {
		err = e
		if tree != nil {
			trees = append(trees, tree)
		}
	}
	return trees, err
}

// prepare returns the settings for a parse and the reference to its start rule.
func (p *Parser) prepare(opts []ParseOption) (*parseConfig, *pnode, error) {
	c := &parseConfig{start: p.start}
	for _, o := range opts {
		o(c)
	}
	pr, err := p.programs[c.unhide]()
	if err != nil {
		return nil, nil, err
	}
	ref := pr.refs[c.start]
	if ref == nil {
		return nil, nil, fmt.Errorf("start rule: %w: %s", ErrUnknownRule, c.start)
	}
	return c, ref, nil
}

// parses yields at least one pair.
func (p *Parser) parses(text string, c *parseConfig, ref *pnode) iter.Seq2[*Node, error] {
	return func(yield func(*Node, error) bool) {
		attempt := func(failAt int, err error) (ps *parse, found bool) {
			ps = newParse(text, failAt, c.trace)
			ps.start(ref, 0, !c.partial)
			for r, ok := ps.next(); ok; r, ok = ps.next() {
				if !yield(p.export(ref, r), err) {
					return ps, true
				}
				found = true
			}
			return ps, found
		}
		ps, found := attempt(-1, nil)
		if found {
			return
		}
		err := ps.parseError()
		if !c.total {
			yield(nil, err)
			return
		}
		ps.logf("Parse failure. Restarting for total parse.\n")
		if _, found := attempt(ps.furthest, err); !found {
			failure := nodeSeq(FailureTag, textSeq(text), 0, len(text))
			yield(nodeSeq(c.start, failure, 0, len(text)).node.export(p.output), err)
		}
	}
}

// export converts a result for the rule ref to a tree.
func (p *Parser) export(ref *pnode, r result) *Node {
	if ref.target.red == reduceTag {
		return r.val.node.export(p.output)
	}
	return (&inode{kids: r.val, end: r.end}).export(p.output)
}
