package main

import (
	"strings"
	"testing"
)

func TestList(t *testing.T) {
	const (
		// The man has the telescope.
		onNoun = "verb \"saw\"\n      noun-phrase\n        noun-phrase\n"
		// I have the telescope.
		onVerb = "predicate\n      predicate\n"
	)
	for sentence, want := range map[string]int{
		"I saw you":                          1,
		"I saw the man with the telescope":   2,
		"I saw a man in the park with a dog": 5,
	} {
		var b strings.Builder
		if err := list(&b, sentence); err != nil {
			t.Error(err)
			continue
		}
		if got := strings.Count(b.String(), "Parse "); got != want {
			t.Errorf("%s: got %d parses, want %d", sentence, got, want)
		}
		if want == 2 && (strings.Count(b.String(), onNoun) != 1 || strings.Count(b.String(), onVerb) != 1) {
			t.Errorf("missing a reading in\n%s", b.String())
		}
	}
	if err := list(new(strings.Builder), "you saw saw"); err == nil {
		t.Error("no error for a malformed sentence")
	}
}
