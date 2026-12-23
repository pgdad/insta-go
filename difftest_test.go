package insta_test

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"unicode/utf16"
	"unicode/utf8"

	insta "github.com/pgdad/insta-go"
)

var difftestCorpus = flag.String("difftest.corpus", "testdata/difftest.jsonl.gz",
	"answers of the original instaparse to compare with")

// maxParses limits how many parses of one text TestDifferential looks at. It
// is well above the limit used for the corpus, because the order differs.
const maxParses = 100

// maxOverlooked is how many sets of parses may be incomplete. Both
// implementations stop looking for more parses once a round of the search
// finds only trees that are already known. So for highly ambiguous grammars
// each may overlook some, depending on the order in which it finds them.
const maxOverlooked = 20

// A diffCase is a grammar together with the answers that the original
// instaparse gave. See internal/difftest for how the corpus is made.
type diffCase struct {
	Name       string
	Grammar    string
	Whitespace string
	StringCI   bool
	Start      string
	Printed    string // the grammar as printed by instaparse
	Results    []diffResult
}

type diffResult struct {
	Input          string
	Failure        *diffFailure
	Parses         *diffParses
	Partial        *diffParses
	Total          *diffParses
	UnhideContent  *diffParses
	UnhideTags     *diffParses
	UnhideAll      *diffParses
	Enlive         *diffParses
	Optimized      string
	OptimizedCrash bool
}

type diffFailure struct {
	Index, Line, Column int // in UTF-16 units
	Text                string
	Expected            []string
}

type diffParses struct {
	Trees      []string
	Incomplete bool       // instaparse was stopped before it had found all
	Missed     []string   // correct parses not among Trees; for Total, conceivable ones
	Unchecked  bool       // Missed is unknown because there are too many
	Spans      [][][2]int // for each tree the spans of its nodes, parents first
}

// diffStats counts what was compared, and what could not be.
type diffStats struct {
	texts, sets, parses, spans, failures                                        atomic.Int64
	cutOff, missed, overlooked, printed, order, spansSkipped, optimizedMistakes atomic.Int64
}

// TestDifferential replays the answers of the original instaparse.
func TestDifferential(t *testing.T) {
	f, err := os.Open(*difftestCorpus)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	var r io.Reader = bufio.NewReader(f)
	if strings.HasSuffix(*difftestCorpus, ".gz") {
		if r, err = gzip.NewReader(r); err != nil {
			t.Fatal(err)
		}
	}

	var stats diffStats
	t.Run("cases", func(t *testing.T) {
		for dec := json.NewDecoder(r); ; {
			var c diffCase
			if err := dec.Decode(&c); err == io.EOF {
				break
			} else if err != nil {
				t.Fatal(err)
			}
			t.Run(c.Name, func(t *testing.T) {
				t.Parallel()
				c.run(t, &stats)
			})
		}
	})
	t.Logf("compared %d texts: %d parses in %d sets, spans of %d parses, %d failures",
		stats.texts.Load(), stats.parses.Load(), stats.sets.Load(), stats.spans.Load(), stats.failures.Load())
	t.Logf("%d sets of parses are too large to compare more than their minimum size", stats.cutOff.Load())
	t.Logf("%d sets of parses in which instaparse overlooked some", stats.missed.Load())
	overlooked := stats.overlooked.Load()
	t.Logf("%d sets of parses in which we overlooked some", overlooked)
	if overlooked > maxOverlooked {
		t.Errorf("overlooked parses in %d cases, want at most %d", overlooked, maxOverlooked)
	}
	t.Logf("%d failures that differ in what is followed by end-of-string", stats.order.Load())
	t.Logf("%d grammars printed by instaparse with different parentheses", stats.printed.Load())
	t.Logf("spans of %d parses skipped because they are ambiguous", stats.spansSkipped.Load())
	t.Logf("%d mistakes of instaparse with :optimize :memory", stats.optimizedMistakes.Load())
}

func (c *diffCase) parser(t *testing.T, opts ...insta.Option) *insta.Parser {
	switch c.Whitespace {
	case "":
	case ":standard":
		opts = append(opts, insta.WithAutoWhitespace(insta.StandardWhitespace()))
	case ":comma":
		opts = append(opts, insta.WithAutoWhitespace(insta.CommaWhitespace()))
	default:
		opts = append(opts, insta.WithAutoWhitespace(insta.MustNew(c.Whitespace)))
	}
	p, err := insta.New(c.Grammar, append(opts, insta.WithStringCI(c.StringCI), insta.WithStart(c.Start))...)
	if err != nil {
		t.Fatalf("grammar:\n%s\n%v", c.Grammar, err)
	}
	return p
}

