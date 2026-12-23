package insta

import "hash/maphash"

// A seq is an immutable sequence of tree items: strings and inodes. Partial
// results are built up as seqs during a parse. Concatenation takes constant
// time, and so does computing the hash, which depends only on the items and
// not on the order in which the pieces were joined. Without these properties
// long repetitions would take quadratic time.
//
// A nil *seq is the empty sequence.
type seq struct {
	n           int
	hash, pow   uint64
	left, right *seq   // both nil for a single item
	node        *inode // the item, if it is not text
	text        string
}

// An inode is the engine's internal form of a [Node].
type inode struct {
	tag        string
	kids       *seq
	start, end int
	hash       uint64
}

// hashBase is the odd multiplier of the polynomial sequence hash.
const hashBase = 0x9E3779B97F4A7C15

var hashSeed = maphash.MakeSeed()

func textSeq(s string) *seq {
	return &seq{n: 1, hash: maphash.String(hashSeed, s), pow: hashBase, text: s}
}

func nodeSeq(tag string, kids *seq, start, end int) *seq {
	h := maphash.Comparable(hashSeed, struct {
		tag  string
		n    int
		kids uint64
	}{tag, kids.len(), kids.sum()})
	nd := &inode{tag: tag, kids: kids, start: start, end: end, hash: h}
	return &seq{n: 1, hash: h, pow: hashBase, node: nd}
}

func (s *seq) len() int {
	if s == nil {
		return 0
	}
	return s.n
}

func (s *seq) sum() uint64 {
	if s == nil {
		return 0
	}
	return s.hash
}

func concat(a, b *seq) *seq {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	return &seq{n: a.n + b.n, hash: a.hash*b.pow + b.hash, pow: a.pow * b.pow, left: a, right: b}
}

// A seqIter visits the single items of a seq from left to right.
type seqIter struct{ stack []*seq }

func (s *seq) iter() seqIter {
	if s == nil {
		return seqIter{}
	}
	return seqIter{stack: []*seq{s}}
}

// next returns the next single-item seq, or nil at the end.
func (it *seqIter) next() *seq {
	if len(it.stack) == 0 {
		return nil
	}
	s := it.stack[len(it.stack)-1]
	it.stack = it.stack[:len(it.stack)-1]
	for s.left != nil {
		it.stack = append(it.stack, s.right)
		s = s.left
	}
	return s
}

// equal reports whether a and b contain the same items. Like the hash, it
// ignores the positions of nodes.
func (s *seq) equal(t *seq) bool {
	if s == t {
		return true
	}
	if s.len() != t.len() || s.sum() != t.sum() {
		return false
	}
	a, b := s.iter(), t.iter()
	for {
		x, y := a.next(), b.next()
		if x == nil {
			return true
		}
		if x == y {
			continue
		}
		if x.node == nil || y.node == nil {
			if x.node != y.node || x.text != y.text {
				return false
			}
			continue
		}
		if x.node != y.node &&
			(x.node.tag != y.node.tag || x.node.hash != y.node.hash || !x.node.kids.equal(y.node.kids)) {
			return false
		}
	}
}

// items converts s to the children of a Node.
func (s *seq) items(format OutputFormat) []any {
	if s == nil {
		return nil
	}
	out := make([]any, 0, s.n)
	it := s.iter()
	for x := it.next(); x != nil; x = it.next() {
		if x.node == nil {
			out = append(out, x.text)
		} else {
			out = append(out, x.node.export(format))
		}
	}
	return out
}

func (nd *inode) export(format OutputFormat) *Node {
	return &Node{
		Tag:      nd.tag,
		Children: nd.kids.items(format),
		Start:    Position{Offset: nd.start},
		End:      Position{Offset: nd.end},
		format:   format,
		spanned:  true,
	}
}
