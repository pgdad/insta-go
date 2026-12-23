package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDraw(t *testing.T) {
	var b strings.Builder
	if err := draw(&b, "1+2*3", ""); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"digraph", "sum", "product", "number"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("%s is missing in\n%s", want, b.String())
		}
	}
	if err := draw(&b, "1+", ""); err == nil {
		t.Error("no error for a malformed expression")
	}
}

func TestRender(t *testing.T) {
	if _, err := exec.LookPath("dot"); err != nil {
		t.Skip("Graphviz is not installed")
	}
	file := filepath.Join(t.TempDir(), "tree.svg")
	if err := draw(nil, "1+2*3", file); err != nil {
		t.Fatal(err)
	}
	svg, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(svg), "<svg") {
		t.Errorf("not an SVG file: %.100s", svg)
	}
}
