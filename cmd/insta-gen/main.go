// Insta-gen turns a grammar file into a Go file that declares a parser for it.
//
// The grammar is checked when the code is generated, so that mistakes surface
// at build time, and programs do not have to parse the grammar notation when
// they start. Apart from that the generated parser behaves exactly like the
// result of [insta.New] with the corresponding options.
//
// Insta-gen is meant to be run by go generate:
//
//	//go:generate go run github.com/pgdad/insta-go/cmd/insta-gen -grammar expr.ebnf -var exprParser -out expr_parser.go
//
// This writes a file expr_parser.go that contains, in outline,
//
//	var exprParser = insta.Must(insta.NewFromGrammar(insta.Grammar{...}))
//
// The flags are:
//
//	-grammar file
//		The grammar to read. Required.
//	-var name
//		The name of the variable to declare. Required.
//	-out file
//		The file to write. The default is standard output. The file is
//		replaced only if the grammar is valid.
//	-package name
//		The package of the generated file. The default is $GOPACKAGE,
//		which go generate sets.
//	-format ebnf|abnf
//		The notation of the grammar. The default is abnf if the name of
//		the grammar file ends in .abnf, and ebnf otherwise.
//	-output hiccup|enlive
//		The format in which trees are printed. The default is hiccup.
//	-start rule
//		The start rule. The default is the first rule.
//	-string-ci[=false]
//		Whether string literals match without regard to case. The default
//		is false for EBNF and true for ABNF.
//	-namespaced
//		Allow namespaced rule names such as expr/number in EBNF.
//	-uppercase-rules
//		Convert rule names in ABNF to upper case.
//	-whitespace standard|comma
//		Allow whitespace, or whitespace and commas, between tokens.
//
// Syntax errors in the grammar are reported as file:line:column: message. The
// exit status is 1 if no code could be generated, and 2 if the command line is
// wrong.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"go/format"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	insta "github.com/pgdad/insta-go"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run executes the command and returns its exit status.
func run(args []string, stdout, stderr io.Writer) int {
	c, err := parseFlags(args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		return 2 // parseFlags has reported it
	}
	src, err := c.generate()
	if err == nil {
		err = c.write(src, stdout)
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

// config is the parsed command line.
type config struct {
	grammar string
	varName string
	out     string
	pkg     string

	// options are the options for reading the grammar.
	options []insta.Option
	// runtime holds the source of the options that the generated code needs.
	// The effect of all others is already visible in the grammar.
	runtime []string
}

// parseFlags interprets the command line. It reports errors to stderr.
func parseFlags(args []string, stderr io.Writer) (*config, error) {
	c := new(config)
	fs := flag.NewFlagSet("insta-gen", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&c.grammar, "grammar", "", "grammar `file` to read (required)")
	fs.StringVar(&c.varName, "var", "", "`name` of the variable to declare (required)")
	fs.StringVar(&c.out, "out", "", "`file` to write (default standard output)")
	fs.StringVar(&c.pkg, "package", os.Getenv("GOPACKAGE"), "package `name` of the generated file (default $GOPACKAGE)")
	input := fs.String("format", "", "grammar `notation`, ebnf or abnf (default from the file name)")
	output := fs.String("output", "hiccup", "tree `format`, hiccup or enlive")
	start := fs.String("start", "", "start `rule` (default the first rule)")
	namespaced := fs.Bool("namespaced", false, "allow namespaced rule names in EBNF")
	upper := fs.Bool("uppercase-rules", false, "convert rule names in ABNF to upper case")
	whitespace := fs.String("whitespace", "", "`kind` of whitespace to allow between tokens, standard or comma")
	fs.BoolFunc("string-ci", "match string literals without regard to case (default only in ABNF)", func(s string) error {
		ci, err := strconv.ParseBool(s)
		c.options = append(c.options, insta.WithStringCI(ci))
		return err
	})
	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	fail := func(format string, args ...any) (*config, error) {
		err := fmt.Errorf(format, args...)
		_, _ = fmt.Fprintf(stderr, "insta-gen: %v\n", err)
		fs.Usage()
		return nil, err
	}

	switch {
	case fs.NArg() > 0:
		return fail("unexpected argument %q", fs.Arg(0))
	case c.grammar == "":
		return fail("-grammar is required")
	case c.varName == "":
		return fail("-var is required")
	case !canDeclare(c.varName, c.pkg):
		return fail("-var: cannot declare a variable named %q", c.varName)
	case c.pkg == "":
		return fail("-package is required if $GOPACKAGE is not set")
	case !token.IsIdentifier(c.pkg) || c.pkg == "_":
		return fail("-package: invalid package name %q", c.pkg)
	}

	if *input == "" && strings.EqualFold(filepath.Ext(c.grammar), ".abnf") {
		*input = "abnf"
	}
	switch *input {
	case "", "ebnf":
	case "abnf":
		c.options = append(c.options, insta.WithInputFormat(insta.ABNF))
	default:
		return fail("-format: %q is neither ebnf nor abnf", *input)
	}
	switch *output {
	case "hiccup":
	case "enlive":
		c.runtime = append(c.runtime, "insta.WithOutputFormat(insta.Enlive)")
	default:
		return fail("-output: %q is neither hiccup nor enlive", *output)
	}
	switch *whitespace {
	case "":
	case "standard":
		c.runtime = append(c.runtime, "insta.WithAutoWhitespace(insta.StandardWhitespace())")
	case "comma":
		c.runtime = append(c.runtime, "insta.WithAutoWhitespace(insta.CommaWhitespace())")
	default:
		return fail("-whitespace: %q is neither standard nor comma", *whitespace)
	}
	if *namespaced {
		c.options = append(c.options, insta.WithNamespacedRules())
	}
	if *upper {
		c.options = append(c.options, insta.WithUppercaseRules())
	}
	c.options = append(c.options, insta.WithStart(*start))
	return c, nil
}

// canDeclare reports whether a file of package pkg that imports insta can
// declare a usable variable called name.
func canDeclare(name, pkg string) bool {
	switch name {
	case "_", "init", "insta":
		return false
	case "main":
		return pkg != "main"
	}
	return token.IsIdentifier(name)
}

// generate returns the source of the generated file.
func (c *config) generate() ([]byte, error) {
	text, err := os.ReadFile(c.grammar)
	if err != nil {
		return nil, fmt.Errorf("insta-gen: %w", err)
	}
	// Building a parser validates all of the grammar. It is built without
	// the whitespace option, which would change its rules.
	p, err := insta.New(string(text), c.options...)
	if err != nil {
		return nil, c.locate(err)
	}
	rules := p.Grammar()
	runtime := c.runtime
	if start := p.StartRule(); start != rules[0].Name {
		runtime = append([]string{fmt.Sprintf("insta.WithStart(%q)", start)}, runtime...)
	}

	var b bytes.Buffer
	fmt.Fprintf(&b, `// Code generated by insta-gen; DO NOT EDIT.

package %s

import insta "github.com/pgdad/insta-go"

// %s is a parser for the grammar in %q.
var %[2]s = insta.Must(insta.NewFromGrammar(insta.Grammar{
`, c.pkg, c.varName, filepath.Base(c.grammar))
	for _, r := range rules {
		fmt.Fprintf(&b, "{Name: %q, Expr: %#v},\n", r.Name, r.Expr)
	}
	b.WriteString("}")
	for _, o := range runtime {
		b.WriteString(", " + o)
	}
	b.WriteString("))\n")
	src, err := format.Source(b.Bytes())
	if err != nil {
		return nil, fmt.Errorf("insta-gen: generated invalid code: %w", err)
	}
	return src, nil
}

// locate adds the name of the grammar file to err, and for a syntax error also
// the position, in the form that editors and other tools understand.
func (c *config) locate(err error) error {
	syntax, ok := errors.AsType[*insta.ParseError](err)
	if !ok {
		return fmt.Errorf("%s: %w", c.grammar, err)
	}
	var expected []string
	for _, x := range syntax.Expected {
		expected = append(expected, x.String())
	}
	return fmt.Errorf("%s:%d:%d: syntax error: expected %s",
		c.grammar, syntax.Pos.Line, syntax.Pos.Column, strings.Join(expected, " or "))
}

// write writes src to the output file, or to stdout if there is none.
func (c *config) write(src []byte, stdout io.Writer) error {
	var err error
	if c.out == "" {
		_, err = stdout.Write(src)
	} else {
		err = writeFile(c.out, src)
	}
	if err != nil {
		return fmt.Errorf("insta-gen: %w", err)
	}
	return nil
}

// writeFile replaces the named file atomically: it either gets all of data or
// stays as it was.
func writeFile(name string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(name), ".insta-gen-*")
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	err = errors.Join(err, f.Chmod(0o644), f.Close())
	if err == nil {
		err = os.Rename(f.Name(), name)
	}
	if err != nil {
		return errors.Join(err, os.Remove(f.Name()))
	}
	return nil
}
