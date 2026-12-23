package insta_test

import (
	"testing"

	insta "github.com/pgdad/insta-go"
)

func TestParse(t *testing.T) {
	p := insta.MustNew(`
		S  = AB*
		AB = A B
		A  = 'a'+
		B  = 'b'+`)
	tree, err := p.Parse("aaabbab")
	if err != nil {
		t.Fatal(err)
	}
	const want = `[:S [:AB [:A "a" "a" "a"] [:B "b" "b"]] [:AB [:A "a"] [:B "b"]]]`
	if got := tree.String(); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
