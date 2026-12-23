package insta

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// This file checks the engine against simple, slow and independent
// implementations of the same semantics on many random grammars.

// A posSet is a set of positions in a short text.
type posSet uint32

func (s posSet) has(i int) bool { return s>>i&1 != 0 }

// An oracle decides whether expressions match.
type oracle struct {
	g    Grammar
	text string
	ends map[string][]posSet // rule name, start -> possible ends
	good map[*Node]bool      // results of derives
	work int                 // steps taken by forests

	// denied is what negative lookahead takes to be true.
	denied map[string][]posSet
}

// newOracle computes what g matches at each position of text, according to the
// well-founded semantics of negation: alternately compute an upper and a lower
// bound of everything that matches, using the previous bound as the subject of
// negative lookahead. It panics if they do not meet, that is, if the grammar is
// paradoxical.
func newOracle(g Grammar, text string) *oracle {
	o := &oracle{g: g, text: text, good: make(map[*Node]bool)}
	subjects := Grammar{} // of negative lookahead, as rules of their own
	var lift func(e *Expr) *Expr
	lift = func(e *Expr) *Expr {
		e = e.mapKids(lift)
		if e.op == opNeg {
			name := fmt.Sprintf("subject %d", len(subjects))
			subjects = append(subjects, Rule{name, e.kids[0]})
			return Neg(NT(name))
		}
		return e
	}
	rules := append(g.mapExprs(lift), subjects...)

	fixpoint := func(denied map[string][]posSet) map[string][]posSet {
		o.denied, o.ends = denied, make(map[string][]posSet)
		for _, r := range rules {
			o.ends[r.Name] = make([]posSet, len(text)+1)
		}
		for changed := true; changed; {
			changed = false
			for _, r := range rules {
				for i := range len(text) + 1 {
					if e := o.match(r.Expr, i); e != o.ends[r.Name][i] {
						o.ends[r.Name][i] = e
						changed = true
					}
				}
			}
		}
		return o.ends
	}
	same := func(a, b map[string][]posSet) bool {
		return maps.EqualFunc(a, b, slices.Equal[[]posSet])
	}
	upper := fixpoint(nil)
	for {
		lower := fixpoint(upper)
		if same(lower, upper) {
			return o
		}
		next := fixpoint(lower)
		if same(next, upper) {
			panic("paradoxical grammar:\n" + g.String())
		}
		upper = next
	}
}

// paradoxical reports whether the subject of a negative lookahead may refer to
// the lookahead itself without consuming any text in between.
func paradoxical(g Grammar) bool {
	nullable := make(map[string]bool)
	var empty func(e *Expr) bool
	empty = func(e *Expr) bool {
		switch e.op {
		case opEpsilon, opOpt, opStar, opLook, opNeg:
			return true
		case opNT:
			return nullable[e.text]
		case opCat:
			return !slices.ContainsFunc(e.kids, func(k *Expr) bool { return !empty(k) })
		case opAlt, opOrd:
			return slices.ContainsFunc(e.kids, empty)
		case opPlus:
			return empty(e.kids[0])
		case opRep:
			return e.min == 0 || empty(e.kids[0])
		}
		return false
	}
	for range g {
		for _, r := range g {
			nullable[r.Name] = empty(r.Expr)
		}
	}
	// reaches reports whether e can need target at the same position.
	var reaches func(e, target *Expr, seen map[string]bool) bool
	reaches = func(e, target *Expr, seen map[string]bool) bool {
		if e == target {
			return true
		}
		if e.op == opNT {
			if seen[e.text] {
				return false
			}
			seen[e.text] = true
			return reaches(g.Lookup(e.text), target, seen)
		}
		for _, k := range e.kids {
			if reaches(k, target, seen) {
				return true
			}
			if e.op == opCat && !empty(k) {
				break
			}
		}
		return false
	}
	var bad func(e *Expr) bool
	bad = func(e *Expr) bool {
		return e.op == opNeg && reaches(e.kids[0], e, make(map[string]bool)) || slices.ContainsFunc(e.kids, bad)
	}
	return slices.ContainsFunc(g, func(r Rule) bool { return bad(r.Expr) })
}

func (o *oracle) matchAll(e *Expr, from posSet) posSet {
	var to posSet
	for i := range len(o.text) + 1 {
		if from.has(i) {
			to |= o.match(e, i)
		}
	}
	return to
}

