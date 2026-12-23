package insta

import (
	"container/heap"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// This file is the parsing engine, a GLL (generalized LL) parser in the style
// of "parsing with memoized continuations".
//
// For each pair of a text position and an expression there is one memo entry.
// It collects the results of parsing that expression at that position, and
// the listeners (continuations) that want to know about them. An expression
// is thus parsed at most once per position no matter how many listeners there
// are, which is what makes left recursion and ambiguity harmless.
//
// Each request exists in a plain and in a full version. A full request is
// only interested in results that extend to the end of the text, which allows
// some dead ends to be skipped and gives better error messages.
//
// All work is broken into tasks on an explicit stack, so that the parse can be
// suspended whenever a result for the whole text has been found.

// A result is one way for an expression to match: what it contributes to the
// tree, and where the match ends.
type result struct {
	val *seq
	end int
}

type memoKey struct {
	index int
	expr  *pnode
}

// A memo collects the results of an expression at one position, and those
// waiting for them.
type memo struct {
	memoKey
	listeners     []*listener // want all results
	fullListeners []*listener // want results that reach the end of text
	results       resultSet   // results that do not reach the end of text
	fullResults   resultSet   // results that do

	// repeated is used if expr is a repetition. For plain and for full
	// requests, it has the content and end of every sequence of items from
	// which the repetition was continued. Different paths can lead to the
	// same state if content is hidden, for example with whitespace that can
	// be split in several ways. Following all of them would take
	// exponential time.
	repeated *[2]resultSet
}

// repeatedFrom records that the repetition m continues after the items in r. It
// returns false if that is not new.
func (m *memo) repeatedFrom(r result, full bool) bool {
	if m.repeated == nil {
		m.repeated = new([2]resultSet)
	}
	if full {
		return m.repeated[1].add(r)
	}
	return m.repeated[0].add(r)
}

// A resultSet is a set that remembers insertion order.
type resultSet struct {
	list   []result
	byHash map[uint64][]int32 // indexes into list; nil while list is short
}

func (s *resultSet) add(r result) bool {
	const threshold = 8
	key := r.val.sum() ^ uint64(r.end)*hashBase
	if s.byHash == nil {
		for _, old := range s.list {
			if old.end == r.end && old.val.equal(r.val) {
				return false
			}
		}
	} else {
		for _, i := range s.byHash[key] {
			if old := s.list[i]; old.end == r.end && old.val.equal(r.val) {
				return false
			}
		}
		s.byHash[key] = append(s.byHash[key], int32(len(s.list)))
	}
	s.list = append(s.list, r)
	if s.byHash == nil && len(s.list) > threshold {
		s.byHash = make(map[uint64][]int32, 2*threshold)
		for i, old := range s.list {
			k := old.val.sum() ^ uint64(old.end)*hashBase
			s.byHash[k] = append(s.byHash[k], int32(i))
		}
	}
	return true
}

type listenerKind uint8

const (
	listenTop  listenerKind = iota // report a parse of the whole text
	listenNode                     // pass the result on to target
	listenLook                     // positive lookahead satisfied
	listenNeg                      // negative lookahead violated
	listenCat                      // continue with the next part of a sequence
	listenPlus                     // continue a repetition
	listenRep                      // continue a counted repetition
)

// A listener is a continuation: what to do with a result.
type listener struct {
	kind   listenerKind
	full   bool // listenCat, listenPlus, listenRep: continue with full requests
	fired  bool // listenNeg: failure was already reported
	target *memo

	sofar *seq // content matched before
	next  int  // listenCat: index of the part after the awaited one
	prev  int  // listenPlus, listenRep: start of the awaited repetition
	count int  // listenRep: number of repetitions before the awaited one
	min   int  // listenRep

	msgs msgCounts
}

// msgCounts counts the messages sent to a listener by end position. Nearly
// always there is only one position, so only further ones need a map.
type msgCounts struct {
	end, n int
	more   map[int]int
}

// inc increments the count for end and returns its old value.
func (c *msgCounts) inc(end int) int {
	if c.n == 0 {
		c.end = end
	}
	if c.end == end {
		c.n++
		return c.n - 1
	}
	if c.more == nil {
		c.more = make(map[int]int)
	}
	c.more[end]++
	return c.more[end] - 1
}

// A task is either a message to a listener or, if to is nil, the start of
// parsing memo.expr.
type task struct {
	to   *listener
	res  result
	memo *memo
	full bool
}

// A fallback is something to do once the results of memo are exhausted, that
// is, when there is no more work which could add to them.
type fallback struct {
	memo   *memo
	target *memo
	// For ordered choice, the request to make. If alt is nil, this is a
	// negative lookahead, and target succeeds if memo has no results.
	alt      *pnode
	listener *listener
	full     bool
}

type parse struct {
	text  string
	trace io.Writer

	// failAt is the position where total parsing should put the failure
	// node, or -1.
	failAt int

	stack     []task
	nextStack []task
	// generation limits how many results per position a listener receives
	// before the first parse is found. The surplus goes to nextStack.
	generation int
	fallbacks  map[int][]fallback
	fallbackAt intHeap // keys of fallbacks

	memos     map[memoKey]*memo
	success   result
	succeeded bool
	found     bool // a success was reported in this generation

	furthest int // position of the furthest failure
	reasons  map[reason]struct{}
	order    []reason // keys of reasons in order of discovery
}

// A reason says what was expected at a position.
type reason struct {
	kind ExpectKind
	expr *pnode
	full bool
}

func newParse(text string, failAt int, trace io.Writer) *parse {
	return &parse{
		text:      text,
		trace:     trace,
		failAt:    failAt,
		fallbacks: make(map[int][]fallback),
		memos:     make(map[memoKey]*memo),
		reasons:   make(map[reason]struct{}),
	}
}

// start requests a parse of expr at index.
func (p *parse) start(expr *pnode, index int, full bool) {
	p.request(index, expr, &listener{kind: listenTop}, full)
}

// next returns the next result that reached the top-level listener. It does
// only as much work as is needed to find it.
func (p *parse) next() (result, bool) {
	p.succeeded = false
	for {
		if p.succeeded {
			p.found = true
			p.logf("Successful parse.\n")
			return p.success, true
		}
		if n := len(p.stack); n > 0 {
			t := p.stack[n-1]
			p.stack[n-1] = task{}
			p.stack = p.stack[:n-1]
			if t.to != nil {
				p.receive(t.to, t.res)
			} else {
				p.begin(t.memo, t.full)
			}
			continue
		}
		if len(p.fallbackAt) > 0 {
			p.runFallback()
			continue
		}
		if !p.found {
			// Without a success in the first generation there is none
			// at all. Later ones may bring up only parses known
			// already, but there may be others still to come.
			if p.generation > 0 {
				p.dropDeadEnds()
			}
			if p.generation == 0 || len(p.nextStack) == 0 {
				return result{}, false
			}
		}
		p.found = false
		p.stack, p.nextStack = p.nextStack, p.stack
		p.generation++
	}
}

// runFallback runs the most recent fallback at the rightmost position that
// does not have to wait for another one.
func (p *parse) runFallback() {
	at := p.fallbackAt[0]
	list := p.fallbacks[at]
	i := readyFallback(list)
	f := list[i]
	if len(list) == 1 {
		delete(p.fallbacks, at)
		heap.Pop(&p.fallbackAt)
	} else {
		p.fallbacks[at] = slices.Delete(list, i, i+1)
	}
	if p.trace != nil {
		p.logf("Exhausted results for %s\n", p.describe(f.memo))
	}
	switch {
	case f.alt != nil:
		p.request(f.target.index, f.alt, f.listener, f.full)
	case !f.memo.hasResult():
		p.succeed(f.target, nil, f.target.index)
	}
}

// readyFallback returns the index of the last element of list that can run. A
// negative lookahead cannot as long as there is another fallback that might
// still make its operand match. If they all wait for each other, the grammar is
// paradoxical, and it is as good as any to run the last one.
//
// All elements of list are for the same position, and there is no other work
// left at this position or further to the right.
func readyFallback(list []fallback) int {
	for i, f := range slices.Backward(list) {
		if f.alt != nil {
			return i
		}
		seen := map[*memo]bool{f.target: true}
		if !slices.ContainsFunc(list, func(g fallback) bool {
			return g.target != f.target && g.target.mayAffect(f.target, seen)
		}) {
			return i
		}
	}
	return len(list) - 1
}

// mayAffect reports whether a result for m could reach target, a memo for the
// same position, by way of the present listeners. Memos in seen are known not
// to lead to target, and further ones are added.
func (m *memo) mayAffect(target *memo, seen map[*memo]bool) bool {
	if seen[m] {
		return false
	}
	seen[m] = true
	reaches := func(l *listener) bool {
		// Whatever starts further to the left cannot influence target.
		return l.target == target ||
			l.target != nil && l.target.index == m.index && l.target.mayAffect(target, seen)
	}
	return slices.ContainsFunc(m.listeners, reaches) || slices.ContainsFunc(m.fullListeners, reaches)
}

func (p *parse) addFallback(f fallback) {
	at := f.memo.index
	if len(p.fallbacks[at]) == 0 {
		heap.Push(&p.fallbackAt, at)
	}
	p.fallbacks[at] = append(p.fallbacks[at], f)
}

func (p *parse) memo(index int, expr *pnode) *memo {
	key := memoKey{index, expr}
	m := p.memos[key]
	if m == nil {
		m = &memo{memoKey: key}
		p.memos[key] = m
	}
	return m
}

func (m *memo) hasResult() bool {
	return len(m.results.list) > 0 || len(m.fullResults.list) > 0
}

// request subscribes l to the results of expr at index, and starts parsing
// expr there unless that has been done before.
func (p *parse) request(index int, expr *pnode, l *listener, full bool) {
	m := p.memo(index, expr)
	started := len(m.listeners) > 0
	if full {
		started = started || len(m.fullListeners) > 0
		m.fullListeners = append(m.fullListeners, l)
	} else {
		m.listeners = append(m.listeners, l)
		for _, r := range m.results.list {
			p.send(l, r)
		}
	}
	for _, r := range m.fullResults.list {
		p.send(l, r)
	}
	if !started {
		p.stack = append(p.stack, task{memo: m, full: full})
	}
}

func (p *parse) send(l *listener, r result) {
	t := task{to: l, res: r}
	if l.msgs.inc(r.end) > p.generation {
		p.nextStack = append(p.nextStack, t)
	} else {
		p.stack = append(p.stack, t)
	}
}

// succeed records a result for m and tells the listeners about it, unless the
// same result is already known.
func (p *parse) succeed(m *memo, val *seq, end int) {
	if p.trace != nil {
		p.logf("Result for %s => %s\n", p.describe(m), (&Node{Children: val.items(Hiccup)}).String())
	}
	if m.expr.hide {
		val = nil
	}
	if m.expr.red == reduceTag {
		val = nodeSeq(m.expr.tag, val, m.index, end)
	}
	r := result{val, end}
	if end < len(p.text) {
		if m.results.add(r) {
			for _, l := range m.listeners {
				p.send(l, r)
			}
		}
		return
	}
	if m.fullResults.add(r) {
		for _, l := range m.listeners {
			p.send(l, r)
		}
		for _, l := range m.fullListeners {
			p.send(l, r)
		}
	}
}

// fail records that m has no result because of an expectation that was not
// met at m.index.
func (p *parse) fail(m *memo, kind ExpectKind, expr *pnode, full bool) {
	if p.trace != nil {
		p.logf("No result for %s\n", p.describe(m))
	}
	if m.index > p.furthest {
		p.furthest = m.index
		clear(p.reasons)
		p.order = p.order[:0]
	}
	if m.index == p.furthest {
		why := reason{kind, expr, full}
		if _, ok := p.reasons[why]; !ok {
			p.reasons[why] = struct{}{}
			p.order = append(p.order, why)
		}
	}
	if m.index == p.failAt {
		// Total parsing: pretend that anything that fails at this
		// position matches the whole rest of the text.
		p.succeed(m, nodeSeq(FailureTag, textSeq(p.text[m.index:]), m.index, len(p.text)), len(p.text))
	}
}

// receive runs the continuation l with result r.
func (p *parse) receive(l *listener, r result) {
	switch l.kind {
	case listenTop:
		p.success, p.succeeded = r, true

	case listenNode:
		p.succeed(l.target, r.val, r.end)

	case listenLook:
		p.succeed(l.target, nil, l.target.index)

	case listenNeg:
		if !l.fired {
			l.fired = true
			p.fail(l.target, ExpectNot, l.target.expr.kids[0], false)
		}

	case listenCat:
		kids := l.target.expr.kids
		sofar := concat(l.sofar, r.val)
		if l.next == len(kids) {
			p.succeed(l.target, sofar, r.end)
			return
		}
		p.request(r.end, kids[l.next], &listener{
			kind: listenCat, full: l.full, target: l.target, sofar: sofar, next: l.next + 1,
		}, l.full && l.next == len(kids)-1)

	case listenPlus:
		if r.end == l.prev {
			// An empty repetition would go on forever. It only
			// counts if there is nothing else.
			if l.sofar == nil {
				p.succeed(l.target, nil, r.end)
			}
			return
		}
		sofar := concat(l.sofar, r.val)
		if !l.target.repeatedFrom(result{sofar, r.end}, l.full) {
			return
		}
		if !l.full || r.end < len(p.text) {
			p.request(r.end, l.target.expr.kids[0], &listener{
				kind: listenPlus, full: l.full, target: l.target, sofar: sofar, prev: r.end,
			}, false)
		}
		if !l.full || r.end == len(p.text) {
			p.succeed(l.target, sofar, r.end)
		}

	case listenRep:
		max := l.target.expr.max
		sofar := concat(l.sofar, r.val)
		count := l.count + 1
		if count >= l.min && (max == Unbounded || count <= max) && (!l.full || r.end == len(p.text)) {
			p.succeed(l.target, sofar, r.end)
		}
		if max == Unbounded && r.end == l.prev && count >= l.min {
			return // as for listenPlus
		}
		if max == Unbounded || count < max {
			p.request(r.end, l.target.expr.kids[0], &listener{
				kind: listenRep, full: l.full, target: l.target, sofar: sofar, prev: r.end,
				count: count, min: l.min,
			}, false)
		}
	}
}

// begin starts parsing m.expr at m.index.
func (p *parse) begin(m *memo, full bool) {
	if p.trace != nil {
		what := "parse"
		if full {
			what = "full parse"
		}
		p.logf("Initiating %s: %s\n", what, p.describe(m))
	}
	e, index := m.expr, m.index
	switch e.op {
	case opEpsilon:
		if full && index < len(p.text) {
			p.fail(m, ExpectEOF, nil, false)
		} else {
			p.succeed(m, nil, index)
		}

	case opString, opStringCI, opChar, opRegexp, opMatch:
		n, ok := e.match(p.text[index:])
		if !ok || full && index+n < len(p.text) {
			p.fail(m, terminalKinds[e.op], e, full)
			return
		}
		text := p.text[index : index+n]
		if e.op == opStringCI {
			text = e.text
		}
		p.succeed(m, textSeq(text), index+n)

	case opNT:
		p.request(index, e.target, &listener{kind: listenNode, target: m}, full)

	case opAlt:
		for _, k := range e.kids {
			p.request(index, k, &listener{kind: listenNode, target: m}, full)
		}

	case opOrd:
		l := &listener{kind: listenNode, target: m}
		p.request(index, e.kids[0], l, full)
		p.addFallback(fallback{
			memo: p.memo(index, e.kids[0]), target: m, alt: e.kids[1], listener: l, full: full,
		})

	case opCat:
		p.request(index, e.kids[0], &listener{kind: listenCat, full: full, target: m, next: 1}, false)

	case opOpt:
		p.request(index, e.kids[0], &listener{kind: listenNode, target: m}, full)
		if full && index < len(p.text) {
			p.fail(m, ExpectEOF, nil, false)
		} else {
			p.succeed(m, nil, index)
		}

	case opPlus:
		p.request(index, e.kids[0], &listener{kind: listenPlus, full: full, target: m, prev: index}, false)

	case opStar:
		if full && index == len(p.text) {
			p.succeed(m, nil, index)
			return
		}
		p.request(index, e.kids[0], &listener{kind: listenPlus, full: full, target: m, prev: index}, false)
		if !full {
			p.succeed(m, nil, index)
		}

	case opRep:
		min := e.min
		if min == 0 {
			if !full || index == len(p.text) {
				p.succeed(m, nil, index)
			}
			if e.max == 0 {
				if full && index < len(p.text) {
					p.fail(m, ExpectEOF, nil, false)
				}
				return
			}
			min = 1
		}
		p.request(index, e.kids[0], &listener{kind: listenRep, full: full, target: m, prev: index, min: min}, false)

	case opLook:
		if full && index < len(p.text) {
			p.fail(m, ExpectEOF, nil, false)
			return
		}
		p.request(index, e.kids[0], &listener{kind: listenLook, target: m}, false)

	case opNeg:
		inner := p.memo(index, e.kids[0])
		if inner.hasResult() {
			p.fail(m, ExpectNot, e.kids[0], false)
			return
		}
		p.request(index, e.kids[0], &listener{kind: listenNeg, target: m}, false)
		p.addFallback(fallback{memo: inner, target: m})
	}
}

var terminalKinds = map[op]ExpectKind{
	opString:   ExpectString,
	opStringCI: ExpectString,
	opChar:     ExpectChar,
	opRegexp:   ExpectRegexp,
	opMatch:    ExpectToken,
}

// match matches the terminal n at the start of s.
func (n *pnode) match(s string) (length int, ok bool) {
	switch n.op {
	case opString:
		return len(n.text), strings.HasPrefix(s, n.text)
	case opStringCI:
		return matchFold(s, n.text)
	case opChar:
		r, size := utf8.DecodeRuneInString(s)
		if size == 0 || r == utf8.RuneError && size == 1 {
			return 0, false
		}
		return size, n.lo <= r && r <= n.hi
	default:
		length, ok = n.matcher.MatchPrefix(s)
		if ok && (length < 0 || length > len(s)) {
			panic(fmt.Sprintf("insta: Matcher for %s returned length %d for a string of length %d", n.expr, length, len(s)))
		}
		return length, ok
	}
}

// matchFold matches want at the start of s under simple case folding. The
// matched text may differ in length from want.
func matchFold(s, want string) (int, bool) {
	n := 0
	for _, w := range want {
		r, size := utf8.DecodeRuneInString(s[n:])
		if size == 0 || r != w && !equalFold(r, w) {
			return 0, false
		}
		n += size
	}
	return n, true
}

func equalFold(a, b rune) bool {
	for r := unicode.SimpleFold(a); r != a; r = unicode.SimpleFold(r) {
		if r == b {
			return true
		}
	}
	return false
}

func (p *parse) logf(format string, args ...any) {
	if p.trace != nil {
		_, _ = fmt.Fprintf(p.trace, format, args...) // a failing trace must not fail the parse
	}
}

// describe formats a memo's expression and position for the trace.
func (p *parse) describe(m *memo) string {
	const lookahead = 10
	rest := p.text[m.index:]
	n := 0
	for i := range rest {
		if n == lookahead {
			rest = rest[:i] + "..."
			break
		}
		n++
	}
	return fmt.Sprintf("%s at index %d (%s)", m.expr.expr, m.index, rest)
}

// intHeap is a max-heap.
type intHeap []int

func (h intHeap) Len() int           { return len(h) }
func (h intHeap) Less(i, j int) bool { return h[i] > h[j] }
func (h intHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *intHeap) Push(x any)        { *h = append(*h, x.(int)) }
func (h *intHeap) Pop() any {
	old := *h
	x := old[len(old)-1]
	*h = old[:len(old)-1]
	return x
}
