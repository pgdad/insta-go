package main

import (
	"errors"
	"testing"

	insta "github.com/pgdad/insta-go"
)

func TestEvaluate(t *testing.T) {
	for text, want := range map[string]float64{
		"1":                 1,
		"1 + 2 * 3":         7,
		"1-2/(3-4)+5*6":     33,
		"10 - 3 - 2":        5,
		"2 ^ 3 ^ 2":         512,
		"-2 ^ 2":            -4,
		"2 ^ -1":            0.5,
		"--3":               3,
		" ( 1.5 + 2.25 )\n": 3.75,
	} {
		if got, err := evaluate(text); err != nil || got != want {
			t.Errorf("%q: got %v, %v, want %v", text, got, err, want)
		}
		if trees, _ := parser.ParseAll(text); len(trees) != 1 {
			t.Errorf("%q: %d parses", text, len(trees))
		}
	}
}

func TestErrors(t *testing.T) {
	var pe *insta.ParseError
	if _, err := evaluate("1 + * 2"); !errors.As(err, &pe) || pe.Pos.Column != 5 {
		t.Errorf("got %v, want a parse error at column 5", err)
	}
	var te *insta.TransformError
	if _, err := evaluate("1 + 2 / (3 - 3)"); !errors.Is(err, errDivision) || !errors.As(err, &te) || te.Tag != "div" {
		t.Errorf("got %v, want a division by zero", err)
	}
}
