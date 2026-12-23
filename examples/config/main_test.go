package main

import (
	"os"
	"reflect"
	"testing"
)

func TestParse(t *testing.T) {
	text, err := os.ReadFile("server.conf")
	if err != nil {
		t.Fatal(err)
	}
	got, err := parse("server.conf", string(text))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"name":            "demo",
		"verbose":         true,
		"server.port":     8080,
		"server.hosts":    []any{"localhost", "example.org"},
		"limits.requests": 100,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
	if trees, _ := parser.ParseAll(string(text)); len(trees) != 1 {
		t.Errorf("the grammar is ambiguous: %d parses", len(trees))
	}
}

func TestErrors(t *testing.T) {
	for _, test := range []struct{ text, want string }{
		{"a = 1\n[server]\nport = = 2 # oops\n",
			"x.conf:3:8: expected \"[\" or a number or a string or true or false\n\tport = = 2 # oops"},
		{"a = 1\n\n  a = 2", "x.conf:3:3: a is already set in line 1"},
		{"a = 99999999999999999999\nb = [\"\\z\"]",
			"x.conf:1:5: number out of range\nx.conf:2:6: invalid escape sequence in string"},
	} {
		if _, err := parse("x.conf", test.text); err == nil || err.Error() != test.want {
			t.Errorf("%q:\ngot  %v\nwant %s", test.text, err, test.want)
		}
	}
}
