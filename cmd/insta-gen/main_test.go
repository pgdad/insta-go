package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	insta "github.com/pgdad/insta-go"
)

var update = flag.Bool("update", false, "rewrite the golden files")

func TestGolden(t *testing.T) {
	t.Setenv("GOPACKAGE", "calc")
	golden := filepath.Join("testdata", "expr.golden")
	args := []string{"-grammar", "testdata/expr.ebnf", "-var", "exprParser",
		"-output", "enlive", "-start", "sum", "-whitespace", "standard"}

	var stdout, stderr bytes.Buffer
	if status := run(args, &stdout, &stderr); status != 0 {
		t.Fatalf("exit status %d: %s", status, &stderr)
	}
	if *update {
		if err := os.WriteFile(golden, stdout.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(stdout.Bytes(), want) {
		t.Errorf("output differs from %s; run go test -update if that is intended. Got:\n%s", golden, &stdout)
	}
}

// A roundTrip is a grammar whose generated parser must equal the one that
// insta.New builds with the given options.
type roundTrip struct {
	file    string   // name of the grammar file
	grammar string   // its content
	args    []string // flags for insta-gen
	options string   // source of the equivalent options
	inputs  []string
}

func TestRoundTrip(t *testing.T) {
	expr, err := os.ReadFile("testdata/expr.ebnf")
	if err != nil {
		t.Fatal(err)
	}
	checkRoundTrips(t, []roundTrip{
		{
			file: "plain.ebnf", grammar: string(expr),
			inputs: []string{"1+2*x-3", "f[1;2]!!~", "let", "", "1+"},
		}, {
			file: "options.txt", grammar: string(expr),
			args:    []string{"-format=ebnf", "-output=enlive", "-start=sum", "-whitespace=standard"},
			options: `insta.WithOutputFormat(insta.Enlive), insta.WithStart("sum"), insta.WithAutoWhitespace(insta.StandardWhitespace())`,
			inputs:  []string{" 1 + 2 * x\n- 3 ", "1 +", "1,+ 2"},
		}, {
			file: "comma.ebnf", grammar: `S = 'a'+`,
			args:    []string{"-whitespace=comma"},
			options: `insta.WithAutoWhitespace(insta.CommaWhitespace())`,
			inputs:  []string{"a, a,,a ", "b"},
		}, {
			file: "ci.ebnf", grammar: `S = 'aB'+`,
			args:    []string{"-string-ci"},
			options: `insta.WithStringCI(true)`,
			inputs:  []string{"abABAb", "ac"},
		}, {
			file: "names.ebnf", grammar: `my.ns/S = a/b*  a/b = 'x'`,
			args:    []string{"-namespaced"},
			options: `insta.WithNamespacedRules()`,
			inputs:  []string{"xx"},
		}, {
			file: "redefined.ebnf", grammar: `S = A  A = 'a'  S = A A`,
			inputs: []string{"aa", "a"},
		}, {
			file: "text.ebnf", grammar: "S = '\\'\"\\\\\\n`' | \"\xff\" | '😀' | '\\uD83D\\uDE01' | #'[\\u00e0-\\u00ff😀]\\'\"' | #'\t%d'",
			inputs: []string{"'\"\\\n`", "\xff", "😀", "😁", "é'\"", "\t%d"},
		},
	})
}

func TestRoundTripABNF(t *testing.T) {
	const grammar = "greeting = \"hello\" SP name\r\nname = 1*3ALPHA [%x21-2F] / %d49.50\r\n"
	if _, err := insta.ParseABNF(grammar); err != nil && err.Error() == "not implemented" {
		t.Skip("insta.ParseABNF is not implemented yet")
	}
	inputs := []string{"Hello Bob!", "hello 12", "hello "}
	checkRoundTrips(t, []roundTrip{
		{
			file: "default.abnf", grammar: grammar,
			options: `insta.WithInputFormat(insta.ABNF)`,
			inputs:  inputs,
		}, {
			file: "options.txt", grammar: grammar,
			args:    []string{"-format=abnf", "-string-ci=false", "-uppercase-rules", "-start=NAME"},
			options: `insta.WithInputFormat(insta.ABNF), insta.WithStringCI(false), insta.WithUppercaseRules(), insta.WithStart("NAME")`,
			inputs:  append(inputs, "Bob", "12"),
		},
	})
}

// checkRoundTrips generates code for all of tests, and runs a program that
// compares the parsers with those that insta.New returns.
func checkRoundTrips(t *testing.T, tests []roundTrip) {
	t.Helper()
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", fmt.Sprintf(`module example.com/roundtrip

go 1.27

require github.com/pgdad/insta-go v0.0.0

replace github.com/pgdad/insta-go => %q
`, repo))

	var calls strings.Builder
	for i, tt := range tests {
		write(tt.file, tt.grammar)
		name := fmt.Sprintf("parser%d", i)
		args := append([]string{
			"-grammar", filepath.Join(dir, tt.file),
			"-package", "main",
			"-var", name,
			"-out", filepath.Join(dir, name+".go"),
		}, tt.args...)
		var stdout, stderr bytes.Buffer
		if status := run(args, &stdout, &stderr); status != 0 {
			t.Fatalf("%s: exit status %d: %s", tt.file, status, &stderr)
		}
		if stdout.Len() > 0 {
			t.Errorf("%s: unexpected output: %s", tt.file, &stdout)
		}
		fmt.Fprintf(&calls, "\tcheck(%q, %s, insta.MustNew(%q, %s), %#v)\n",
			tt.file, name, tt.grammar, tt.options, tt.inputs)
	}
	write("main.go", `package main

import (
	"fmt"
	"os"
	"reflect"

	insta "github.com/pgdad/insta-go"
)

func main() {
`+calls.String()+`}

func check(name string, got, want *insta.Parser, inputs []string) {
	same := func(what string, got, want any) {
		if !reflect.DeepEqual(got, want) {
			fmt.Printf("%s: %s:\ngot  %#v\nwant %#v\n", name, what, got, want)
			os.Exit(1)
		}
	}
	same("start rule", got.StartRule(), want.StartRule())
	same("grammar", got.Grammar(), want.Grammar())
	for _, in := range inputs {
		gotTree, gotErr := got.Parse(in)
		wantTree, wantErr := want.Parse(in)
		same(in, fmt.Sprint(gotTree, gotErr), fmt.Sprint(wantTree, wantErr))
	}
}
`)

	cmd := exec.Command("go", "run", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOPROXY=off", "GOWORK=off", "GOTOOLCHAIN=local")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("go run: %v\n%s", err, out)
	}
}

func TestErrors(t *testing.T) {
	const valid = `S = 'a'`
	tests := []struct {
		name    string
		grammar string
		args    []string
		status  int
		want    string // part of the message; $G is the grammar file
	}{
		{"syntax", "S = 'a'\nT = (é 'b'\n", nil, 1, "$G:3:1: syntax error: expected "},
		{"empty", "", nil, 1, "$G:1:1: syntax error: expected "},
		{"regexp", `S = #'a('`, nil, 1, "$G: invalid grammar: rule S: regexp #\"a(\": "},
		{"escape", `S = '\q'`, nil, 1, "$G: invalid grammar: rule S: unsupported escape"},
		{"undefined rule", `S = T`, nil, 1, "$G: invalid grammar: rule S: T occurs"},
		{"start rule", valid, []string{"-start=X"}, 1, "$G: invalid grammar: start rule: unknown rule: X"},
		{"namespaced", `a/b = 'a'`, nil, 1, "$G:1:2: "},
		{"no file", valid, []string{"-grammar=missing.ebnf"}, 1, "insta-gen: open missing.ebnf: "},

		{"no grammar", valid, []string{"-grammar="}, 2, "-grammar is required"},
		{"no var", valid, []string{"-var="}, 2, "-var is required"},
		{"bad var", valid, []string{"-var=a-b"}, 2, `cannot declare a variable named "a-b"`},
		{"keyword var", valid, []string{"-var=func"}, 2, `cannot declare a variable named "func"`},
		{"blank var", valid, []string{"-var=_"}, 2, `cannot declare a variable named "_"`},
		{"clashing var", valid, []string{"-var=insta"}, 2, `cannot declare a variable named "insta"`},
		{"main var", valid, []string{"-var=main", "-package=main"}, 2, `cannot declare a variable named "main"`},
		{"no package", valid, []string{"-package="}, 2, "-package is required"},
		{"bad package", valid, []string{"-package=a.b"}, 2, `invalid package name "a.b"`},
		{"bad format", valid, []string{"-format=bnf"}, 2, `"bnf" is neither ebnf nor abnf`},
		{"bad output", valid, []string{"-output=xml"}, 2, `"xml" is neither hiccup nor enlive`},
		{"bad whitespace", valid, []string{"-whitespace=tab"}, 2, `"tab" is neither standard nor comma`},
		{"bad string-ci", valid, []string{"-string-ci=maybe"}, 2, `invalid boolean value "maybe"`},
		{"unknown flag", valid, []string{"-x"}, 2, "flag provided but not defined: -x"},
		{"argument", valid, []string{"x.ebnf"}, 2, `unexpected argument "x.ebnf"`},
		{"help", valid, []string{"-h"}, 0, "Usage of insta-gen"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			grammar, out := filepath.Join(dir, "g.ebnf"), filepath.Join(dir, "out.go")
			for name, content := range map[string]string{grammar: tt.grammar, out: "old"} {
				if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			args := append([]string{"-grammar", grammar, "-var=p", "-package=p", "-out", out}, tt.args...)
			var stdout, stderr bytes.Buffer
			if status := run(args, &stdout, &stderr); status != tt.status {
				t.Errorf("exit status %d, want %d", status, tt.status)
			}
			want := strings.ReplaceAll(tt.want, "$G", grammar)
			if !strings.Contains(stderr.String(), want) {
				t.Errorf("message %q does not contain %q", &stderr, want)
			}
			if stdout.Len() > 0 {
				t.Errorf("unexpected output: %s", &stdout)
			}
			if b, err := os.ReadFile(out); err != nil || string(b) != "old" {
				t.Errorf("output file was changed to %q, %v", b, err)
			}
			checkFiles(t, dir, 2)
		})
	}
}

func TestWriteError(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.go")
	// A directory cannot be replaced by a file.
	if err := os.Mkdir(out, 0o755); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	args := []string{"-grammar=testdata/expr.ebnf", "-var=p", "-package=p", "-out", out}
	if status := run(args, &stdout, &stderr); status != 1 {
		t.Errorf("exit status %d, want 1", status)
	}
	if !strings.HasPrefix(stderr.String(), "insta-gen: ") {
		t.Errorf("message: %s", &stderr)
	}
	checkFiles(t, dir, 1)
}

// checkFiles checks that dir has n entries, and thus no temporary files.
func checkFiles(t *testing.T, dir string, n int) {
	t.Helper()
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != n {
		t.Errorf("files left behind: %v", files)
	}
}
