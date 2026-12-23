package insta

import "io"

// OutputFormat selects how trees are written as text. The structure of a
// [Node] is the same in either format.
type OutputFormat uint8

const (
	// Hiccup is the compact format [:tag "child" ...].
	Hiccup OutputFormat = iota
	// Enlive is the map format {:tag :tag, :content ("child" ...)}.
	Enlive
)

// InputFormat is a notation for grammars.
type InputFormat uint8

const (
	// EBNF is instaparse's own flavor of extended Backus-Naur form.
	EBNF InputFormat = iota
	// ABNF is the notation of RFC 5234, with some extensions.
	ABNF
)

// An Option configures how a parser is built.
type Option func(*config)

type config struct {
	input      InputFormat
	output     OutputFormat
	start      string
	stringCI   *bool
	namespaced bool
	upperRules bool
	whitespace *Parser
	regexp     func(string) (Matcher, error)
}

func newConfig(opts []Option) *config {
	c := &config{regexp: compileStdRegexp}
	for _, o := range opts {
		o(c)
	}
	return c
}

// literal returns the expression for a string literal in a grammar.
func (c *config) literal(s string) *Expr {
	ci := c.input == ABNF
	if c.stringCI != nil {
		ci = *c.stringCI
	}
	if ci {
		return StringCI(s)
	}
	return String(s)
}

// WithInputFormat sets the notation the grammar is written in. The default is
// [EBNF].
func WithInputFormat(f InputFormat) Option { return func(c *config) { c.input = f } }

// WithOutputFormat sets the format in which resulting trees are printed. The
// default is [Hiccup].
func WithOutputFormat(f OutputFormat) Option { return func(c *config) { c.output = f } }

// WithStart sets the start rule. The default is the first rule.
func WithStart(rule string) Option { return func(c *config) { c.start = rule } }

// WithStringCI sets whether string literals in the grammar match without
// regard to case. The default is false for EBNF and true for ABNF. It has no
// effect on grammars built from combinators.
func WithStringCI(ci bool) Option { return func(c *config) { c.stringCI = &ci } }

// WithNamespacedRules allows namespaced rule names such as expr/number in EBNF.
// Such names may contain slashes and dots, except as the first character.
func WithNamespacedRules() Option { return func(c *config) { c.namespaced = true } }

// WithUppercaseRules converts the names of all rules in an ABNF grammar to
// upper case. This makes them case-insensitive, as the ABNF standard demands;
// the tags in the tree are then in upper case, too.
func WithUppercaseRules() Option { return func(c *config) { c.upperRules = true } }

// WithAutoWhitespace lets text that ws matches appear, optionally, before every
// token and at the end of the text. The whitespace is left out of the tree.
// See [StandardWhitespace] and [CommaWhitespace] for common choices.
//
// The rules of ws are added to the grammar, and replace rules of the same name.
func WithAutoWhitespace(ws *Parser) Option { return func(c *config) { c.whitespace = ws } }

// WithRegexpCompiler replaces package regexp as the engine for regular
// expressions, for instance to support lookaround. The function is called with
// each pattern exactly as written in the grammar.
func WithRegexpCompiler(compile func(pattern string) (Matcher, error)) Option {
	return func(c *config) { c.regexp = compile }
}

// A ParseOption configures a single parse.
type ParseOption func(*parseConfig)

type parseConfig struct {
	start    string
	partial  bool
	total    bool
	optimize bool
	unhide   UnhideMode
	trace    io.Writer
}

// UnhideMode selects what [Unhide] reveals.
type UnhideMode uint8

const (
	// UnhideContent reveals content hidden with <...> on right-hand sides.
	UnhideContent UnhideMode = 1 << iota
	// UnhideTags reveals the tags of rules hidden with <...> on the left.
	UnhideTags
	// UnhideAll reveals both.
	UnhideAll = UnhideContent | UnhideTags
)

// Start begins the parse at the named rule instead of the grammar's start rule.
func Start(rule string) ParseOption { return func(c *parseConfig) { c.start = rule } }

// Partial also accepts parses that do not reach the end of the text. Which one
// comes first is unspecified; it is usually a short one.
func Partial() ParseOption { return func(c *parseConfig) { c.partial = true } }

// Total makes the parser return a tree even if the text does not match. The
// text that could not be parsed is in a node tagged [FailureTag]. The error is
// still reported, together with the tree.
//
// The failure node takes the place of what the grammar expected. If all of that
// is hidden, so is the node; add [Unhide] with [UnhideContent] to see it.
func Total() ParseOption { return func(c *parseConfig) { c.total = true } }

// Unhide makes hidden parts of the tree visible, for debugging.
func Unhide(mode UnhideMode) ParseOption { return func(c *parseConfig) { c.unhide = mode & UnhideAll } }

// OptimizeMemory reduces memory use for grammars whose start rule ends in a
// repetition, by parsing one repetition at a time where possible and falling
// back to the usual method where not. For ambiguous grammars the resulting tree
// may differ. It has no effect in combination with [Total] or [Partial], or on
// [Parser.Parses].
func OptimizeMemory() ParseOption { return func(c *parseConfig) { c.optimize = true } }

// Trace writes a log of the parser's steps to w.
func Trace(w io.Writer) ParseOption { return func(c *parseConfig) { c.trace = w } }