// match returns the ends of all matches of e that start at i.
func (o *oracle) match(e *Expr, i int) posSet {
	here := posSet(1) << i
	switch e.op {
	case opEpsilon:
		return here
	case opString:
		if strings.HasPrefix(o.text[i:], e.text) {
			return here << len(e.text)
		}
		return 0
	case opNT:
		return o.ends[e.text][i]
	case opCat:
		for _, k := range e.kids {
			here = o.matchAll(k, here)
		}
		return here
	case opAlt, opOrd:
		var s posSet
		for _, k := range e.kids {
			s |= o.match(k, i)
		}
		return s
	case opOpt:
		return here | o.match(e.kids[0], i)
	case opStar:
		return o.repeat(e.kids[0], here, 0, Unbounded)
	case opPlus:
		return o.repeat(e.kids[0], here, 1, Unbounded)
	case opRep:
		return o.repeat(e.kids[0], here, e.min, e.max)
	case opLook:
		if o.match(e.kids[0], i) != 0 {
			return here
		}
		return 0
	case opNeg:
		if o.denied == nil || o.denied[e.kids[0].text][i] == 0 {
			return here
		}
		return 0
	}
	panic("unexpected expression " + e.String())
}

func (o *oracle) repeat(e *Expr, from posSet, min, max int) posSet {
	if max == Unbounded {
		max = min + len(o.text) + 1
	}
	var s posSet
	for n := 0; n <= max; n++ {
		if n >= min {
			s |= from
		}
		from = o.matchAll(e, from)
	}
	return s
}

// derives reports whether tree is what rule r of the grammar produces for some
// text. It only knows expressions without lookahead and hiding.
func (o *oracle) derives(n *Node) bool {
	good, ok := o.good[n]
	if !ok {
		e := o.g.Lookup(n.Tag)
		good = e != nil && o.covers(e, n.Children, 0).has(len(n.Children))
		o.good[n] = good
	}
	return good
}

// covers returns the ends of all prefixes of items[i:] that e produces.
func (o *oracle) covers(e *Expr, items []any, i int) posSet {
	here := posSet(1) << i
	all := func(e *Expr, from posSet) posSet {
		var to posSet
		for j := range len(items) + 1 {
			if from.has(j) {
				to |= o.covers(e, items, j)
			}
		}
		return to
	}
	repeat := func(min, max int) posSet {
		if max == Unbounded {
			max = min + len(items) + 1
		}
		var s posSet
		from := here
		for n := 0; n <= max; n++ {
			if n >= min {
				s |= from
			}
			from = all(e.kids[0], from)
		}
		// Unbounded repetitions leave out empty nodes, so that there may
		// be fewer than min.
		if (e.op == opPlus || e.max == Unbounded) && o.nullable(e.kids[0]) {
			s |= repeatFrom(all, e.kids[0], here, len(items))
		}
		return s
	}
	switch e.op {
	case opEpsilon:
		return here
	case opString:
		if i < len(items) && items[i] == any(e.text) {
			return here << 1
		}
		return 0
	case opNT:
		if i < len(items) {
			if n, ok := items[i].(*Node); ok && n.Tag == e.text && o.derives(n) {
				return here << 1
			}
		}
		return 0
	case opCat:
		for _, k := range e.kids {
			here = all(k, here)
		}
		return here
	case opAlt, opOrd:
		var s posSet
		for _, k := range e.kids {
			s |= o.covers(k, items, i)
		}
		return s
	case opOpt:
		return here | o.covers(e.kids[0], items, i)
	case opStar:
		return repeat(0, Unbounded)
	case opPlus:
		return repeat(1, Unbounded)
	case opRep:
		return repeat(e.min, e.max)
	}
	panic("unexpected expression " + e.String())
}

func repeatFrom(all func(*Expr, posSet) posSet, e *Expr, from posSet, n int) posSet {
	s := from
	for range n + 1 {
		from = all(e, from)
		s |= from
	}
	return s
}

func (o *oracle) nullable(e *Expr) bool {
	for i := range len(o.text) + 1 {
		if o.match(e, i).has(i) {
			return true
		}
	}
	return false
}

// checkSpans reports whether each node of the tree contains exactly the text
// that its span says. Nothing may be hidden in the grammar.
func checkSpans(root *Node, text string) error {
	if root.Text() != text {
		return fmt.Errorf("tree %s does not span the text %q", root, text)
	}
	for n := range root.All() {
		start, end, ok := n.Span()
		if !ok || start > end || end > len(text) || n.Text() != text[start:end] {
			return fmt.Errorf("node %s of tree %s has wrong span [%d %d]", n, root, start, end)
		}
	}
	return nil
}

// A grammarGen makes random grammars.
type grammarGen struct {
	*rand.Rand
	names     []string
	lookahead bool // use Look and Neg
	acyclic   bool // rules refer to later rules only
}

