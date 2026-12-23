package insta_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"
	"strconv"
	"testing"

	insta "github.com/pgdad/insta-go"
)

// TestExprGoString checks the generated source, and that evaluating it yields
// the original expression.
func TestExprGoString(t *testing.T) {
	a, b, c := insta.NT("a"), insta.String("b"), insta.Regexp("c+")
	tests := []struct {
		expr *insta.Expr
		want string
	}{
		{nil, `nil`},
		{insta.Epsilon(), `insta.Epsilon()`},
		{insta.String(""), `insta.Epsilon()`},
		{insta.String("x"), `insta.String("x")`},
		{insta.String("a\"b\\c\n\t\x00`"), "insta.String(\"a\\\"b\\\\c\\n\\t\\x00`\")"},
		{insta.String("é世"), `insta.String("é世")`},
		{insta.String("😀\U0010ffff"), `insta.String("😀\U0010ffff")`},
		{insta.String("\xff\xc3x"), `insta.String("\xff\xc3x")`},
		{insta.String("\xed\xa0\x80"), `insta.String("\xed\xa0\x80")`}, // surrogate half
		{insta.String("\ufffd\ufeff\u2028"), "insta.String(\"\ufffd\\ufeff\\u2028\")"},
		{insta.StringCI("Ab\xfe😀"), `insta.StringCI("Ab\xfe😀")`},
		{insta.Char('a'), `insta.Char(0x61)`},
		{insta.Char(0), `insta.Char(0x0)`},
		{insta.CharRange('a', 0x10ffff), `insta.CharRange(0x61, 0x10ffff)`},
		{insta.Regexp(`\d+"[^\\]`), `insta.Regexp("\\d+\"[^\\\\]")`},
		{insta.Regexp("[\xff😀]\n"), `insta.Regexp("[\xff😀]\n")`},
		{insta.NT("expr/số"), `insta.NT("expr/số")`},
		{insta.Cat(a, b, c), `insta.Cat(insta.NT("a"), insta.String("b"), insta.Regexp("c+"))`},
		{insta.Cat(a, insta.Cat(b, c)), `insta.Cat(insta.NT("a"), insta.Cat(insta.String("b"), insta.Regexp("c+")))`},
		{insta.Cat(a, nil), `insta.Cat(insta.NT("a"), nil)`},
		{insta.Alt(a, insta.Epsilon(), b), `insta.Alt(insta.NT("a"), insta.Epsilon(), insta.String("b"))`},
		{insta.Ord(a, b), `insta.Ord(insta.NT("a"), insta.String("b"))`},
		{insta.Ord(a, b, c), `insta.Ord(insta.NT("a"), insta.Ord(insta.String("b"), insta.Regexp("c+")))`},
		{insta.Ord(insta.Epsilon(), a), `insta.Ord(insta.Epsilon(), insta.NT("a"))`},
		{insta.Ord(a, insta.Epsilon()), `insta.Ord(insta.NT("a"), insta.Epsilon())`},
		{insta.Opt(a), `insta.Opt(insta.NT("a"))`},
		{insta.Plus(a), `insta.Plus(insta.NT("a"))`},
		{insta.Star(a), `insta.Star(insta.NT("a"))`},
		{insta.Rep(2, 5, a), `insta.Rep(2, 5, insta.NT("a"))`},
		{insta.Rep(2, insta.Unbounded, a), `insta.Rep(2, -1, insta.NT("a"))`},
		{insta.Look(a), `insta.Look(insta.NT("a"))`},
		{insta.Neg(insta.Epsilon()), `insta.Neg(insta.Epsilon())`},
		{insta.Hide(a), `insta.Hide(insta.NT("a"))`},
		{insta.Hide(insta.Epsilon()), `insta.Hide(insta.Epsilon())`},
		{insta.HideTag(a), `insta.HideTag(insta.NT("a"))`},
		{insta.Hide(insta.HideTag(a)), `insta.HideTag(insta.Hide(insta.NT("a")))`},
		{insta.Cat(insta.Hide(a), insta.Star(insta.Hide(b))),
			`insta.Cat(insta.Hide(insta.NT("a")), insta.Star(insta.Hide(insta.String("b"))))`},
	}
	for _, tt := range tests {
		got := fmt.Sprintf("%#v", tt.expr)
		if got != tt.want {
			t.Errorf("got  %s\nwant %s", got, tt.want)
		}
		if e := evalExpr(t, got); !reflect.DeepEqual(e, tt.expr) {
			t.Errorf("%s evaluates to %#v", got, e)
		}
	}
}

// TestExprGoStringMatch checks that code that cannot be right does not compile.
func TestExprGoStringMatch(t *testing.T) {
	m := insta.Match("tok", insta.MatcherFunc(func(string) (int, bool) { return 0, true }))
	src := insta.Cat(insta.NT("a"), m).GoString()
	if _, err := parser.ParseExpr(src); err == nil {
		t.Errorf("%s is valid Go", src)
	}
}

// evalExpr evaluates Go source made of calls to insta's combinators.
func evalExpr(t *testing.T, src string) *insta.Expr {
	t.Helper()
	x, err := parser.ParseExpr(src)
	if err != nil {
		t.Fatalf("%s: %v", src, err)
	}
	return evalCall(t, x)
}

func evalCall(t *testing.T, x ast.Expr) *insta.Expr {
	t.Helper()
	call, ok := x.(*ast.CallExpr)
	if !ok {
		if id, ok := x.(*ast.Ident); ok && id.Name == "nil" {
			return nil
		}
		t.Fatalf("unexpected %T", x)
	}
	str := func() string {
		s, err := strconv.Unquote(call.Args[0].(*ast.BasicLit).Value)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	num := func(i int) int {
		arg, sign := call.Args[i], 1
		if u, ok := arg.(*ast.UnaryExpr); ok && u.Op == token.SUB {
			arg, sign = u.X, -1
		}
		n, err := strconv.ParseInt(arg.(*ast.BasicLit).Value, 0, 32)
		if err != nil {
			t.Fatal(err)
		}
		return sign * int(n)
	}
	exprs := func(from int) []*insta.Expr {
		var es []*insta.Expr
		for _, arg := range call.Args[from:] {
			es = append(es, evalCall(t, arg))
		}
		return es
	}
	unary := map[string]func(*insta.Expr) *insta.Expr{
		"Opt": insta.Opt, "Plus": insta.Plus, "Star": insta.Star, "Look": insta.Look,
		"Neg": insta.Neg, "Hide": insta.Hide, "HideTag": insta.HideTag,
	}
	name := call.Fun.(*ast.SelectorExpr).Sel.Name
	switch name {
	case "Epsilon":
		return insta.Epsilon()
	case "String":
		return insta.String(str())
	case "StringCI":
		return insta.StringCI(str())
	case "Regexp":
		return insta.Regexp(str())
	case "NT":
		return insta.NT(str())
	case "Char":
		return insta.Char(rune(num(0)))
	case "CharRange":
		return insta.CharRange(rune(num(0)), rune(num(1)))
	case "Rep":
		return insta.Rep(num(0), num(1), exprs(2)[0])
	case "Cat":
		return insta.Cat(exprs(0)...)
	case "Alt":
		return insta.Alt(exprs(0)...)
	case "Ord":
		return insta.Ord(exprs(0)...)
	}
	f := unary[name]
	if f == nil {
		t.Fatalf("unknown function %s", name)
	}
	return f(exprs(0)[0])
}
