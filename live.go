package insta

import "slices"

// This file finds out which postponed messages can still lead to new parses.
//
// By the time the first parse has been found, it is known where each expression
// can end, because the first result for each end is never postponed. So a
// postponed result can only be useful if an earlier one with the same end became
// part of a parse of the whole text. To see whether that is so, follow the
// listeners up to the top level.

// dropDeadEnds removes the postponed messages that cannot lead to new parses.
// There may be an infinite supply of them, but not of useful ones, unless there
// are infinitely many parses.
func (p *parse) dropDeadEnds() {
	lv := liveness{p: p, live: make(map[liveState]bool), visited: make(map[liveState]int)}
	p.nextStack = slices.DeleteFunc(p.nextStack, func(t task) bool {
		if lv.listener(t.to, t.res.end) {
			lv.search++
			return false
		}
		return true
	})
}

// A liveState is a stage in parsing m.expr.
type liveState struct {
	m    *memo
	step int // number of parts or repetitions seen, or complete
	end  int // position reached
}

const complete = -1

type liveness struct {
	p    *parse
	live map[liveState]bool // states known to lead to the top

	// visited maps states to the search that last saw them. After a search
	// without success, none of the states it visited leads to the top.
	// There is no need to visit them again, so its number is reused.
	visited map[liveState]int
	search  int
}

// check reports whether s leads to the top, using follow to find out.
func (lv *liveness) check(s liveState, follow func() bool) bool {
	if lv.live[s] {
		return true
	}
	if n, ok := lv.visited[s]; ok && n == lv.search {
		return false
	}
	lv.visited[s] = lv.search
	if follow() {
		lv.live[s] = true
		return true
	}
	return false
}

// listener reports whether a further result for l that ends at end is useful.
func (lv *liveness) listener(l *listener, end int) bool {
	switch l.kind {
	case listenTop:
		return true
	case listenNode:
		return lv.done(l.target, end)
	case listenCat:
		return lv.cat(l.target, l.next, end)
	case listenPlus:
		return end != l.prev && lv.plus(l.target, end)
	case listenRep:
		return lv.rep(l.target, l.count+1, end)
	}
	return false // lookahead does not care for more than one result
}

// done reports whether a further result for m that ends at end is useful.
func (lv *liveness) done(m *memo, end int) bool {
	if m.expr.hide {
		return false // it would be the same as the first one
	}
	return lv.check(liveState{m, complete, end}, func() bool {
		useful := func(l *listener) bool { return lv.listener(l, end) }
		return slices.ContainsFunc(m.listeners, useful) ||
			end == len(lv.p.text) && slices.ContainsFunc(m.fullListeners, useful)
	})
}

// after reports whether next holds for the end of any result of e at index.
func (lv *liveness) after(e *pnode, index int, next func(end int) bool) bool {
	m := lv.p.memos[memoKey{index, e}]
	if m == nil {
		return false
	}
	ok := func(r result) bool { return next(r.end) }
	return slices.ContainsFunc(m.fullResults.list, ok) || slices.ContainsFunc(m.results.list, ok)
}

func (lv *liveness) cat(m *memo, next, end int) bool {
	kids := m.expr.kids
	if next == len(kids) {
		return lv.done(m, end)
	}
	return lv.check(liveState{m, next, end}, func() bool {
		return lv.after(kids[next], end, func(end int) bool { return lv.cat(m, next+1, end) })
	})
}

func (lv *liveness) plus(m *memo, end int) bool {
	return lv.check(liveState{m, 1, end}, func() bool {
		return lv.done(m, end) || lv.after(m.expr.kids[0], end, func(to int) bool {
			return to != end && lv.plus(m, to)
		})
	})
}

func (lv *liveness) rep(m *memo, count, end int) bool {
	min, max := m.expr.min, m.expr.max
	if max == Unbounded && count > min {
		count = min // no longer matters
	}
	return lv.check(liveState{m, count, end}, func() bool {
		if count >= min && lv.done(m, end) {
			return true
		}
		return (max == Unbounded || count < max) && lv.after(m.expr.kids[0], end, func(to int) bool {
			return lv.rep(m, count+1, to)
		})
	})
}
