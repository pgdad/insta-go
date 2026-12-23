package insta

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// build joins items in a random order of association.
func build(rnd *rand.Rand, items []*seq) *seq {
	switch len(items) {
	case 0:
		return nil
	case 1:
		return items[0]
	}
	i := rnd.IntN(len(items) + 1) // one side may be empty
	if i == 0 || i == len(items) {
		i = 1
	}
	return concat(build(rnd, items[:i]), build(rnd, items[i:]))
}

func texts(s *seq) string { return (&Node{Children: s.items(Hiccup)}).String() }

// TestSeqAssociation corresponds to rand-incremental-vector-test of
// auto_flatten_seq_test.cljc: however a sequence was put together, it is the
// same as the plain list of its items.
func TestSeqAssociation(t *testing.T) {
	rnd := rand.New(rand.NewPCG(1, 1))
	for range 300 {
		var items, copies []*seq
		var want []string
		for range rnd.IntN(60) {
			s := string(rune('a' + rnd.IntN(3)))
			if rnd.IntN(4) == 0 {
				inner := []*seq{textSeq(s), textSeq("x"), textSeq(s)}
				start := rnd.IntN(10) // positions must not matter
				items = append(items, nodeSeq("N", build(rnd, inner), start, start+3))
				copies = append(copies, nodeSeq("N", build(rnd, inner), 0, 3))
				want = append(want, `[:N "`+s+`" "x" "`+s+`"]`)
				continue
			}
			items = append(items, textSeq(s))
			copies = append(copies, textSeq(s))
			want = append(want, `"`+s+`"`)
		}
		a, b := build(rnd, items), build(rnd, copies)
		if a.len() != len(items) {
			t.Fatalf("len = %d, want %d", a.len(), len(items))
		}
		if a.sum() != b.sum() {
			t.Fatalf("hash depends on association: %s", texts(a))
		}
		if !a.equal(b) || !b.equal(a) {
			t.Fatalf("not equal: %s and %s", texts(a), texts(b))
		}
		if got, want := texts(a), "("+strings.Join(want, " ")+")"; got != want {
			t.Fatalf("items: got %s, want %s", got, want)
		}
		// Any change must be noticed.
		if len(items) > 0 {
			changed := slices.Clone(copies)
			changed[rnd.IntN(len(changed))] = textSeq("other")
			if c := build(rnd, changed); a.equal(c) || a.sum() == c.sum() {
				t.Fatalf("equal: %s and %s", texts(a), texts(c))
			}
		}
	}
}

func TestSeqEqual(t *testing.T) {
	a, b := textSeq("a"), textSeq("b")
	node := func(tag string, kids *seq) *seq { return nodeSeq(tag, kids, 0, 0) }
	different := []*seq{
		nil, a, b, textSeq(""), textSeq("ab"), concat(a, b), concat(b, a), concat(a, a),
		concat(a, concat(a, a)), node("a", nil), node("b", nil), node("a", a), node("a", concat(a, b)),
		node("a", textSeq("")), node("a", node("a", nil)), concat(node("a", a), b), concat(a, node("a", b)),
	}
	for i, x := range different {
		for j, y := range different {
			if got := x.equal(y); got != (i == j) {
				t.Errorf("%s equal %s: got %t", texts(x), texts(y), got)
			}
		}
	}
	// Equality must not rely on the hash alone.
	fake := func(s *seq, like *seq) *seq {
		c := *s
		c.hash = like.hash
		return &c
	}
	if x, y := concat(a, b), concat(b, a); fake(x, y).equal(y) {
		t.Error("texts with a hash collision are equal")
	}
	n := node("a", b)
	if fake(a, n).equal(n) || n.equal(fake(a, n)) {
		t.Error("text and node with a hash collision are equal")
	}
	if m := node("b", b); fake(m, n).equal(n) {
		t.Error("nodes with a hash collision are equal")
	}
	if concat(nil, nil) != nil || concat(a, nil) != a || concat(nil, a) != a {
		t.Error("concat with the empty sequence is not the identity")
	}
}

func TestResultSet(t *testing.T) {
	// Go past the size where the set starts to use a map.
	var s resultSet
	for round := range 2 {
		for i := range 30 {
			for end := range 2 {
				r := result{textSeq(strings.Repeat("a", i)), end}
				if added := s.add(r); added != (round == 0) {
					t.Fatalf("round %d: add(%d, %d) = %t", round, i, end, added)
				}
			}
		}
	}
	if len(s.list) != 60 {
		t.Errorf("got %d results, want 60", len(s.list))
	}
	// Different results with the same hash must be kept apart.
	x, y := *textSeq("x"), *textSeq("y")
	y.hash = x.hash
	if !s.add(result{&x, 0}) || !s.add(result{&y, 0}) || s.add(result{&y, 0}) {
		t.Error("hash collision not handled")
	}
}
