package insta

import (
	"testing"
)

func TestNegationOrder(t *testing.T) {
	// A negative lookahead must wait until all alternatives of an ordered
	// choice were tried, no matter who asked for them first.
	for _, g := range []string{
		"S = !X 'a' | X 'c'; X = 'x' / 'a'",
		"S = X 'c' | !X 'a'; X = 'x' / 'a'",
		"S = !X 'a' | X 'c'; X = 'x' / 'y' / 'z' / 'a'",
		"S = !X 'a' | X 'c'; X = !Y 'a'; Y = 'x' / 'b'",
	} {
		wantParses(t, MustNew(g), "a", nil)
	}
	for _, g := range []string{
		"S = !X 'a' | X 'c'; X = !Y 'a' | Y 'c'; Y = 'x' / 'a'",
		"S = !X 'a' | X 'c'; X = !Y 'a' | Y 'c'; Y = !Z 'a' | Z 'c'; Z = 'x' / 'b'",
	} {
		wantParses(t, MustNew(g), "a", nil, `[:S "a"]`)
	}
}
