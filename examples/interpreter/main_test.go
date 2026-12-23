package main

import (
	"errors"
	"os"
	"strings"
	"testing"

	insta "github.com/pgdad/insta-go"
)

func TestRun(t *testing.T) {
	primes, err := os.ReadFile("primes.tiny")
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ src, want string }{
		{string(primes), "2 3 5 7 11 13 17 19 23 29"},
		{"print 1 + 2 * 3 - 4 / 2", "5"},
		{"print 10 - 3 - 2 print (1 < 2) == 1", "5 1"},
		{"iffy = 1 printer = 2 print iffy + printer", "3"},
		{"if 0 { print 1 } else { print 2 } // done", "2"},
	} {
		var b strings.Builder
		if err := run(&b, test.src); err != nil {
			t.Errorf("%s: %v", test.src, err)
		} else if got := strings.Join(strings.Fields(b.String()), " "); got != test.want {
			t.Errorf("%s: got %s, want %s", test.src, got, test.want)
		}
	}
}

func TestErrors(t *testing.T) {
	for _, test := range []struct{ src, want string }{
		{"x = 1\n\nprint y", "line 3: undefined variable y"},
		{"x = 0\nprint 1 / x", "line 2: division by zero"},
	} {
		if err := run(new(strings.Builder), test.src); err == nil || err.Error() != test.want {
			t.Errorf("%q: got %v, want %s", test.src, err, test.want)
		}
	}
	var pe *insta.ParseError
	if err := run(new(strings.Builder), "if = 1"); !errors.As(err, &pe) {
		t.Errorf("a keyword was accepted as a variable: %v", err)
	}
}

func TestUnambiguous(t *testing.T) {
	src, err := os.ReadFile("primes.tiny")
	if err != nil {
		t.Fatal(err)
	}
	trees, err := parser.ParseAll(string(src))
	if err != nil || len(trees) != 1 {
		t.Errorf("got %d parses, error %v", len(trees), err)
	}
}
