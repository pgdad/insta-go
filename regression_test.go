package insta_test

import (
	"testing"

	insta "github.com/pgdad/insta-go"
)

// The cases in this file were found by comparison with the original
// instaparse; see TestDifferential.

func TestEqualRegexpsInSequence(t *testing.T) {
	p := insta.MustNew(`S = #'b*' #'b*'`)
	tree, err := p.Parse("ab", insta.Total())
	const wantErr = `parse error at line 1, column 1: expected #"b*" (followed by end-of-string)`
	if err == nil || err.Error() != wantErr {
		t.Errorf("got error  %v\nwant error %s", err, wantErr)
	}
	const want = `[:S "" [:instaparse/failure "ab"]]`
	if got := tree.String(); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestPrintLookaheadOperand(t *testing.T) {
	for _, grammar := range []string{
		`S = (&"a")*`,
		`S = (!"a")+`,
		`S = (!"a")?`,
		`S = &(!"a")`,
		`S = !(!"a" "b")`,
		`S = &"a"+ !"b" <!"c">`,
	} {
		p := insta.MustNew(grammar)
		if got := p.String(); got != grammar {
			t.Errorf("got  %s\nwant %s", got, grammar)
		}
	}
}