func (g *grammarGen) grammar() Grammar {
	var rules Grammar
	for i, name := range g.names {
		from := 0
		if g.acyclic {
			from = i + 1
		}
		rules = append(rules, Rule{name, g.expr(3, from)})
	}
	return rules
}

// expr returns an expression that may refer to rules starting at index from.
func (g *grammarGen) expr(depth, from int) *Expr {
	kid := func() *Expr { return g.expr(depth-1, from) }
	n := 12
	if g.lookahead {
		n = 14
	}
	if depth == 0 {
		n = 4
	}
	switch g.IntN(n) {
	case 0:
		return String("a")
	case 1:
		return String("b")
	case 2, 3:
		if from < len(g.names) {
			return NT(g.names[from+g.IntN(len(g.names)-from)])
		}
		return String([]string{"a", "b", "ab", ""}[g.IntN(4)])
	case 4, 5:
		return Cat(kid(), kid())
	case 6:
		return Cat(kid(), kid(), kid())
	case 7:
		return Alt(kid(), kid())
	case 8:
		return Ord(kid(), kid())
	case 9:
		return Opt(kid())
	case 10:
		if g.IntN(2) == 0 {
			return Star(kid())
		}
		return Plus(kid())
	case 11:
		lo := g.IntN(3)
		if g.IntN(3) == 0 {
			return Rep(lo, Unbounded, kid())
		}
		return Rep(lo, lo+g.IntN(3), kid())
	case 12:
		return Look(kid())
	default:
		return Neg(kid())
	}
}

// textsUpTo returns all strings over {a, b} up to the given length.
func textsUpTo(length int) []string {
	texts := []string{""}
	for i := 0; len(texts[i]) < length; i++ {
		texts = append(texts, texts[i]+"a", texts[i]+"b")
	}
	return texts
}

func TestOracleRecognition(t *testing.T) {
	texts := textsUpTo(5)
	count := 300
	if testing.Short() {
		count = 100
	}
	for _, lookahead := range []bool{false, true} {
		t.Run(fmt.Sprintf("lookahead=%t", lookahead), func(t *testing.T) {
			t.Parallel()
			gen := &grammarGen{Rand: rand.New(rand.NewPCG(1, 2)), names: []string{"S", "A", "B"}, lookahead: lookahead}
			matched := 0
			for range count {
				g := gen.grammar()
				if paradoxical(g) {
					continue
				}
				p := grammarOf(t, g...)
				for _, text := range texts {
					o := newOracle(g, text)
					want := o.ends["S"][0].has(len(text))
					for _, opts := range [][]ParseOption{nil, {OptimizeMemory()}} {
						tree, err := p.Parse(text, opts...)
						if got := err == nil; got != want {
							t.Fatalf("Parse(%q) (options: %d): match = %t, want %t\ngrammar:\n%s", text, len(opts), got, want, p)
						}
						if err != nil {
							continue
						}
						matched++
						if err := checkSpans(tree, text); err != nil {
							t.Fatalf("Parse(%q): %v\ngrammar:\n%s", text, err, p)
						}
						if !lookahead && !o.derives(tree) {
							t.Fatalf("Parse(%q): the grammar does not produce %s\ngrammar:\n%s", text, tree, p)
						}
					}
				}
			}
			if matched < count {
				t.Errorf("only %d texts matched; the test is too weak", matched)
			}
		})
	}
}

const maxWork = 20000

