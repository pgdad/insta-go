package insta

import (
	"slices"
	"testing"
)

func TestNode(t *testing.T) {
	tree := Must(coreParser(t, "as-and-bs").Parse("aabab"))
	if got := tree.Text(); got != "aabab" {
		t.Errorf("Text() = %q", got)
	}
	tags := func(seq func(func(*Node) bool)) (tags []string) {
		for n := range seq {
			tags = append(tags, n.Tag)
		}
		return tags
	}
	if got, want := tags(tree.Nodes()), []string{"AB", "AB"}; !slices.Equal(got, want) {
		t.Errorf("Nodes: got %q, want %q", got, want)
	}
	if got, want := tags(tree.All()), []string{"S", "AB", "A", "B", "AB", "A", "B"}; !slices.Equal(got, want) {
		t.Errorf("All: got %q, want %q", got, want)
	}
	// Leaving the iteration at any point must work.
	for stop := 1; stop <= 7; stop++ {
		n := 0
		for range tree.All() {
			if n++; n == stop {
				break
			}
		}
		if n != stop {
			t.Errorf("All: %d nodes before break, want %d", n, stop)
		}
	}
	for range tree.Nodes() {
		break
	}
	if a := tree.Child("AB").Child("A"); a.String() != `[:A "a" "a"]` {
		t.Errorf("Child: got %s", a)
	}
	if c := tree.Child("A"); c != nil {
		t.Errorf("Child looks below the direct children: got %s", c)
	}
}

func TestNewNode(t *testing.T) {
	n := NewNode("x", "a", NewNode("y"), 5, nil)
	if _, _, ok := n.Span(); ok {
		t.Error("a new node has a span")
	}
	if got := n.Text(); got != "a" {
		t.Errorf("Text() = %q, want a", got)
	}
	for _, tt := range []struct {
		n    *Node
		f    OutputFormat
		want string
	}{
		{n, Hiccup, `[:x "a" [:y] 5 <nil>]`},
		{n, Enlive, `{:tag :x, :content ("a" {:tag :y, :content nil} 5 <nil>)}`},
		{NewNode(""), Hiccup, `()`},
		{NewNode("", "a", "b"), Enlive, `("a" "b")`},
		{NewNode("a/b", "\"\\\n\t\r\f\bé"), Hiccup, `[:a/b "\"\\\n\t\r\f\bé"]`},
		{nil, Hiccup, "nil"},
		{nil, Enlive, "nil"},
		{NewNode("a", (*Node)(nil)), Hiccup, "[:a nil]"},
	} {
		if got := tt.n.Format(tt.f); got != tt.want {
			t.Errorf("got %s, want %s", got, tt.want)
		}
	}
	if got := (*Node)(nil).String(); got != "nil" {
		t.Errorf("nil node: got %q", got)
	}
}

func TestNodeEqual(t *testing.T) {
	ab := func() *Node { return NewNode("S", "a", NewNode("B", "b")) }
	parsed := Must(MustNew("S = 'a' B; B = 'b'", WithOutputFormat(Enlive)).Parse("ab"))
	for _, tt := range []struct {
		a, b *Node
		want bool
	}{
		{ab(), ab(), true},
		{ab(), parsed, true}, // positions and format do not matter
		{ab(), NewNode("T", "a", NewNode("B", "b")), false},
		{ab(), NewNode("S", "a"), false},
		{ab(), NewNode("S", "a", NewNode("B", "c")), false},
		{ab(), NewNode("S", "a", "B"), false},
		{NewNode("S", "a", "B"), ab(), false},
		{NewNode("S", 1), NewNode("S", 1), true},
		{NewNode("S", 1), NewNode("S", "1"), false},
		{ab(), nil, false},
		{nil, ab(), false},
		{nil, nil, true},
	} {
		if got := tt.a.Equal(tt.b); got != tt.want {
			t.Errorf("%s equal %s: got %t, want %t", tt.a, tt.b, got, tt.want)
		}
	}
}
