package main

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestParse(t *testing.T) {
	for _, text := range []string{
		`null`,
		` {} `,
		`[]`,
		`[[], {"a": []}]`,
		`{"a": [1, -2.5e3, 0], "b": {"c": null, "": true}, "d" : false}`,
		`"plain"`,
		`""`,
		`"\"\\\/\b\f\n\r\t"`,
		`"\u00e9 é \ud83d\ude00 😀 \ud83d"`,
		"[\n\t1 ,\r\n 2 ]\n",
	} {
		var want any
		if err := json.Unmarshal([]byte(text), &want); err != nil {
			t.Fatal(err)
		}
		if got, err := parse(text); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %#v, %v, want %#v", text, got, err, want)
		}
		if trees, _ := parser.ParseAll(text); len(trees) != 1 {
			t.Errorf("%s: %d parses", text, len(trees))
		}
	}
}

func TestInvalid(t *testing.T) {
	for _, text := range []string{
		``, `[1,]`, `{"a"}`, `01`, `1.`, `"a`, "\"\t\"", `"\x"`, `"\u12"`, `nul`, `[1] 2`,
	} {
		if json.Valid([]byte(text)) {
			t.Fatalf("%s is valid", text)
		}
		if v, err := parse(text); err == nil {
			t.Errorf("%s: got %v, want an error", text, v)
		}
	}
}