// forests returns every way for e to match text[i:j], in printed form. The
// grammar must be acyclic. If it takes more than maxWork steps the result is
// incomplete.
func (o *oracle) forests(e *Expr, i, j int) map[string]bool {
	out := make(map[string]bool)
	if o.work++; o.work > maxWork {
		return out // the caller has to ignore the result
	}
	add := func(m map[string]bool) {
		for s := range m {
			out[s] = true
		}
	}
	// seq adds the results for the first expression up to each split point,
	// combined with those of rest for the remaining text.
	seq := func(first *Expr, from int, rest func(k int) map[string]bool) {
		for k := from; k <= j; k++ {
			heads := o.forests(first, i, k)
			if len(heads) == 0 {
				continue
			}
			for tail := range rest(k) {
				if o.work += len(heads); o.work > maxWork {
					return
				}
				for head := range heads {
					out[head+tail] = true
				}
			}
		}
	}
	switch e.op {
	case opEpsilon:
		if i == j {
			out[""] = true
		}
	case opString:
		if o.text[i:j] == e.text {
			out[" "+quote(e.text)] = true
		}
	case opNT:
		for s := range o.forests(o.g.Lookup(e.text), i, j) {
			out[" [:"+e.text+s+"]"] = true
		}
	case opCat:
		if len(e.kids) == 1 {
			return o.forests(e.kids[0], i, j)
		}
		seq(e.kids[0], i, func(k int) map[string]bool {
			return o.forests(&Expr{op: opCat, kids: e.kids[1:]}, k, j)
		})
	case opAlt, opOrd:
		for _, k := range e.kids {
			add(o.forests(k, i, j))
		}
	case opOpt, opStar:
		if i == j {
			out[""] = true
		}
		if e.op == opOpt {
			add(o.forests(e.kids[0], i, j))
			break
		}
		if i < j {
			add(o.forests(Plus(e.kids[0]), i, j))
		}
	case opPlus:
		// Repetitions that match nothing count only if there is no other.
		if i == j {
			if len(o.forests(e.kids[0], i, i)) > 0 {
				out[""] = true
			}
			break
		}
		seq(e.kids[0], i+1, func(k int) map[string]bool {
			if k == j {
				return map[string]bool{"": true}
			}
			return o.forests(e, k, j)
		})
	case opRep:
		if e.min == 0 && i == j {
			out[""] = true
		}
		if e.max > 0 {
			seq(e.kids[0], i, func(k int) map[string]bool {
				return o.forests(&Expr{op: opRep, min: max(e.min-1, 0), max: e.max - 1, kids: e.kids}, k, j)
			})
		}
	default:
		panic("unexpected expression " + e.String())
	}
	return out
}

func hasUnboundedRep(e *Expr) bool {
	return e.op == opRep && e.max == Unbounded || slices.ContainsFunc(e.kids, hasUnboundedRep)
}

// TestOracleAllParses checks that the set of parses is complete, for grammars
// where it is finite.
func TestOracleAllParses(t *testing.T) {
	t.Parallel()
	texts := textsUpTo(4)
	count := 300
	if testing.Short() {
		count = 100
	}
	gen := &grammarGen{Rand: rand.New(rand.NewPCG(3, 4)), names: []string{"S", "A", "B"}, acyclic: true}
	ambiguous := 0
	for range count {
		g := gen.grammar()
		if slices.ContainsFunc(g, func(r Rule) bool { return hasUnboundedRep(r.Expr) }) {
			continue // forests does not implement it
		}
		p := grammarOf(t, g...)
		for _, text := range texts {
			o := &oracle{g: g, text: text}
			want := []string{}
			for s := range o.forests(NT("S"), 0, len(text)) {
				want = append(want, s[1:])
			}
			slices.Sort(want)
			if len(want) > 500 || o.work > maxWork {
				continue
			}
			trees, _ := p.ParseAll(text)
			got := treeStrings(trees)
			if !slices.Equal(got, want) {
				t.Fatalf("ParseAll(%q): got %d parses, want %d\ngot  %s\nwant %s\ngrammar:\n%s", text,
					len(got), len(want), strings.Join(got, "\n     "), strings.Join(want, "\n     "), p)
			}
			for _, tree := range trees {
				if err := checkSpans(tree, text); err != nil {
					t.Fatalf("ParseAll(%q): %v\ngrammar:\n%s", text, err, p)
				}
			}
			if len(want) > 1 {
				ambiguous++
			}
		}
	}
	if ambiguous < 50 {
		t.Errorf("only %d ambiguous texts; the test is too weak", ambiguous)
	}
}

// TestDistinctParses looks at the first parses of recursive grammars, which
// may have infinitely many.
func TestDistinctParses(t *testing.T) {
	t.Parallel()
	const limit = 10
	gen := &grammarGen{Rand: rand.New(rand.NewPCG(5, 6)), names: []string{"S", "A"}}
	for range 100 {
		g := gen.grammar()
		p := grammarOf(t, g...)
		for _, text := range textsUpTo(3) {
			o := newOracle(g, text)
			seen := make(map[string]bool)
			for tree, err := range p.Parses(text) {
				if err != nil {
					break
				}
				s := tree.String()
				if seen[s] {
					t.Fatalf("Parses(%q): duplicate %s\ngrammar:\n%s", text, s, p)
				}
				if err := checkSpans(tree, text); err != nil {
					t.Fatalf("Parses(%q): %v\ngrammar:\n%s", text, err, p)
				}
				if !o.derives(tree) {
					t.Fatalf("Parses(%q): the grammar does not produce %s\ngrammar:\n%s", text, s, p)
				}
				if seen[s] = true; len(seen) == limit {
					break
				}
			}
		}
	}
}