func (c *diffCase) run(t *testing.T, stats *diffStats) {
	p := c.parser(t)
	enlive := c.parser(t, insta.WithOutputFormat(insta.Enlive))
	reread, err := insta.New(p.String(), insta.WithStringCI(c.StringCI))
	if err != nil {
		t.Fatalf("printed grammar:\n%s\n%v", p, err)
	}
	c.comparePrinted(t, p.String(), stats)
	t.Logf("grammar:\n%s", c.Grammar)

	for _, r := range c.Results {
		stats.texts.Add(1)
		compare := func(mode string, p *insta.Parser, want *diffParses, opts ...insta.ParseOption) {
			t.Helper()
			if want != nil {
				want.compare(t, stats, fmt.Sprintf("%s of %q", mode, r.Input), p, r.Input, opts...)
			}
		}
		compare("parses", p, r.Parses)
		compare("parses with printed grammar", reread, r.Parses)
		compare("partial parses", p, r.Partial, insta.Partial())
		compare("total parses", p, r.Total, insta.Total())
		compare("parses with content", p, r.UnhideContent, insta.Unhide(insta.UnhideContent))
		compare("parses with tags", p, r.UnhideTags, insta.Unhide(insta.UnhideTags))
		compare("parses with everything", p, r.UnhideAll, insta.Unhide(insta.UnhideAll))
		if r.Enlive != nil {
			// The reference only knows Hiccup trees.
			r.Enlive.Unchecked = r.Parses.Unchecked || len(r.Parses.Missed) > 0
		}
		compare("Enlive parses", enlive, r.Enlive)
		r.compareSpans(t, stats, p)
		r.compareFirst(t, stats, p)
		if r.Failure != nil {
			stats.failures.Add(1)
			_, err := p.Parse(r.Input)
			r.Failure.compare(t, stats, r.Input, err)
		}
	}
}

// comparePrinted compares how the grammar is printed. Instaparse leaves out
// some necessary parentheses and prints some that are not needed, so these are
// only counted.
func (c *diffCase) comparePrinted(t *testing.T, printed string, stats *diffStats) {
	got, want := sortedRules(printed), sortedRules(c.Printed)
	if slices.Equal(got, want) {
		return
	}
	stats.printed.Add(1)
	noParens := strings.NewReplacer("(", "", ")", "")
	if noParens.Replace(strings.Join(got, "\n")) != noParens.Replace(strings.Join(want, "\n")) {
		t.Errorf("printed grammar:\n got %q\nwant %q", got, want)
	}
}

// compare checks the parses that p finds for text.
func (want *diffParses) compare(t *testing.T, stats *diffStats, what string,
	p *insta.Parser, text string, opts ...insta.ParseOption) {
	t.Helper()
	limit := maxParses
	if want.Incomplete || want.Unchecked {
		// Getting any further may take forever.
		limit = len(want.Trees)
	}
	got, complete := collect(p, text, limit, opts...)
	if len(want.Missed) > 0 && !want.Incomplete && !strings.HasPrefix(what, "total") {
		stats.missed.Add(1)
	}
	stats.sets.Add(1)
	if complete || !want.Unchecked {
		stats.parses.Add(int64(len(got)))
	} else if limit > 0 {
		stats.cutOff.Add(1) // only the number of parses is compared
	}
	if missing := without(want.Trees, got); complete && len(missing) > 0 {
		// These are correct, but see the comment on maxOverlooked.
		stats.overlooked.Add(1)
		t.Logf("%s: %d overlooked, such as %s", what, len(missing), missing[0])
		if len(got) == 0 {
			t.Errorf("%s: no result", what)
		}
	}
	surplus := without(without(got, want.Trees), want.Missed)
	if !want.Unchecked && len(surplus) > 0 {
		t.Errorf("%s: %d additional, such as %s", what, len(surplus), surplus[0])
	}
}

// compareSpans compares the text spans of all nodes. Trees that differ only in
// their spans are regarded as equal, and it is unspecified which one is
// returned, so this makes sense only if the tree determines the spans.
func (r *diffResult) compareSpans(t *testing.T, stats *diffStats, p *insta.Parser) {
	unique := r.UnhideAll == nil || len(r.UnhideAll.Trees) == 1 && !r.UnhideAll.Incomplete &&
		!r.UnhideAll.Unchecked && len(r.UnhideAll.Missed) == 0
	if len(r.Parses.Trees) == 0 {
		return
	}
	want := make(map[string][][2]int)
	for i, tree := range r.Parses.Trees {
		want[tree] = r.Parses.Spans[i]
	}
	compare := func(tree *insta.Node) {
		t.Helper()
		wantSpans, ok := want[tree.String()]
		if !ok {
			return
		}
		if !unique && !strings.EqualFold(tree.Text(), r.Input) {
			stats.spansSkipped.Add(1)
			return
		}
		stats.spans.Add(1)
		var got [][2]int
		for node := range tree.All() {
			start, end, _ := node.Span()
			got = append(got, [2]int{utf16Len(r.Input[:start]), utf16Len(r.Input[:end])})
		}
		if !slices.Equal(got, wantSpans) {
			t.Errorf("%q: spans of %s:\n got %v\nwant %v", r.Input, tree, got, wantSpans)
		}
	}
	n := 0
	for tree, err := range p.Parses(r.Input) {
		if err != nil {
			break
		}
		compare(tree)
		if n++; n == len(want) {
			break
		}
	}
}

