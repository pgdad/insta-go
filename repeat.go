package insta

import "io"

// This file implements [OptimizeMemory]. If the start rule is a repetition,
// optionally after a header, then each repetition can be parsed separately,
// and the memos for it discarded as soon as the next one is known to match.

// repetition says how to parse a text piece by piece.
type repetition struct {
	start  *pnode // body of the start rule
	header *pnode // or nil
	item   *pnode
}

// repetitionOf analyzes the body of a start rule. It returns nil if the
// strategy is not applicable.
func repetitionOf(body *pnode) *repetition {
	if body.hide {
		return nil
	}
	switch body.op {
	case opStar, opPlus:
		return &repetition{start: body, item: body.kids[0]}
	case opCat:
		last := len(body.kids) - 1
		rep := body.kids[last]
		if rep.op != opStar && rep.op != opPlus || rep.hide || rep.kids[0].hide {
			return nil
		}
		header := body.kids[0]
		if last > 1 {
			header = &pnode{op: opCat, kids: body.kids[:last], expr: &Expr{op: opCat, kids: body.expr.kids[:last]}}
		}
		return &repetition{start: body, header: header, item: rep.kids[0]}
	}
	return nil
}

// maxAlternatives limits how many parses of the header, or of one item, are
// considered. If they are more ambiguous than that, perhaps even infinitely so,
// trying them all would take longer than the ordinary method.
const maxAlternatives = 100

// parse parses text. It fails for some texts that do match the grammar, namely
// when finding the parse takes more than one item of lookahead, so if ok is
// false the caller has to fall back to the ordinary method.
func (rep *repetition) parse(text string, trace io.Writer) (res *seq, ok bool) {
	begin := func(expr *pnode, index int) *parse {
		p := newParse(text, -1, trace)
		p.start(expr, index, false)
		return p
	}

	var sofar *seq
	index := 0
	if rep.header != nil {
		found := false
		p := begin(rep.header, 0)
		n := 0
		for r, ok := p.next(); ok; r, ok = p.next() {
			if n++; n > maxAlternatives {
				return nil, false
			}
			if !found || r.end >= index {
				found, sofar, index = true, r.val, r.end
			}
		}
		if !found {
			return nil, false
		}
	}

	items := begin(rep.item, index)
	r, ok := items.next()
	for n := 1; ok && n <= maxAlternatives; n++ {
		if r.end == index {
			return nil, false
		}
		if r.end == len(text) {
			sofar = concat(sofar, r.val)
			if rep.start.red == reduceTag {
				sofar = nodeSeq(rep.start.tag, sofar, 0, len(text))
			}
			return sofar, true
		}
		// Accept this item if another one can follow.
		following := begin(rep.item, r.end)
		if first, more := following.next(); more {
			sofar = concat(sofar, r.val)
			index = r.end
			items, r, n = following, first, 0
			continue
		}
		r, ok = items.next()
	}
	return nil, false
}
