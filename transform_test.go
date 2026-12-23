package insta_test

import (
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"testing"

	insta "github.com/pgdad/insta-go"
)

const arithmetic = `
	expr = add-sub
	<add-sub> = mul-div | add | sub
	add = add-sub <'+'> mul-div
	sub = add-sub <'-'> mul-div
	<mul-div> = term | mul | div
	mul = mul-div <'*'> term
	div = mul-div <'/'> term
	<term> = number | <'('> add-sub <')'>
	number = #'[0-9]+'`

const wordsAndNumbers = `
	sentence = token (<whitespace> token)*
	<token> = word | number
	whitespace = #'\s+'
	word = letter+
	number = digit+
	<letter> = #'[a-zA-Z]'
	<digit> = #'[0-9]'`

const (
	addition    = `plus = plus <'+'> plus | num; num = #'[0-9]'+`
	rightLinear = `S = 'a' S | eps`
)

func mustParse(t *testing.T, p *insta.Parser, text string, opts ...insta.ParseOption) *insta.Node {
	t.Helper()
	tree, err := p.Parse(text, opts...)
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

func sum(xs ...int) (int, error) {
	total := 0
	for _, x := range xs {
		total += x
	}
	return total, nil
}

func joinedInt(children []any) (any, error) {
	s, err := insta.Join(children)
	if err != nil {
		return nil, err
	}
	return strconv.Atoi(s.(string))
}

var arithmeticFuncs = map[string]insta.TransformFunc{
	"add":    insta.Func2(func(a, b int) (int, error) { return a + b, nil }),
	"sub":    insta.Func2(func(a, b int) (int, error) { return a - b, nil }),
	"mul":    insta.Func2(func(a, b int) (int, error) { return a * b, nil }),
	"div":    insta.Func2(divide),
	"number": insta.Func1(strconv.Atoi),
	"expr":   insta.Identity,
}

var errDivideByZero = errors.New("division by zero")

func divide(a, b int) (int, error) {
	if b == 0 {
		return 0, errDivideByZero
	}
	return a / b, nil
}

func TestTransformToValue(t *testing.T) {
	sums := map[string]insta.TransformFunc{"num": insta.Func1(strconv.Atoi), "plus": insta.FuncN(sum)}
	tests := []struct {
		grammar, text string
		opts          []insta.Option
		funcs         map[string]insta.TransformFunc
		want          any
	}{
		{arithmetic, "1-2/(3-4)+5*6", nil, arithmeticFuncs, 33},
		{addition, "1+2+3+4+5", nil, sums, 15},
		{addition, "1+2+3+4+5", []insta.Option{insta.WithOutputFormat(insta.Enlive)}, sums, 15},
	}
	for _, tt := range tests {
		tree := mustParse(t, insta.MustNew(tt.grammar, tt.opts...), tt.text)
		got, err := insta.Transform(tree, tt.funcs)
		if err != nil || got != tt.want {
			t.Errorf("%s: got %v, %v; want %v", tt.text, got, err, tt.want)
		}
	}
}

func TestTransformAllParses(t *testing.T) {
	funcs := map[string]insta.TransformFunc{"num": insta.Func1(strconv.Atoi), "plus": insta.FuncN(sum)}
	n := 0
	for tree, err := range insta.MustNew(addition).Parses("1+2+3+4+5") {
		if err != nil {
			t.Fatal(err)
		}
		n++
		if got, err := insta.Transform(tree, funcs); err != nil || got != 15 {
			t.Errorf("%v: got %v, %v", tree, got, err)
		}
	}
	if n != 14 {
		t.Errorf("got %d parses, want 14", n)
	}
}

func TestTransformToTree(t *testing.T) {
	funcs := map[string]insta.TransformFunc{"word": insta.Join, "number": joinedInt}
	tests := []struct {
		name    string
		grammar string
		opts    []insta.Option
		text    string
		funcs   map[string]insta.TransformFunc
		want    string
	}{
		{"hiccup", wordsAndNumbers, nil, "abc 123 def", funcs, `[:sentence "abc" 123 "def"]`},
		{"enlive", wordsAndNumbers, []insta.Option{insta.WithOutputFormat(insta.Enlive)}, "abc 123 def", funcs,
			`{:tag :sentence, :content ("abc" 123 "def")}`},
		{"rootless", `<S> = A B; A = 'a'; B = 'b'`, nil, "ab",
			map[string]insta.TransformFunc{"A": insta.Identity, "": insta.Join}, `("a" [:B "b"])`},
		{"no functions", `<S> = 'a'`, nil, "a", nil, `("a")`},
		{"nil function", `S = 'a'`, nil, "a", map[string]insta.TransformFunc{"S": nil}, `[:S "a"]`},
		{"no children", `S = 'a' S | eps`, nil, "a", nil, `[:S "a" [:S]]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tree := mustParse(t, insta.MustNew(tt.grammar, tt.opts...), tt.text)
			before := tree.String()
			got, err := insta.Transform(tree, tt.funcs)
			if err != nil {
				t.Fatal(err)
			}
			node := got.(*insta.Node)
			if node.String() != tt.want {
				t.Errorf("got %v, want %s", node, tt.want)
			}
			if node.Start != tree.Start || node.End != tree.End {
				t.Errorf("span changed from %v-%v to %v-%v", tree.Start, tree.End, node.Start, node.End)
			}
			if after := tree.String(); after != before {
				t.Errorf("input was modified: %s", after)
			}
		})
	}
}

func TestTransformNil(t *testing.T) {
	if got, err := insta.Transform(nil, nil); got != nil || err != nil {
		t.Errorf("nil tree: got %v, %v", got, err)
	}
	tree := insta.NewNode("S", (*insta.Node)(nil), nil)
	got, err := insta.Transform(tree, nil)
	if err != nil || !reflect.DeepEqual(got, tree) {
		t.Errorf("nil children: got %v, %v", got, err)
	}
	typedNil := func([]any) (any, error) { return (*insta.Node)(nil), nil }
	got, err = insta.Transform(tree, map[string]insta.TransformFunc{"S": typedNil})
	if n, ok := got.(*insta.Node); !ok || n != nil || err != nil {
		t.Errorf("nil result: got %v, %v", got, err)
	}
}

// The new nodes returned by functions get the span of the nodes they replace.
func TestTransformLocatesNewNodes(t *testing.T) {
	p := insta.MustNew(wordsAndNumbers, insta.WithOutputFormat(insta.Enlive))
	tree := mustParse(t, p, "abc 123 def")
	insta.AddLineColumn(tree, "abc 123 def")
	shared := insta.NewNode("W", "x")
	got, err := insta.Transform(tree, map[string]insta.TransformFunc{
		"word": func([]any) (any, error) { return shared, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	last := got.(*insta.Node).Children[2].(*insta.Node)
	if want := `{:tag :W, :content ("x")}`; last.String() != want {
		t.Errorf("got %v, want %s", last, want)
	}
	if start, end, ok := last.Span(); start != 8 || end != 11 || !ok {
		t.Errorf("got span %d, %d, %t", start, end, ok)
	}
	if last.Start.Column != 9 {
		t.Errorf("got column %d, want 9", last.Start.Column)
	}
	if _, _, ok := shared.Span(); ok {
		t.Error("the returned node was modified")
	}
}

func TestTransformKeepsSpanOfReturnedNodes(t *testing.T) {
	tree := mustParse(t, insta.MustNew(`S = <'('> A <')'>; A = 'a'`), "(a)")
	got, err := insta.Transform(tree, map[string]insta.TransformFunc{"S": insta.Identity})
	if err != nil {
		t.Fatal(err)
	}
	if start, end, ok := got.(*insta.Node).Span(); start != 1 || end != 2 || !ok {
		t.Errorf("got span %d, %d, %t", start, end, ok)
	}
}

func TestTransformError(t *testing.T) {
	const text = "1+4/0"
	tree := mustParse(t, insta.MustNew(arithmetic), text)
	_, err := insta.Transform(tree, arithmeticFuncs)
	if want := "transforming div at offset 2: division by zero"; err == nil || err.Error() != want {
		t.Errorf("got %v, want %s", err, want)
	}

	insta.AddLineColumnFrom(tree, text, 7, 1)
	got, err := insta.Transform(tree, arithmeticFuncs)
	if want := "transforming div at line 7, column 3: division by zero"; err == nil || err.Error() != want {
		t.Errorf("got %v, want %s", err, want)
	}
	if got != nil {
		t.Errorf("got result %v with error", got)
	}
	var te *insta.TransformError
	if !errors.As(err, &te) || te.Tag != "div" || te.Start != (insta.Position{Offset: 2, Line: 7, Column: 3}) {
		t.Errorf("got %#v", te)
	}
	if te.Err != errDivideByZero || !errors.Is(err, errDivideByZero) {
		t.Errorf("error is not wrapped exactly once: %#v", te)
	}
}

func TestAdapters(t *testing.T) {
	str := func(xs ...any) string { return fmt.Sprintf("%v", xs) }
	func1 := insta.Func1(func(a any) (string, error) { return str(a), nil })
	func2 := insta.Func2(func(a int, b fmt.Stringer) (string, error) { return str(a, b), nil })
	func3 := insta.Func3(func(a int, b string, c any) (string, error) { return str(a, b, c), nil })
	funcN := insta.FuncN(func(xs ...string) (int, error) { return len(xs), nil })
	pointer := insta.Func1(func(n *insta.Node) (string, error) { return n.Tag, nil })
	fail := errors.New("fail")

	tests := []struct {
		name     string
		f        insta.TransformFunc
		children []any
		want     any
		err      string
	}{
		{"Func1", func1, []any{1}, "[1]", ""},
		{"Func1 nil interface", func1, []any{nil}, "[<nil>]", ""},
		{"Func1 count", func1, nil, nil, "wrong number of children: got 0, want 1"},
		{"Func1 pointer", pointer, []any{insta.NewNode("A")}, "A", ""},
		{"Func1 nil pointer", pointer, []any{nil}, nil,
			"child 1 has the wrong type: got <nil>, want *insta.Node"},
		{"Func1 error", insta.Func1(func(int) (int, error) { return 5, fail }), []any{1}, nil, "fail"},
		{"Func2", func2, []any{1, nil}, "[1 <nil>]", ""},
		{"Func2 count", func2, []any{1}, nil, "wrong number of children: got 1, want 2"},
		{"Func2 types", func2, []any{"x", 2}, nil,
			"child 1 has the wrong type: got string, want int\n" +
				"child 2 has the wrong type: got int, want fmt.Stringer"},
		{"Func3", func3, []any{1, "b", 2.5}, "[1 b 2.5]", ""},
		{"Func3 count", func3, []any{1, "b", 3, 4}, nil, "wrong number of children: got 4, want 3"},
		{"Func3 type", func3, []any{1, 2, 3}, nil, "child 2 has the wrong type: got int, want string"},
		{"FuncN", funcN, []any{"a", "b"}, 2, ""},
		{"FuncN empty", funcN, nil, 0, ""},
		{"FuncN type", funcN, []any{"a", 'b'}, nil, "child 2 has the wrong type: got int32, want string"},
		{"Join", insta.Join, []any{"a", "", "bc"}, "abc", ""},
		{"Join empty", insta.Join, nil, "", ""},
		{"Join type", insta.Join, []any{"a", insta.NewNode("B")}, nil,
			"child 2 has the wrong type: got *insta.Node, want string"},
		{"Identity", insta.Identity, []any{7}, 7, ""},
		{"Identity count", insta.Identity, []any{7, 8}, nil, "wrong number of children: got 2, want 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.f(tt.children)
			msg := ""
			if err != nil {
				msg = err.Error()
			}
			if got != tt.want || msg != tt.err {
				t.Errorf("got %v, %q; want %v, %q", got, msg, tt.want, tt.err)
			}
		})
	}
}

const deep = 100_000

// deepTree has more than deep levels.
func deepTree(t *testing.T) (tree *insta.Node, text string) {
	t.Helper()
	text = strings.Repeat("a", deep)
	return mustParse(t, insta.MustNew(rightLinear), text), text
}

func TestTransformDeepTree(t *testing.T) {
	tree, _ := deepTree(t)
	depth := func(children []any) (any, error) {
		if len(children) == 0 {
			return 0, nil
		}
		return children[1].(int) + 1, nil
	}
	got, err := insta.Transform(tree, map[string]insta.TransformFunc{"S": depth})
	if err != nil || got != deep {
		t.Errorf("got %v, %v; want %d", got, err, deep)
	}
}

func ExampleTransform() {
	p := insta.MustNew(`
		sum    = expr
		<expr> = number | add
		add    = expr <'+'> number
		number = #'[0-9]+'`)
	tree, err := p.Parse("1+20+300")
	if err != nil {
		panic(err)
	}
	result, err := insta.Transform(tree, map[string]insta.TransformFunc{
		"sum":    insta.Identity,
		"number": insta.Func1(strconv.Atoi),
		"add":    insta.Func2(func(a, b int) (int, error) { return a + b, nil }),
	})
	fmt.Println(result, err)
	// Output: 321 <nil>
}
