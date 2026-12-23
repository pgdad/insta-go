// Calculator evaluates arithmetic expressions given as arguments.
//
//	go run ./examples/calculator '1 + 2 * (3 - 4)' '-2 ^ 2'
//
// The rules of the grammar are arranged such that the tree directly reflects
// what to compute, and Transform then evaluates it from the bottom up.
package main

import (
	"errors"
	"fmt"
	"math"
	"os"
	"strconv"

	insta "github.com/pgdad/insta-go"
)

// Each level of precedence is a rule. Those with hidden tags add no nodes to the
// tree. Left recursion makes + - * / group to the left, and right recursion
// makes ^ group to the right.
var parser = insta.MustNew(`
	expr      = sum
	<sum>     = product | add | sub
	add       = sum <'+'> product
	sub       = sum <'-'> product
	<product> = factor | mul | div
	mul       = product <'*'> factor
	div       = product <'/'> factor
	<factor>  = power | neg
	neg       = <'-'> factor
	<power>   = operand | pow
	pow       = operand <'^'> factor
	<operand> = number | <'('> sum <')'>
	number    = #'[0-9]+(\.[0-9]+)?'`,
	insta.WithAutoWhitespace(insta.StandardWhitespace()))

var operations = map[string]insta.TransformFunc{
	"expr": insta.Identity,
	"number": insta.Func1(func(s string) (float64, error) {
		return strconv.ParseFloat(s, 64)
	}),
	"add": insta.Func2(func(x, y float64) (float64, error) { return x + y, nil }),
	"sub": insta.Func2(func(x, y float64) (float64, error) { return x - y, nil }),
	"mul": insta.Func2(func(x, y float64) (float64, error) { return x * y, nil }),
	"div": insta.Func2(func(x, y float64) (float64, error) {
		if y == 0 {
			return 0, errDivision
		}
		return x / y, nil
	}),
	"neg": insta.Func1(func(x float64) (float64, error) { return -x, nil }),
	"pow": insta.Func2(func(x, y float64) (float64, error) { return math.Pow(x, y), nil }),
}

var errDivision = errors.New("division by zero")

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: calculator expression...")
		os.Exit(2)
	}
	for _, text := range os.Args[1:] {
		v, err := evaluate(text)
		if err != nil {
			var pe *insta.ParseError
			if errors.As(err, &pe) {
				fmt.Fprint(os.Stderr, pe.Detail())
			} else {
				fmt.Fprintln(os.Stderr, err)
			}
			os.Exit(1)
		}
		fmt.Println(v)
	}
}

// evaluate returns the value of an expression.
func evaluate(text string) (float64, error) {
	tree, err := parser.Parse(text)
	if err != nil {
		return 0, err
	}
	insta.AddLineColumn(tree, text) // so that errors have line and column
	v, err := insta.Transform(tree, operations)
	if err != nil {
		return 0, err
	}
	return v.(float64), nil
}
