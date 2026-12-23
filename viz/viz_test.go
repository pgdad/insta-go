package viz_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	insta "github.com/pgdad/insta-go"
	"github.com/pgdad/insta-go/viz"
)

func parse(t *testing.T, grammar, text string, opts ...insta.Option) *insta.Node {
	t.Helper()
	tree, err := insta.MustNew(grammar, opts...).Parse(text)
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

func dot(statements ...string) string {
	return "digraph {\n\tgraph [ordering=out];\n" + strings.Join(statements, "") + "}\n"
}

func TestDOT(t *testing.T) {
	tests := []struct {
		name string
		tree *insta.Node
		want string
	}{
		{"nil", nil, dot()},
		{"spans", parse(t, `S = A 'b'; A = 'a'`, "ab"), dot(
			"\tn0 [label=\"S\\n[0 2]\"];\n",
			"\tn1 [label=\"A\\n[0 1]\"];\n",
			"\tn2 [label=\"\\\"a\\\"\"];\n",
			"\tn1 -> n2;\n",
			"\tn0 -> n1;\n",
			"\tn3 [label=\"\\\"b\\\"\"];\n",
			"\tn0 -> n3;\n")},
		{"rootless", parse(t, `<S> = 'a'`, "a"), dot(
			"\tn0 [label=\"hidden-root-tag\"];\n",
			"\tn1 [label=\"\\\"a\\\"\"];\n",
			"\tn0 -> n1;\n")},
		{"empty rootless", parse(t, `<S> = eps`, ""), dot("\tn0 [label=\"hidden-root-tag\"];\n")},
		{"escapes", insta.NewNode(`a"b`, "\"\\\n&amp;"), dot(
			`	n0 [label="a\"b"];`+"\n",
			`	n1 [label="\"\\\"\\\\\\n&amp;amp;\""];`+"\n",
			"\tn0 -> n1;\n")},
		{"values", insta.NewNode("S", 42, nil, (*insta.Node)(nil)), dot(
			"\tn0 [label=\"S\"];\n",
			"\tn1 [label=\"42\"];\n", "\tn0 -> n1;\n",
			"\tn2 [label=\"<nil>\"];\n", "\tn0 -> n2;\n",
			"\tn3 [label=\"nil\"];\n", "\tn0 -> n3;\n")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := viz.DOT(tt.tree); got != tt.want {
				t.Errorf("got\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

func TestDOTDeepTree(t *testing.T) {
	const depth = 100_000
	tree := parse(t, `S = 'a' S | eps`, strings.Repeat("a", depth))
	if got := strings.Count(viz.DOT(tree), "->"); got != 2*depth {
		t.Errorf("got %d edges, want %d", got, 2*depth)
	}
}

type failingWriter struct{ err error }

func (w failingWriter) Write([]byte) (int, error) { return 0, w.err }

func TestWriteDOTError(t *testing.T) {
	want := errors.New("disk full")
	if err := viz.WriteDOT(failingWriter{want}, insta.NewNode("S")); !errors.Is(err, want) {
		t.Errorf("got %v, want %v", err, want)
	}
}

func needDot(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("dot"); err != nil {
		t.Skip("Graphviz is not installed")
	}
}

// The trees are those of upstream's viz_test.
func TestRender(t *testing.T) {
	needDot(t)
	const nodes = `: node*
		node: leaf | <'('> node (<'('> node <')'>)* node* <')'>
		leaf: #'a+'`
	for _, root := range []string{"tree", "<tree>"} {
		for _, format := range []insta.OutputFormat{insta.Hiccup, insta.Enlive} {
			for _, text := range []string{"((a)((a)))(a)", ""} {
				tree := parse(t, root+nodes, text, insta.WithOutputFormat(format))
				file := filepath.Join(t.TempDir(), "tree.svg")
				if err := viz.Render(t.Context(), tree, file); err != nil {
					t.Fatal(err)
				}
				svg, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				label := strings.Trim(root, "<>")
				if root != label {
					label = "hidden&#45;root&#45;tag"
				}
				for _, want := range []string{"<svg", ">" + label + "<"} {
					if !strings.Contains(string(svg), want) {
						t.Errorf("%s, %q: %q is missing in\n%s", root, text, want, svg)
					}
				}
			}
		}
	}
}

// Graphviz must show exactly the text of the tree.
func TestRenderEscapes(t *testing.T) {
	needDot(t)
	file := filepath.Join(t.TempDir(), "tree.svg")
	if err := viz.Render(t.Context(), insta.NewNode("S", `\N &lt; "é"`), file); err != nil {
		t.Fatal(err)
	}
	svg, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if want := `>&quot;\\N &amp;lt; \&quot;é\&quot;&quot;<`; !strings.Contains(string(svg), want) {
		t.Errorf("%q is missing in\n%s", want, svg)
	}
}

func TestRenderErrors(t *testing.T) {
	tree := insta.NewNode("S")
	file := filepath.Join(t.TempDir(), "tree.svg")

	t.Run("no extension", func(t *testing.T) {
		if err := viz.Render(t.Context(), tree, "tree"); err == nil || !strings.Contains(err.Error(), "extension") {
			t.Errorf("got %v", err)
		}
	})
	t.Run("unknown format", func(t *testing.T) {
		needDot(t)
		err := viz.Render(t.Context(), tree, file+".nonsense")
		if err == nil || !strings.Contains(err.Error(), `"nonsense" not recognized`) {
			t.Errorf("got %v", err)
		}
	})
	t.Run("canceled", func(t *testing.T) {
		needDot(t)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if err := viz.Render(ctx, tree, file); !errors.Is(err, context.Canceled) {
			t.Errorf("got %v", err)
		}
	})
	t.Run("unwritable", func(t *testing.T) {
		needDot(t)
		err := viz.Render(t.Context(), tree, filepath.Join(t.TempDir(), "missing", "tree.svg"))
		if !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("got %v", err)
		}
	})
	t.Run("no Graphviz", func(t *testing.T) {
		t.Setenv("PATH", "")
		err := viz.Render(t.Context(), tree, file)
		if !errors.Is(err, exec.ErrNotFound) || !strings.Contains(err.Error(), "Graphviz") {
			t.Errorf("got %v", err)
		}
	})
}