// compareFirst checks the result of Parse, with and without OptimizeMemory.
func (r *diffResult) compareFirst(t *testing.T, stats *diffStats, p *insta.Parser) {
	all := slices.Concat(r.Parses.Trees, r.Parses.Missed)
	known := !r.Parses.Unchecked
	if known && (r.OptimizedCrash || r.Optimized != "" && !slices.Contains(all, r.Optimized)) {
		stats.optimizedMistakes.Add(1)
	}
	if len(all) == 0 {
		return
	}
	for _, opts := range [][]insta.ParseOption{nil, {insta.OptimizeMemory()}} {
		tree, err := p.Parse(r.Input, opts...)
		if err != nil {
			t.Errorf("Parse(%q) with %d options: %v", r.Input, len(opts), err)
		} else if known && !slices.Contains(all, tree.String()) {
			t.Errorf("Parse(%q) with %d options: wrong result %s", r.Input, len(opts), tree)
		}
	}
}

func (f *diffFailure) compare(t *testing.T, stats *diffStats, input string, err error) {
	t.Helper()
	var got *insta.ParseError
	if !errors.As(err, &got) {
		t.Errorf("%q: got error %v, want a failure at %d", input, err, f.Index)
		return
	}
	before := input[:got.Pos.Offset]
	line := before[strings.LastIndexAny(before, "\r\n")+1:]
	index, column := utf16Len(before), got.Pos.Column+utf16Len(line)-utf8.RuneCountInString(line)
	if index != f.Index || got.Pos.Line != f.Line || column != f.Column || got.LineText != f.Text {
		t.Errorf("%q: failure at %d, %d:%d in %q, want %d, %d:%d in %q", input,
			index, got.Pos.Line, column, got.LineText, f.Index, f.Line, f.Column, f.Text)
	}
	// Instaparse prints lookahead without necessary parentheses.
	normalize := func(s string) string {
		if strings.HasPrefix(s, "NOT ") {
			s = strings.NewReplacer("(", "", ")", "").Replace(s)
		}
		return strings.Replace(s, ":end-of-string", "end-of-string", 1)
	}
	var expected, want []string
	for _, x := range got.Expected {
		expected = append(expected, normalize(x.String()))
	}
	for _, s := range f.Expected {
		want = append(want, normalize(s))
	}
	surplus, missing := without(expected, want), without(want, expected)
	if slices.Contains(missing, "nil") {
		// Sometimes instaparse does not say what the lookahead was.
		missing = without(missing, []string{"nil"})
		surplus = slices.DeleteFunc(surplus, func(s string) bool { return strings.HasPrefix(s, "NOT ") })
	}
	if len(surplus)+len(missing) == 0 {
		return
	}
	// If something is expected with and without the end of the text following,
	// the former is only reported if it was tried first.
	bothWays := func(s string) bool {
		s, ok := strings.CutSuffix(s, " (followed by end-of-string)")
		return ok && slices.Contains(expected, s) && slices.Contains(want, s)
	}
	surplus, missing = slices.DeleteFunc(surplus, bothWays), slices.DeleteFunc(missing, bothWays)
	if len(surplus)+len(missing) == 0 {
		stats.order.Add(1)
		return
	}
	t.Errorf("%q: additional expectations %q, missing %q", input, surplus, missing)
}

func utf16Len(s string) int { return len(utf16.Encode([]rune(s))) }

// collect returns the parses of text, and whether these are all.
func collect(p *insta.Parser, text string, limit int, opts ...insta.ParseOption) (trees []string, complete bool) {
	if limit == 0 {
		return nil, false
	}
	for tree, err := range p.Parses(text, opts...) {
		if tree == nil && err != nil {
			break
		}
		if trees = append(trees, tree.String()); len(trees) == limit {
			return trees, false
		}
	}
	return trees, true
}

// without returns the elements of a that are not in b.
func without(a, b []string) []string {
	in := make(map[string]bool, len(b))
	for _, s := range b {
		in[s] = true
	}
	return slices.DeleteFunc(slices.Clone(a), func(s string) bool { return in[s] })
}

// sortedRules splits a printed grammar. The order of rules after the first is
// arbitrary in instaparse.
func sortedRules(grammar string) []string {
	rules := strings.Split(grammar, "\n")
	slices.Sort(rules[1:])
	return rules
}
