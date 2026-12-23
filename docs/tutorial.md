# Tutorial

This tutorial covers all of insta-go, from the first grammar to code generation.
It assumes that you know Go, but not that you know Clojure or
[instaparse](https://github.com/Engelberg/instaparse), the library that insta-go
is ported from. Later sections build on earlier ones only loosely, so feel free
to skip around.

The code shown here is taken from [example_test.go](../example_test.go), and the
text block after each piece is its output. All of it is run by `go test`. The
examples assume this import, whose alias is needed because the last element of the
path is not the package name:

`import insta "github.com/pgdad/insta-go"`

To save space, some examples ignore errors. Your program should not.

**Grammars**:
[A first parser](#a-first-parser) ·
[Notation](#notation) ·
[Loading grammars](#loading-grammars) ·
[Quotes and escapes](#quotes-and-escapes)

**Trees**:
[Working with trees](#working-with-trees) ·
[Output formats](#output-formats) ·
[Shaping the tree](#shaping-the-tree)

**Parsing**:
[Recursion](#recursion) ·
[Ambiguity](#ambiguity) ·
[Regular expressions](#regular-expressions) ·
[Partial parses](#partial-parses) ·
[Lookahead](#lookahead) ·
[Ordered choice](#ordered-choice) ·
[Choosing the start rule](#choosing-the-start-rule)

**Errors**:
[Parse errors](#parse-errors) ·
[Total parsing](#total-parsing)

**Using the result**:
[Transforming the tree](#transforming-the-tree) ·
[Spans](#spans) ·
[Lines and columns](#lines-and-columns) ·
[Drawing the tree](#drawing-the-tree)

**Building grammars**:
[Combinators](#combinators) ·
[Mixing notation and combinators](#mixing-notation-and-combinators) ·
[Custom tokens](#custom-tokens) ·
[Namespaced rules](#namespaced-rules) ·
[ABNF](#abnf) ·
[Case-insensitive strings](#case-insensitive-strings) ·
[Automatic whitespace](#automatic-whitespace) ·
[Generating code](#generating-code)

**Behind the scenes**:
[Tracing](#tracing) ·
[Performance](#performance) ·
[Saving memory](#saving-memory) ·
[Concurrency](#concurrency)

## A first parser

A context-free grammar is a list of rules. Each says what a name stands for, in
terms of literal text and of other rules. This one describes any number of `AB`s,
each of which is a run of a's followed by a run of b's:

<!-- example ExampleNew -->
```go
p, err := insta.New(`
	S  = AB*
	AB = A B
	A  = 'a'+
	B  = 'b'+`)
if err != nil {
	panic(err)
}
tree, err := p.Parse("aaaaabbbaaaabb")
if err != nil {
	panic(err)
}
fmt.Println(tree)
```

```text
[:S [:AB [:A "a" "a" "a" "a" "a"] [:B "b" "b" "b"]] [:AB [:A "a" "a" "a" "a"] [:B "b" "b"]]]
```
<!-- end -->

`New` turns the grammar into a `*Parser`, and `Parse` turns a text into a tree.
Every rule that was used gives one node, tagged with the name of the rule. Printed
nodes are in square brackets, with the tag after a colon; the rest are the
children.

The first rule is the start rule: it has to match the whole text.

If the grammar itself is wrong, `New` returns a `*GrammarError`:

<!-- example ExampleNew_error -->
```go
_, err := insta.New(`
	S = A B
	A = 'a'`)
fmt.Println(err)

// If the notation itself is malformed, the cause is a *ParseError.
_, err = insta.New(`S = 'a' | | 'b'`)
var pe *insta.ParseError
if errors.As(err, &pe) {
	fmt.Printf("malformed at line %d, column %d\n", pe.Pos.Line, pe.Pos.Column)
}
```

```text
invalid grammar: rule S: B occurs on the right-hand side of the grammar, but not on the left
malformed at line 1, column 11
```
<!-- end -->

For a parser in a global variable, where there is nobody to return an error to,
there is `MustNew`, which panics instead:

<!-- example ExampleMustNew -->
```go
greeting := insta.MustNew(`greeting = 'hello' | 'hi'`)
fmt.Println(greeting.Parse("hi"))
```

```text
[:greeting "hi"] <nil>
```
<!-- end -->

(`Parse` returns two values, and `fmt.Println` prints both. Many examples below do
the same, so that `<nil>` at the end of a line of output means "no error".)

Building a parser takes much longer than parsing a short text, so build it once and
keep it.

## Notation

There are many dialects of EBNF, the extended Backus-Naur form. The default
notation accepts most of their variations:

| Meaning | Notation | Example |
|---|---|---|
| Rule | `=` `:` `:=` `::=` | `S = A` |
| End of a rule (optional) | `;` `.` | `S = A;` |
| Alternatives | `\|` | `A \| B` |
| Sequence | whitespace or `,` | `A B` |
| Grouping | `( )` | `(A \| B) C` |
| Optional | `?` or `[ ]` | `A?` `[A]` |
| One or more | `+` | `A+` |
| Zero or more | `*` or `{ }` | `A*` `{A}` |
| String | `" "` `' '` | `'a'` `"a"` |
| Regular expression | `#" "` `#' '` | `#'[a-z]+'` |
| Empty string | `Epsilon` `epsilon` `EPSILON` `eps` `ε` `""` `''` | `A \| Epsilon` |
| Comment, can be nested | `(* *)` | `(* like this *)` |
| [Hide content](#shaping-the-tree) | `< >` on the right | `<'('> A <')'>` |
| [Hide a tag](#shaping-the-tree) | `< >` on the left | `<S> = A` |
| [Lookahead](#lookahead) | `&` | `&A` |
| [Negative lookahead](#lookahead) | `!` | `!A` |
| [Ordered choice](#ordered-choice) | `/` | `A / B` |

Sequence binds tighter than choice: `A B | C D` is `(A B) | (C D)`. A postfix
operator binds tighter than a prefix one, so `&A+` is `&(A+)`. The two kinds of
choice, `|` and `/`, can only be mixed with the help of parentheses.

Line breaks have no meaning. Rule names may contain any characters except
whitespace and the punctuation used by the notation. The names for the empty string
are reserved.

A parser prints as its grammar, in a normalized form. That shows that this is the
grammar from above in disguise:

<!-- example ExampleNew_notation -->
```go
p := insta.MustNew(`
	S:={AB}  ;
	AB ::= (A, B)
	A : "a" + ;
	B ='b' + ; (* a comment (* with another one inside *) *)`)
fmt.Println(p)
```

```text
S = AB*
AB = A B
A = "a"+
B = "b"+
```
<!-- end -->

If a rule is defined twice, the last definition counts.

## Loading grammars

A longer grammar is better kept in a file. `New` always takes the grammar itself,
never a file name, and there are separate functions to load one:

<!-- example ExampleNewFromFile -->
```go
p, err := insta.NewFromFile("testdata/docs/ab.ebnf")
if err != nil {
	panic(err)
}
fmt.Println(p)
```

```text
S = AB*
AB = A B
A = "a"+
B = "b"+
```
<!-- end -->

A program usually should not depend on a file that may be missing at run time.
Embed the grammar with a `//go:embed` directive, either in a string variable for
`New`, or in an `embed.FS` for `NewFromFS`:

<!-- example ExampleNewFromFS -->
```go
// In a real program this would more likely be an embed.FS.
fsys := fstest.MapFS{
	"greeting.ebnf": {Data: []byte(`greeting = 'hello' | 'hi'`)},
}
p, err := insta.NewFromFS(fsys, "greeting.ebnf")
if err != nil {
	panic(err)
}
fmt.Println(p.Parse("hello"))
```

```text
[:greeting "hello"] <nil>
```
<!-- end -->

`NewFromReader` covers everything else, such as the body of an HTTP response:

<!-- example ExampleNewFromReader -->
```go
p, err := insta.NewFromReader(strings.NewReader(`greeting = 'hello' | 'hi'`))
if err != nil {
	panic(err)
}
fmt.Println(p.Parse("hello"))
```

```text
[:greeting "hello"] <nil>
```
<!-- end -->

## Quotes and escapes

Write grammars in raw string literals, between backquotes. The backslashes then
belong to the grammar alone.

In string literals of the grammar, a backslash introduces one of the escapes `\n`
`\t` `\r` `\b` `\f` `\\` `\'` `\"`, `\uXXXX`, or an octal character code such as
`\0`. In regular expressions, only `\'` is special, and stands for a single quote.
The rest is passed on to the regular expression engine.

<!-- example ExampleNew_escapes -->
```go
// In a raw string literal the grammar's escapes need no doubling.
p := insta.MustNew(`
	line   = quoted <'\t'> path <'\n'>
	quoted = <'"'> #'[^"]*' <'"'>
	path   = #'[a-z\\]+'`)
tree, _ := p.Parse("\"it's\"\tc\\temp\n")
fmt.Println(tree)
fmt.Println(tree.Child("path").Text())
```

```text
[:line [:quoted "it's"] [:path "c\\temp"]]
c\temp
```
<!-- end -->

A raw string literal cannot contain a backquote. If the grammar needs one, write
it as `'\u0060'`, or keep the grammar in a file.

## Working with trees

`Parse` returns a `*Node`, which is a plain struct:

- `Tag` is the name of the rule.
- `Children` is a slice of type `[]any`. In a tree from a parser, each element is
  either a `string` or a `*Node`.
- `Start` and `End` say where in the text the node was found; see
  [Spans](#spans).

The methods save some type assertions. `Nodes` iterates over the children that are
nodes, `Child` returns the first one with a given tag or nil, and `Text` joins all
strings in the tree below a node:

<!-- example ExampleNode -->
```go
p := insta.MustNew(`
	pairs = (pair <#'\s*'>)*
	pair  = key <'='> value
	key   = #'\w+'
	value = #'\w+'`)
tree, err := p.Parse("host=localhost port=8080")
if err != nil {
	panic(err)
}
for pair := range tree.Nodes() {
	key, value := pair.Child("key"), pair.Child("value")
	fmt.Printf("%s: %s -> %s\n", pair.Tag, key.Text(), value.Text())
}
```

```text
pair: host -> localhost
pair: port -> 8080
```
<!-- end -->

`All` visits a node and everything below it, in the order of the text:

<!-- example ExampleNode_All -->
```go
p := insta.MustNew(`
	list = <'('> (list | atom)* <')'>
	atom = #'\w+' <#'\s*'>`)
tree, _ := p.Parse("(a (b c)(d))")
for n := range tree.All() {
	if n.Tag == "atom" {
		fmt.Println(n.Text())
	}
}
```

```text
a
b
c
d
```
<!-- end -->

`Equal` compares tags and contents. Together with `NewNode`, it is useful in tests:

<!-- example ExampleNode_Equal -->
```go
p := insta.MustNew(`S = <' '>* 'a' <' '>*`)
x, _ := p.Parse("a")
y, _ := p.Parse("  a ")
fmt.Println(x.Equal(y)) // positions do not matter
fmt.Println(x.Equal(insta.NewNode("S", "a")))
fmt.Println(x.Equal(insta.NewNode("S", "b")))
```

```text
true
true
false
```
<!-- end -->

## Output formats

A tree can be printed in two formats, named after Clojure libraries. Hiccup is the
default. Enlive is more verbose, with a name for each part. `Format` prints a node
in either of them:

<!-- example ExampleNode_Format -->
```go
p := insta.MustNew(`S = A B; A = 'a'+; B = 'b'+`)
tree, _ := p.Parse("aab")
fmt.Println(tree.Format(insta.Hiccup))
fmt.Println(tree.Format(insta.Enlive))
```

```text
[:S [:A "a" "a"] [:B "b"]]
{:tag :S, :content ({:tag :A, :content ("a" "a")} {:tag :B, :content ("b")})}
```
<!-- end -->

The option `WithOutputFormat` makes a format the default for the trees of a
parser. This affects only how they are printed. A `Node` is the same in both cases.

<!-- example ExampleWithOutputFormat -->
```go
p := insta.MustNew(`S = A B; A = 'a'+; B = 'b'+`, insta.WithOutputFormat(insta.Enlive))
fmt.Println(p.Parse("aab"))
```

```text
{:tag :S, :content ({:tag :A, :content ("a" "a")} {:tag :B, :content ("b")})} <nil>
```
<!-- end -->

The output format also selects the shape of the JSON encoding. In the Enlive
format, that includes the positions:

<!-- example ExampleNode_MarshalJSON -->
```go
const grammar = `S = A B; A = 'a'+; B = 'b'+`

tree, _ := insta.MustNew(grammar).Parse("aab")
b, _ := json.Marshal(tree)
fmt.Println(string(b))

tree, _ = insta.MustNew(grammar, insta.WithOutputFormat(insta.Enlive)).Parse("aab")
b, _ = json.MarshalIndent(tree.Child("B"), "", "  ")
fmt.Println(string(b))
```

```text
["S",["A","a","a"],["B","b"]]
{
  "tag": "B",
  "content": [
    "b"
  ],
  "start": 2,
  "end": 3
}
```
<!-- end -->

Package `encoding/json` refuses values nested more deeply than about 10,000
levels, which a tree from a recursive grammar can be. In that case call
`tree.MarshalJSON()` directly, which has no such limit.

## Shaping the tree

Every rule gives one level in the tree, so the shape of the tree follows from how
the grammar is divided into rules. Compare the result of the first grammar with
these two, which match the same texts:

<!-- example ExampleNew_treeStructure -->
```go
p := insta.MustNew(`
	S  = AB*
	AB = 'a'+ 'b'+`)
fmt.Println(p.Parse("aabab"))

p = insta.MustNew(`S = ('a'+ 'b'+)*`)
fmt.Println(p.Parse("aabab"))
```

```text
[:S [:AB "a" "a" "b"] [:AB "a" "b"]] <nil>
[:S "a" "a" "b" "a" "b"] <nil>
```
<!-- end -->

### Hiding content

Much of the text, such as parentheses and whitespace, matters only while parsing.
Angle brackets around anything on the right-hand side of a rule keep it out of the
tree:

<!-- example ExampleNew_hideContent -->
```go
p := insta.MustNew(`
	wrapped = '(' letters ')'
	letters = ('a' | 'b')*`)
fmt.Println(p.Parse("(aba)"))

p = insta.MustNew(`
	wrapped = <'('> letters <')'>
	letters = ('a' | 'b')*`)
fmt.Println(p.Parse("(aba)"))
```

```text
[:wrapped "(" [:letters "a" "b" "a"] ")"] <nil>
[:wrapped [:letters "a" "b" "a"]] <nil>
```
<!-- end -->

### Hiding tags

Angle brackets around the name on the left-hand side of a rule remove a level. The
content of the rule becomes part of the parent node. So a rule can be used to give
a part of the grammar a name without leaving traces in the tree:

<!-- example ExampleNew_hideTags -->
```go
p := insta.MustNew(`
	wrapped   = <'('> letters <')'>
	<letters> = ('a' | 'b')*`)
fmt.Println(p.Parse("(aba)"))
```

```text
[:wrapped "a" "b" "a"] <nil>
```
<!-- end -->

If the start rule hides its tag, the root of the tree is a `Node` with an empty
`Tag`. It is printed in parentheses. A proper root tag is usually easier to work
with.

### Seeing what is hidden

To find out what a grammar with hidden parts really does, reveal them for a single
parse with the option `Unhide`:

<!-- example ExampleUnhide -->
```go
p := insta.MustNew(`
	<wrapped> = <'('> letters <')'>
	<letters> = ('a' | 'b')*`)
fmt.Println(p.Parse("(aba)"))
fmt.Println(p.Parse("(aba)", insta.Unhide(insta.UnhideContent)))
fmt.Println(p.Parse("(aba)", insta.Unhide(insta.UnhideTags)))
fmt.Println(p.Parse("(aba)", insta.Unhide(insta.UnhideAll)))
```

```text
("a" "b" "a") <nil>
("(" "a" "b" "a" ")") <nil>
[:wrapped [:letters "a" "b" "a"]] <nil>
[:wrapped "(" [:letters "a" "b" "a"] ")"] <nil>
```
<!-- end -->

## Recursion

Many parser libraries put restrictions on grammars. Recursive descent does not
terminate with left recursion, for example, and an LALR parser reports conflicts
if a decision needs too much lookahead. Insta-go accepts every context-free
grammar, so you can write rules the way they come naturally:

<!-- example ExampleNew_recursion -->
```go
right := insta.MustNew(`S = 'a' S | Epsilon`)
fmt.Println(right.Parse("aaaa"))

left := insta.MustNew(`S = S 'a' | Epsilon`)
fmt.Println(left.Parse("aaaa"))

repeated := insta.MustNew(`S = 'a'*`)
fmt.Println(repeated.Parse("aaaa"))
```

```text
[:S "a" [:S "a" [:S "a" [:S "a" [:S]]]]] <nil>
[:S [:S [:S [:S [:S] "a"] "a"] "a"] "a"] <nil>
[:S "a" "a" "a" "a"] <nil>
```
<!-- end -->

As the last grammar shows, `*` and `+` are the better choice for a plain
repetition. The tree is flat, and parsing is faster. Recursion is for things that
are nested, or that group to one side: with left recursion, `7-4+2` groups as
`(7-4)+2`.

Even a rule that leads nowhere does no harm. It just does not match anything:

<!-- example ExampleNew_infiniteRecursion -->
```go
p := insta.MustNew(`S = S`)
_, err := p.Parse("a")
fmt.Println(err)
```

```text
parse error at line 1, column 1
```
<!-- end -->

## Ambiguity

A grammar is ambiguous if it allows several trees for the same text. `ParseAll`
returns all of them:

<!-- example ExampleParser_ParseAll -->
```go
p := insta.MustNew(`
	S = A A
	A = 'a'*`)
trees, err := p.ParseAll("aaa")
if err != nil {
	panic(err)
}
fmt.Println(len(trees), "parses")
for _, tree := range trees {
	fmt.Println(tree)
}
```

```text
4 parses
[:S [:A "a"] [:A "a" "a"]]
[:S [:A "a" "a" "a"] [:A]]
[:S [:A "a" "a"] [:A "a"]]
[:S [:A] [:A "a" "a" "a"]]
```
<!-- end -->

`Parse` returns just one of them. **Which one it is, and in which order the others
follow, is unspecified**, and may change between versions of this library.

This has two uses. Some texts are ambiguous by nature, as in the
[ambiguity example](../examples/ambiguity/main.go), which finds both readings of "I
saw the man with the telescope". More often, though, ambiguity is a mistake in the
grammar. So use `ParseAll` in the tests of a grammar, and check that there is
exactly one tree.

The number of trees can grow exponentially with the length of the text. `Parses`
returns an iterator that computes each tree when it is asked for:

<!-- example ExampleParser_Parses -->
```go
// The number of parses grows exponentially with the length of the text,
// but the iterator computes only those that are asked for.
p := insta.MustNew(`S = S S | 'a'`)
n := 0
for tree, err := range p.Parses(strings.Repeat("a", 30)) {
	if err != nil {
		panic(err)
	}
	n++
	if tree.Text() != strings.Repeat("a", 30) {
		panic("not a parse of the text")
	}
	if n == 100 {
		break
	}
}
fmt.Println("looked at", n)
```

```text
looked at 100
```
<!-- end -->

If there is no parse, the iterator yields one pair, consisting of a nil tree and
the error. That is why the loop variable `err` has to be checked.

Ambiguity in hidden parts does not show in the results, because equal trees are
returned only once, but it does take time. Use `ParseAll` together with
`Unhide(UnhideAll)` to find it.

## Regular expressions

Regular expressions have the
[syntax of package regexp](https://pkg.go.dev/regexp/syntax), plus `\uXXXX` for a
character. They are a good fit for tokens:

<!-- example ExampleRegexp_tokens -->
```go
p := insta.MustNew(`
	sentence   = token (<whitespace> token)*
	<token>    = word | number
	whitespace = #'\s+'
	word       = #'[a-zA-Z]+'
	number     = #'[0-9]+'`)
fmt.Println(p.Parse("abc 123 def"))
```

```text
[:sentence [:word "abc"] [:number "123"] [:word "def"]] <nil>
```
<!-- end -->

There are a few things to know about them.

**A regular expression matches in one way only.** The `*` and `+` of a grammar try
all possible numbers of repetitions, but a regular expression yields a single
match, normally the longest. The rest of the grammar has to work with that:

<!-- example ExampleRegexp -->
```go
// A regexp gives a single, greedy match: the first A leaves nothing for
// the second one.
p := insta.MustNew(`
	S = A A
	A = #'a*'`)
trees, _ := p.ParseAll("aaa")
fmt.Println(trees)

// This fails for the same reason. The regexp takes the final b as well,
// and there is no second attempt with a shorter match.
p = insta.MustNew(`S = #'[ab]+' 'b'`)
_, err := p.Parse("abb")
fmt.Println(err)

// With the repetition in the grammar, all possibilities are explored.
p = insta.MustNew(`S = #'[ab]'+ 'b'`)
fmt.Println(p.Parse("abb"))
```

```text
[[:S [:A "aaa"] [:A ""]]]
parse error at line 1, column 4: expected "b" (followed by end-of-string)
[:S "a" "b" "b"] <nil>
```
<!-- end -->

The match is the one that Perl would choose. With alternatives the first one wins
even if it is shorter, so `#'a|ab'` never matches `ab`. Put longer alternatives
first.

**A regular expression does not see the text before it.** This is relevant for `^`
and `\b`:

<!-- example ExampleRegexp_anchors -->
```go
// The engine sees only the text that is left, so at the beginning of a
// pattern, ^ and \b always hold.
p := insta.MustNew(`S = 'x' #'\bfoo'`)
fmt.Println(p.Parse("xfoo"))

// At the end of a pattern, \b does what one would expect.
p = insta.MustNew(`S = #'if\b' #'.*'`)
_, err := p.Parse("iffy")
fmt.Println(err)
```

```text
[:S "x" "foo"] <nil>
parse error at line 1, column 1: expected #"if\b"
```
<!-- end -->

**There is no lookaround**, and there are no backreferences. The `regexp` package
omits them in exchange for guaranteed linear running time. Mostly the
[lookahead](#lookahead) of the grammar does the job. If not, there are two ways out.
One is to write a [custom token](#custom-tokens) in Go. The other is to replace the
engine, with `WithRegexpCompiler`. It takes a function that compiles a pattern to a
`Matcher`, an interface whose single method returns the length of a match at the
beginning of a string:

<!-- example ExampleWithRegexpCompiler -->
```go
// An "engine" that understands one kind of pattern: until:X matches
// everything before X. A real one would wrap a regexp package.
compile := func(pattern string) (insta.Matcher, error) {
	end, ok := strings.CutPrefix(pattern, "until:")
	if !ok {
		return nil, fmt.Errorf("unsupported pattern %q", pattern)
	}
	return insta.MatcherFunc(func(s string) (int, bool) {
		i := strings.Index(s, end)
		return i, i >= 0
	}), nil
}
p := insta.MustNew(`comment = <'/*'> #'until:*/' <'*/'>`, insta.WithRegexpCompiler(compile))
fmt.Println(p.Parse("/* 2 * 3 / 4 */"))
```

```text
[:comment " 2 * 3 / 4 "] <nil>
```
<!-- end -->

**The dot does not match a line break**, unless the pattern starts with `(?s)`.

## Partial parses

With the option `Partial`, a parse does not have to reach the end of the text:

<!-- example ExamplePartial -->
```go
p := insta.MustNew(`S = 'a'+`)
trees, _ := p.ParseAll("aaab", insta.Partial())
for _, tree := range trees {
	fmt.Println(tree)
}
```

```text
[:S "a"]
[:S "a" "a"]
[:S "a" "a" "a"]
```
<!-- end -->

`Parse` returns only one of them. As the order is unspecified, do not rely on
getting the longest. Partial parses mainly help to explore a grammar: they show how
many possibilities a rule offers to the rest of the grammar.

## Lookahead

The next three operators come from parsing expression grammars, or PEGs. They go
beyond context-free grammars.

`&A` succeeds if `A` matches at the current position, but does not consume any
text. What follows starts at the same position:

<!-- example ExampleLook -->
```go
p := insta.MustNew(`S = &'ab' ('a' | 'b')+`)
fmt.Println(p.Parse("abaaab"))
_, err := p.Parse("bbaaab")
fmt.Println(err)
```

```text
[:S "a" "b" "a" "a" "a" "b"] <nil>
parse error at line 1, column 1: expected "ab"
```
<!-- end -->

This makes it possible to require two things of the same text. Here, `A` checks that
there are as many a's as b's, and `B` that there are as many b's as c's:

<!-- example ExampleLook_contextSensitive -->
```go
// As many a's as b's as c's, which no context-free grammar can express.
p := insta.MustNew(`
	S   = &(A 'c') 'a'+ B
	A   = 'a' A? 'b'
	<B> = 'b' B? 'c'`)
fmt.Println(p.Parse("aaabbbccc"))
_, err := p.Parse("aaabbbcc")
fmt.Println(err)
```

```text
[:S "a" "a" "a" "b" "b" "b" "c" "c" "c"] <nil>
parse error at line 1, column 9: expected "c" (followed by end-of-string)
```
<!-- end -->

`!A` is the opposite. It succeeds if `A` does *not* match, and does not consume any
text either:

<!-- example ExampleNeg -->
```go
p := insta.MustNew(`S = !'ab' ('a' | 'b')+`)
fmt.Println(p.Parse("bbaaab"))
_, err := p.Parse("abaaab")
fmt.Println(err)
```

```text
[:S "b" "b" "a" "a" "a" "b"] <nil>
parse error at line 1, column 1: expected NOT "ab"
```
<!-- end -->

### Keywords and identifiers

Negative lookahead is the main tool against ambiguity. The classic case is that a
keyword also looks like an identifier. Here, that affects two words of the text, so
that there are 2·2 parses at first:

<!-- example ExampleNeg_keywords -->
```go
const grammar = `
	sentence   = token (<whitespace> token)*
	whitespace = #'\s+'
	identifier = #'[a-z]+'
	keyword    = 'if' | 'then'`

ambiguous := insta.MustNew(grammar + `
	<token> = keyword | identifier`)
trees, _ := ambiguous.ParseAll("if ready then iffy")
fmt.Println(len(trees), "parses")

better := insta.MustNew(grammar + `
	<token> = keyword | !(keyword !#'[a-z]') identifier`)
trees, _ = better.ParseAll("if ready then iffy")
fmt.Println(len(trees), "parse")
fmt.Println(trees[0])
```

```text
4 parses
1 parse
[:sentence [:keyword "if"] [:identifier "ready"] [:keyword "then"] [:identifier "iffy"]]
```
<!-- end -->

The simpler `!keyword identifier` would reject `iffy` because it starts with `if`.
The inner `!#'[a-z]'` makes sure that only whole words count as keywords. If the
keywords are regular expressions, `\b` is shorter: `keyword = #'(if|then)\b'`. The
[interpreter example](../examples/interpreter/tiny.ebnf) does it this way.

A rule can refer to itself in a negative lookahead, as in `S = !S 'a'`, which is a
paradox. The parser terminates, but do not expect a meaningful result.

## Ordered choice

`A / B` matches the same as `A | B`, but prefers `A`:

<!-- example ExampleOrd -->
```go
p := insta.MustNew(`
	sentence   = token (<whitespace> token)*
	<token>    = keyword / identifier
	whitespace = #'\s+'
	identifier = #'[a-z]+'
	keyword    = 'if' | 'then'`)
fmt.Println(p.Parse("if ready then go"))

// The other parses still exist.
trees, _ := p.ParseAll("if ready then go")
fmt.Println(len(trees), "parses")
```

```text
[:sentence [:keyword "if"] [:identifier "ready"] [:keyword "then"] [:identifier "go"]] <nil>
4 parses
```
<!-- end -->

Unlike in a PEG, `B` is not ruled out if `A` matches. It is still tried if `A` does
not lead to a parse of the whole text, and also when you ask for more parses. So `/`
does not remove an ambiguity. It has an influence on which parse comes first.

Use it sparingly. When several ordered choices, repetitions and recursion interact,
it is hard to predict which parse is first. Negative lookahead is more explicit.

## Choosing the start rule

`Start` begins a parse at another rule. This is handy to test the rules of a grammar
one by one, or to use one grammar for several purposes:

<!-- example ExampleStart -->
```go
p := insta.MustNew(`
	S  = AB*
	AB = A B
	A  = 'a'+
	B  = 'b'+`)
fmt.Println(p.Parse("aabb", insta.Start("AB")))
fmt.Println(p.Parse("aaa", insta.Start("A")))

_, err := p.Parse("aaa", insta.Start("C"))
fmt.Println(err, errors.Is(err, insta.ErrUnknownRule))
```

```text
[:AB [:A "a" "a"] [:B "b" "b"]] <nil>
[:A "a" "a" "a"] <nil>
start rule: unknown rule: C true
```
<!-- end -->

`WithStart` sets the start rule when the parser is built, if it is not the first
one:

<!-- example ExampleWithStart -->
```go
p := insta.MustNew(`
	A = 'a'+
	S = A 'b'`, insta.WithStart("S"))
fmt.Println(p.StartRule())
fmt.Println(p.Parse("aab"))
```

```text
S
[:S [:A "a" "a"] "b"] <nil>
```
<!-- end -->

All options for `Parse` can be combined, and also work for `ParseAll` and `Parses`.
The exception is `OptimizeMemory`, which only affects `Parse`; see
[Saving memory](#saving-memory).

## Parse errors

If the text does not match, the tree is nil and the error is a `*ParseError`. It
describes the furthest position that the parser reached, and what would have
allowed it to go on from there. `Error` puts this on one line, and `Detail` on
several:

<!-- example ExampleParseError_Detail -->
```go
p := insta.MustNew(`
	list   = <'['> number (<','> number)* <']'>
	number = #'[0-9]+'`)
_, err := p.Parse("[1,22;3]")
fmt.Println(err)
fmt.Println()

var pe *insta.ParseError
if errors.As(err, &pe) {
	fmt.Print(pe.Detail())
}
```

```text
parse error at line 1, column 6: expected "]" (followed by end-of-string) or ","

Parse error at line 1, column 6:
[1,22;3]
     ^
Expected one of:
"]" (followed by end-of-string)
","
```
<!-- end -->

"Followed by end-of-string" means that the bracket would have helped only at the end
of the text, since nothing can follow it in this grammar.

For messages of your own, use the fields. In an `Expectation`, the `Kind` tells a
string from a regular expression, for example, and `Value` is the string or the
pattern. Columns count characters, and offsets count bytes.

<!-- example ExampleParseError -->
```go
p := insta.MustNew(`
	list   = <'['> number (<','> number)* <']'>
	number = #'[0-9]+'`, insta.WithAutoWhitespace(insta.StandardWhitespace()))
_, err := p.Parse("[1,\n 22; 3]")

var pe *insta.ParseError
if errors.As(err, &pe) {
	fmt.Println("line", pe.Pos.Line, "column", pe.Pos.Column, "offset", pe.Pos.Offset)
	fmt.Printf("%q\n", pe.LineText)
	for _, x := range pe.Expected {
		fmt.Println(x)
	}
}
```

```text
line 2 column 4 offset 7
" 22; 3]"
"]"
#"\s+"
","
```
<!-- end -->

Regular expressions make poor messages for end users. The
[config example](../examples/config/main.go) shows how to translate them to words,
and how to report errors as `file:line:column`.

## Total parsing

Sometimes the position of an error is not enough to see what is wrong. With the
option `Total`, `Parse` returns a tree in any case. The text that could not be parsed
is in a node with the tag `FailureTag`. The error is returned, too:

<!-- example ExampleTotal -->
```go
p := insta.MustNew(`S = 'a'+`)
tree, err := p.Parse("aaaabaaa", insta.Total())
fmt.Println(tree)
fmt.Println(err)
```

```text
[:S "a" "a" "a" "a" [:instaparse/failure "baaa"]]
parse error at line 1, column 5: expected "a"
```
<!-- end -->

This helps most if the mistake is far away from where the parser gets stuck, as with
a missing quote:

<!-- example ExampleTotal_context -->
```go
// The closing quote after "b" is missing. The error is only noticed at
// the end of the text, but the tree shows where things went wrong.
p := insta.MustNew(`
	words = (word <' '*>)*
	word  = <'"'> #'[^"]*' <'"'>`)
text := `"a" "b "c" "d"`
tree, err := p.Parse(text, insta.Total(), insta.Unhide(insta.UnhideContent))
fmt.Println(err)
fmt.Println(tree)
```

```text
parse error at line 1, column 9: expected "\"" or " "
[:words [:word "\"" "a" "\""] " " [:word "\"" "b " "\""] [:instaparse/failure "c\" \"d\""]]
```
<!-- end -->

The second word came out as `"b "`. It extends to the quote that was meant to open
the third word, so the quote after `b` must be missing.

Note the `Unhide` in this example. The failure node takes the place of something
that was expected. If all of that is hidden by angle brackets, so is the failure
node.

## Transforming the tree

You can process a tree with ordinary Go code: recursive functions, or loops over
`Nodes` and `All`. For the common case of replacing nodes by values, there is
`Transform`. It takes a map from tags to functions. Each function gets the children
of a node, and returns a replacement for that node:

<!-- example ExampleTransform -->
```go
p := insta.MustNew(`
	sentence   = token (<whitespace> token)*
	<token>    = word | number
	whitespace = #'\s+'
	word       = #'[a-z]'+
	number     = #'[0-9]'+`)
tree, err := p.Parse("abc 123 def")
if err != nil {
	panic(err)
}
fmt.Println(tree)

result, err := insta.Transform(tree, map[string]insta.TransformFunc{
	"word": insta.Join,
	"number": func(children []any) (any, error) {
		digits, err := insta.Join(children)
		if err != nil {
			return nil, err
		}
		return strconv.Atoi(digits.(string))
	},
})
if err != nil {
	panic(err)
}
// There is no function for sentence, so it is still a node.
fmt.Println(result)
fmt.Printf("%T %T\n", result, result.(*insta.Node).Children[1])
```

```text
[:sentence [:word "a" "b" "c"] [:number "1" "2" "3"] [:word "d" "e" "f"]]
[:sentence "abc" 123 "def"]
*insta.Node int
```
<!-- end -->

Nodes without a function are kept. The original tree is not modified.

`Join`, which concatenates strings, is one of two ready-made functions. The other is
`Identity`, which replaces a node by its only child. For functions with typed
parameters, there are the adapters `Func1`, `Func2` and `Func3`, named after the
number of children, and `FuncN` for any number of children of the same type. They
check the number and types of the children, and report an error if those are wrong.
`Func1(strconv.Atoi)` is all it takes to convert a number:

<!-- example ExampleFuncN -->
```go
p := insta.MustNew(`
	sum    = number (<'+'> number)*
	number = #'[0-9]+'`)
tree, _ := p.Parse("1+2+3+4")
fmt.Println(insta.Transform(tree, map[string]insta.TransformFunc{
	"number": insta.Func1(strconv.Atoi),
	"sum": insta.FuncN(func(numbers ...int) (int, error) {
		total := 0
		for _, n := range numbers {
			total += n
		}
		return total, nil
	}),
}))
```

```text
10 <nil>
```
<!-- end -->

The transformation runs from the bottom up, so a function sees the results for the
children. Therefore `Transform` can evaluate an expression. In the following grammar,
the rules for the levels of precedence have hidden tags, so that the tree contains
nothing but operations and numbers:

<!-- example ExampleTransform_evaluator -->
```go
p := insta.MustNew(`
	expr      = add-sub
	<add-sub> = mul-div | add | sub
	add       = add-sub <'+'> mul-div
	sub       = add-sub <'-'> mul-div
	<mul-div> = term | mul | div
	mul       = mul-div <'*'> term
	div       = mul-div <'/'> term
	<term>    = number | <'('> add-sub <')'>
	number    = #'[0-9]+'`)
eval := map[string]insta.TransformFunc{
	"expr":   insta.Identity,
	"number": insta.Func1(strconv.Atoi),
	"add":    insta.Func2(func(a, b int) (int, error) { return a + b, nil }),
	"sub":    insta.Func2(func(a, b int) (int, error) { return a - b, nil }),
	"mul":    insta.Func2(func(a, b int) (int, error) { return a * b, nil }),
	"div": insta.Func2(func(a, b int) (int, error) {
		if b == 0 {
			return 0, errors.New("division by zero")
		}
		return a / b, nil
	}),
}

tree, _ := p.Parse("1-2/(3-4)+5*6")
fmt.Println(tree)
fmt.Println(insta.Transform(tree, eval))

tree, _ = p.Parse("1/(2-2)")
_, err := insta.Transform(tree, eval)
fmt.Println(err)
```

```text
[:expr [:add [:sub [:number "1"] [:div [:number "2"] [:sub [:number "3"] [:number "4"]]]] [:mul [:number "5"] [:number "6"]]]]
33 <nil>
transforming div at offset 0: division by zero
```
<!-- end -->

The [calculator example](../examples/calculator/main.go) extends this to a complete
program, and the [json example](../examples/json/main.go) converts JSON to Go values.

If a function returns an error, `Transform` stops and returns a `*TransformError`,
which wraps it and contains the tag and the position of the node:

<!-- example ExampleTransformError -->
```go
p := insta.MustNew(`
	numbers = number (<#'\s+'> number)*
	number  = #'[0-9]+'`)
tree, _ := p.Parse("1 22 99999999999999999999")
_, err := insta.Transform(tree, map[string]insta.TransformFunc{
	"number": insta.Func1(strconv.Atoi),
})

var te *insta.TransformError
if errors.As(err, &te) {
	fmt.Println(te.Tag, te.Start.Offset)
}
fmt.Println(errors.Is(err, strconv.ErrRange))
```

```text
number 5
true
```
<!-- end -->

The result of `Transform` has the type `any`: it is whatever the function for the
root returns, or a `*Node` if there is none. If the start rule hides its tag, the
root has no tag that a function could be assigned to, so the result is always a
`*Node`:

<!-- example ExampleTransform_hiddenRoot -->
```go
p := insta.MustNew(`
	<numbers> = number (<' '> number)*
	number    = #'[0-9]+'`)
tree, _ := p.Parse("1 22")
result, _ := insta.Transform(tree, map[string]insta.TransformFunc{
	"number": insta.Func1(strconv.Atoi),
})
// The root has no tag, so no function applies to it: it stays a node.
fmt.Println(result.(*insta.Node).Children)
```

```text
[1 22]
```
<!-- end -->

## Spans

Every node knows which part of the text it covers. `Span` returns the byte offsets
of the start (inclusive) and the end (exclusive), just what is needed to slice the
text:

<!-- example ExampleNode_Span -->
```go
p := insta.MustNew(`
	S  = AB*
	AB = A B
	A  = 'a'+
	B  = 'b'+`)
text := "aaaabbbaabbab"
tree, _ := p.Parse(text)
for n := range tree.Nodes() {
	start, end, _ := n.Span()
	fmt.Println(start, end, text[start:end])
}
```

```text
0 7 aaaabbb
7 11 aabb
11 13 ab
```
<!-- end -->

Unlike `Text`, this includes hidden content. The third result is false if a node was
not made by a parser but by `NewNode`. `Transform` preserves the spans: if a function
returns a new node, that node takes over the position of the one it replaces. A
replacement that is not a node has no span, of course.

## Lines and columns

Lines and columns need a second pass over the text, so they are only computed on
request. `AddLineColumn` fills them in for the whole tree. It has to be given the
text that the tree was parsed from:

<!-- example ExampleAddLineColumn -->
```go
p := insta.MustNew(`
	lines  = (word <#'\s*'>)*
	word   = #'\S+'`)
text := "This is line 1\nThis is line 2"
tree, _ := p.Parse(text)

insta.AddLineColumn(tree, text)
n := tree.Children[5].(*insta.Node)
fmt.Println(n)
fmt.Printf("start %+v\n", n.Start)
fmt.Printf("end   %+v\n", n.End)
```

```text
[:word "is"]
start {Offset:20 Line:2 Column:6}
end   {Offset:22 Line:2 Column:8}
```
<!-- end -->

Both start at 1, and columns count characters. If you do this before calling
`Transform`, a `TransformError` mentions the line and column, too.

If the text is a part of a larger document, `AddLineColumnFrom` takes the line and
column where it begins:

<!-- example ExampleAddLineColumnFrom -->
```go
p := insta.MustNew(`words = (word <#'\s*'>)*; word = #'\S+'`)
text := "one two\nthree"
tree, _ := p.Parse(text)

// The text begins at line 5, column 10 of some larger document.
insta.AddLineColumnFrom(tree, text, 5, 10)
for n := range tree.Nodes() {
	fmt.Printf("%d:%d %s\n", n.Start.Line, n.Start.Column, n.Text())
}
```

```text
5:10 one
5:14 two
6:1 three
```
<!-- end -->

## Drawing the tree

Package `github.com/pgdad/insta-go/viz` draws trees with
[Graphviz](https://graphviz.org). `viz.DOT` returns the source code of the drawing,
and `viz.WriteDOT` writes it to an `io.Writer`:

<!-- example Example_visualize -->
```go
p := insta.MustNew(`S = A B; A = 'a'+; B = 'b'`)
tree, _ := p.Parse("aab")
fmt.Print(viz.DOT(tree))
```

```text
digraph {
	graph [ordering=out];
	n0 [label="S\n[0 3]"];
	n1 [label="A\n[0 2]"];
	n2 [label="\"a\""];
	n1 -> n2;
	n3 [label="\"a\""];
	n1 -> n3;
	n0 -> n1;
	n4 [label="B\n[2 3]"];
	n5 [label="\"b\""];
	n4 -> n5;
	n0 -> n4;
}
```
<!-- end -->

If Graphviz is installed, `viz.Render(ctx, tree, "tree.svg")` draws the tree to a
file. The extension determines the format. Only `Render` needs Graphviz, and the
[visualize example](../examples/visualize/main.go) shows both ways.

## Combinators

A grammar can also be built from Go functions. They provide the same constructs as
the notation, plus a few more:

| Notation | Combinator |
|---|---|
| `A` (a rule) | `NT("A")` |
| `'abc'` | `String("abc")` |
| `#'[a-z]+'` | `Regexp("[a-z]+")` |
| `Epsilon` | `Epsilon()` |
| `A B C` | `Cat(a, b, c)` |
| `A \| B \| C` | `Alt(a, b, c)` |
| `A / B / C` | `Ord(a, b, c)` |
| `A?` `A+` `A*` | `Opt(a)` `Plus(a)` `Star(a)` |
| `&A` `!A` | `Look(a)` `Neg(a)` |
| `<A>` | `Hide(a)` |
| `<S> = A` | `HideTag(a)` around the whole right-hand side |
| only in ABNF | `StringCI("abc")`, `Char('a')`, `CharRange('a', 'z')`, `Rep(min, max, a)` |
| none | `Match(name, matcher)` |

`NT` is short for non-terminal, the technical term for the name of a rule. Rules are
combined to a `Grammar`, which is a slice, and `NewFromGrammar` makes a parser of it.
This is the grammar for equal numbers of a's, b's and c's again:

<!-- example ExampleNewFromGrammar -->
```go
p, err := insta.NewFromGrammar(insta.Grammar{
	{Name: "S", Expr: insta.Cat(
		insta.Look(insta.Cat(insta.NT("A"), insta.String("c"))),
		insta.Plus(insta.String("a")),
		insta.NT("B"))},
	{Name: "A", Expr: insta.Cat(insta.String("a"), insta.Opt(insta.NT("A")), insta.String("b"))},
	{Name: "B", Expr: insta.HideTag(
		insta.Cat(insta.String("b"), insta.Opt(insta.NT("B")), insta.String("c")))},
})
if err != nil {
	panic(err)
}
fmt.Println(p)
fmt.Println(p.Parse("aabbcc"))
```

```text
S = &(A "c") "a"+ B
A = "a" A? "b"
<B> = "b" B? "c"
[:S "a" "a" "b" "b" "c" "c"] <nil>
```
<!-- end -->

For a grammar that is known in advance, the notation is easier to read. Combinators
pay off when a grammar is computed.

`Rep` takes the minimal and maximal number of repetitions, where the constant
`Unbounded` stands for no maximum:

<!-- example ExampleRep -->
```go
p := insta.Must(insta.NewFromGrammar(insta.Grammar{
	{Name: "color", Expr: insta.Cat(insta.Hide(insta.Char('#')), insta.Rep(3, 3, insta.NT("byte")))},
	{Name: "byte", Expr: insta.Rep(2, 2, insta.NT("hex"))},
	{Name: "hex", Expr: insta.HideTag(insta.Alt(insta.CharRange('0', '9'), insta.CharRange('a', 'f')))},
}))
fmt.Println(p)
fmt.Println(p.Parse("#ff8000"))
```

```text
color = <%x0023> byte{3}
byte = hex{2}
<hex> = %x0030-0039 | %x0061-0066
[:color [:byte "f" "f"] [:byte "8" "0"] [:byte "0" "0"]] <nil>
```
<!-- end -->

## Mixing notation and combinators

`ParseEBNF` converts rules in the usual notation to a `Grammar`, which you can
`append` to others:

<!-- example ExampleParseEBNF -->
```go
// The rules for A and B are written in EBNF, S is built by hand.
rules, err := insta.ParseEBNF(`
	A = 'a'*
	B = 'b'+`)
if err != nil {
	panic(err)
}
g := insta.Grammar{{Name: "S", Expr: insta.Alt(insta.NT("A"), insta.NT("B"))}}
p := insta.Must(insta.NewFromGrammar(append(g, rules...)))
fmt.Println(p)
fmt.Println(p.Parse("bbb"))
```

```text
S = A | B
A = "a"*
B = "b"+
[:S [:B "b" "b" "b"]] <nil>
```
<!-- end -->

`EBNFExpr` does the same for a single right-hand side. Functions that return
expressions work like rules with parameters:

<!-- example ExampleEBNFExpr -->
```go
// A list with a configurable separator.
list := func(item, separator string) *insta.Expr {
	rest := insta.Star(insta.Cat(insta.Hide(insta.String(separator)), insta.NT(item)))
	return insta.Cat(insta.NT(item), rest)
}
p := insta.Must(insta.NewFromGrammar(insta.Grammar{
	{Name: "row", Expr: list("cell", ";")},
	{Name: "cell", Expr: insta.Must(insta.EBNFExpr(`#'[^;"]*' | <'"'> #'[^"]*' <'"'>`))},
}))
fmt.Println(p.Parse(`a;"b;c";d`))
```

```text
[:row [:cell "a"] [:cell "b;c"] [:cell "d"]] <nil>
```
<!-- end -->

Since the last definition of a rule counts, a grammar can be extended by appending
rules:

<!-- example ExampleGrammar -->
```go
base := insta.Must(insta.ParseEBNF(`
	list   = <'('> item* <')'>
	item   = number <' '*>
	number = #'[0-9]+'`))

// The last definition of a rule wins, so this replaces item.
extended := append(base, insta.Must(insta.ParseEBNF(`
	item = (number | list) <' '*>`))...)

p := insta.Must(insta.NewFromGrammar(extended))
fmt.Println(p)
fmt.Println(p.Parse("(1 (2 3))"))
```

```text
list = <"("> item* <")">
item = (number | list) <" "*>
number = #"[0-9]+"
[:list [:item [:number "1"]] [:item [:list [:item [:number "2"]] [:item [:number "3"]]]]] <nil>
```
<!-- end -->

`Parser.Grammar` returns the rules of an existing parser, for use as a starting
point.

## Custom tokens

`Match` makes a token from Go code. Use it for what a regular expression cannot
express, or when a function for the job exists already:

<!-- example ExampleMatch -->
```go
// A Go string literal, recognized by the standard library.
goString := insta.MatcherFunc(func(s string) (int, bool) {
	lit, err := strconv.QuotedPrefix(s)
	return len(lit), err == nil
})
p := insta.Must(insta.NewFromGrammar(insta.Grammar{
	{Name: "print", Expr: insta.Cat(insta.Hide(insta.String("print ")), insta.NT("string"))},
	{Name: "string", Expr: insta.Match("Go string literal", goString)},
}))
tree, _ := p.Parse(`print "say \"hi\""`)
fmt.Println(tree.Child("string").Text())

_, err := p.Parse(`print hi`)
fmt.Println(err)
```

```text
"say \"hi\""
parse error at line 1, column 7: expected Go string literal (followed by end-of-string)
```
<!-- end -->

The function gets the rest of the text, and returns the length of the token in
bytes. It must be safe for concurrent use. The first argument of `Match` is used in
error messages. Like a regular expression, a custom token matches in one way only.

## Namespaced rules

Normally `/` is ordered choice and `.` ends a rule, so neither can be part of a
name. The option `WithNamespacedRules` allows them, except as the first character:

<!-- example ExampleWithNamespacedRules -->
```go
p := insta.MustNew(`
	S                = my.lang/pair*
	my.lang/pair     = letters/A / letters/B
	letters/A        = 'a'+ 'b'
	letters/B        = 'b'+`, insta.WithNamespacedRules())
fmt.Println(p.Parse("aabb"))
```

```text
[:S [:my.lang/pair [:letters/A "a" "a" "b"]] [:my.lang/pair [:letters/B "b"]]] <nil>
```
<!-- end -->

The price is that spaces around the operators become necessary: `A / B` is a choice,
but `A/B` is a name.

## ABNF

Internet standards specify their syntax in ABNF, the augmented Backus-Naur form of
[RFC 5234](https://www.rfc-editor.org/rfc/rfc5234). With
`WithInputFormat(insta.ABNF)`, a grammar can be used as it is printed there:

<!-- example ExampleWithInputFormat -->
```go
p := insta.MustNew(`
	date  = year "-" month "-" day ; as in RFC 3339
	year  = 4DIGIT
	month = 2DIGIT
	day   = 2DIGIT`, insta.WithInputFormat(insta.ABNF))
fmt.Println(p.Parse("2024-02-29"))
```

```text
[:date [:year [:DIGIT "2"] [:DIGIT "0"] [:DIGIT "2"] [:DIGIT "4"]] "-" [:month [:DIGIT "0"] [:DIGIT "2"]] "-" [:day [:DIGIT "2"] [:DIGIT "9"]]] <nil>
```
<!-- end -->

| Meaning | Notation | Example |
|---|---|---|
| Rule | `=` | `S = A` |
| Further alternatives for a rule | `=/` | `S =/ B` |
| Alternatives (unordered!) | `/` | `A / B` |
| Sequence | whitespace, mandatory | `A B` |
| Grouping | `( )` | `(A / B) C` |
| Optional | `[ ]` | `[A]` |
| Repetition | `n*m` before the element | `*A` `1*A` `2*5A` |
| Exact number | `n` before the element | `4A` |
| String, ignoring case | `" "` | `"a"` |
| Character by its code | `%x` `%d` `%b` | `%x41` |
| Range of characters | `-` | `%x30-39` |
| Sequence of characters | `.` | `%d13.10` |
| Comment | `;` to the end of the line | `; like this` |
| String (extension) | `' '` | `'a'` |
| Regular expression (extension) | `#" "` `#' '` | `#'[a-z]+'` |
| Hiding (extension) | `< >` | `<S> = <"("> A` |
| Lookahead (extension) | `&` `!` | `&A` `!A` |

Some points that differ from EBNF, or from the standard:

- Strings do not have escapes. Use character codes instead.
- Several definitions of the same rule are alternatives, whether they are written
  with `=` or `=/`. In EBNF, the last one replaces the others.
- The standard uses angle brackets for descriptions in prose. Check for them before
  using a published grammar. RFC 3986, for one, writes `0<pchar>` for the empty
  string.
- Ordered choice is not available, since `/` has another meaning.
- `CTL` matches control characters, as the standard says. In instaparse, it also
  matches `|`.
- `LWSP` is the one of instaparse, which accepts less than the standard: a single
  space or tab, or any number of line breaks that are each followed by one space or
  tab.

These core rules of the standard are available without defining them: `ALPHA`,
`BIT`, `CHAR`, `CR`, `CRLF`, `CTL`, `DIGIT`, `DQUOTE`, `HEXDIG`, `HTAB`, `LF`,
`LWSP`, `OCTET`, `SP`, `VCHAR` and `WSP`.

According to the standard, rule names are not case-sensitive. `WithUppercaseRules`
implements this by converting all of them to upper case, including the tags in the
tree:

<!-- example ExampleWithUppercaseRules -->
```go
p := insta.MustNew(`
	Greeting = hello " " NAME
	Hello    = "hello"
	name     = 1*ALPHA`,
	insta.WithInputFormat(insta.ABNF), insta.WithUppercaseRules())
fmt.Println(p.Parse("Hello Bob"))
```

```text
[:GREETING [:HELLO "hello"] " " [:NAME [:ALPHA "B"] [:ALPHA "o"] [:ALPHA "b"]]] <nil>
```
<!-- end -->

`ParseABNF` and `ABNFExpr` are the counterparts of `ParseEBNF` and `EBNFExpr`. The
results are ordinary grammars and expressions, so the two notations can be mixed:

<!-- example ExampleParseABNF -->
```go
g := insta.Must(insta.ParseABNF(`
	number = 1*digit
	digit  = %x30-39`))
g = append(g, insta.Must(insta.ParseEBNF(`sum = number (<'+'> number)*`))...)
p := insta.Must(insta.NewFromGrammar(g, insta.WithStart("sum")))
fmt.Println(p.Parse("12+3"))
```

```text
[:sum [:number [:digit "1"] [:digit "2"]] [:number [:digit "3"]]] <nil>
```
<!-- end -->

`ParseABNF` adds the core rules that are used to the grammar. `ABNFExpr` returns
only an expression, so there you have to define them yourself:

<!-- example ExampleABNFExpr -->
```go
// Unlike ParseABNF, ABNFExpr does not supply the core rules.
p := insta.Must(insta.NewFromGrammar(insta.Grammar{
	{Name: "color", Expr: insta.Must(insta.ABNFExpr(`"#" 3*6HEXDIG`))},
	{Name: "HEXDIG", Expr: insta.HideTag(insta.Regexp("[0-9A-Fa-f]"))},
}))
fmt.Println(p.Parse("#Fa0"))
```

```text
[:color "#" "F" "a" "0"] <nil>
```
<!-- end -->

The [abnf-uri example](../examples/abnf-uri/main.go) takes URIs apart using the
grammar of RFC 3986.

## Case-insensitive strings

Strings in EBNF are case-sensitive, and strings in ABNF are not. `WithStringCI`
overrides this for all strings of a grammar, in either direction:

<!-- example ExampleWithStringCI -->
```go
p := insta.MustNew(`S = 'select' #'\s+' 'all'`, insta.WithStringCI(true))
fmt.Println(p.Parse("SELECT All"))
```

```text
[:S "select" " " "all"] <nil>
```
<!-- end -->

The tree contains such a string as it is written in the grammar, so you do not have
to normalize it. If you need the original text, use [Span](#spans).

To ignore case only in some places, use a regular expression with `(?i)`, or the
combinator `StringCI`. The regular expression yields the text as it was written:

<!-- example ExampleStringCI -->
```go
// Only the keyword ignores case, and the regexp shows what was written.
p := insta.Must(insta.NewFromGrammar(insta.Grammar{
	{Name: "S", Expr: insta.Cat(insta.StringCI("select"), insta.String(" x "), insta.Regexp("(?i)from"))},
}))
fmt.Println(p.Parse("Select x From"))
_, err := p.Parse("Select X From")
fmt.Println(err)
```

```text
[:S "select" " x " "From"] <nil>
parse error at line 1, column 7: expected " x "
```
<!-- end -->

## Automatic whitespace

In many languages, whitespace is allowed between any two tokens. Mentioning it
everywhere clutters the grammar. `WithAutoWhitespace` does this for you:

<!-- example ExampleWithAutoWhitespace -->
```go
p := insta.MustNew(`
	sentence = token+
	<token>  = word | number
	word     = #'[a-zA-Z]+'
	number   = #'[0-9]+'`, insta.WithAutoWhitespace(insta.StandardWhitespace()))
fmt.Println(p.Parse(" abc 123   45 de "))
fmt.Println(p.Parse(" abc 123   45 de ", insta.Unhide(insta.UnhideContent)))
fmt.Println(p)
```

```text
[:sentence [:word "abc"] [:number "123"] [:number "45"] [:word "de"]] <nil>
[:sentence [:word " " "abc"] [:number " " "123"] [:number "   " "45"] [:word " " "de"] " "] <nil>
sentence = token+ <whitespace?>
<token> = word | number
word = <whitespace?> #"[a-zA-Z]+"
number = <whitespace?> #"[0-9]+"
<whitespace> = #"\s+"
```
<!-- end -->

As the printed grammar shows, the option inserts hidden, optional whitespace before
every string, regular expression or other token, and at the end of the start rule.

The argument is a parser that defines what whitespace is. `StandardWhitespace()`
stands for `whitespace = #'\s+'`. `CommaWhitespace()` includes commas, as Clojure
does:

<!-- example ExampleCommaWhitespace -->
```go
p := insta.MustNew(`
	vector = <'['> number* <']'>
	number = #'[0-9]+'`, insta.WithAutoWhitespace(insta.CommaWhitespace()))
fmt.Println(p.Parse("[1, 2 3,,4]"))
```

```text
[:vector [:number "1"] [:number "2"] [:number "3"] [:number "4"]] <nil>
```
<!-- end -->

Comments are often treated like whitespace. A parser of your own can do that:

<!-- example ExampleWithAutoWhitespace_comments -->
```go
// The whitespace parser has to match everything that may stand between
// two tokens at once, hence the repetition.
space := insta.MustNew(`
	space   = (#'\s+' | comment)+
	comment = '(*' (comment | !'*)' !'(*' #'(?s).')* '*)'`)
p := insta.MustNew(`
	sentence = word+
	word     = #'[a-zA-Z]+'`, insta.WithAutoWhitespace(space))
fmt.Println(p.Parse("abc (* one *) (* (* two *) *) def"))
```

```text
[:sentence [:word "abc"] [:word "def"]] <nil>
```
<!-- end -->

Some advice for using this option:

- The whitespace parser is applied at most once between two tokens, so it has to
  match all whitespace there. It should not match the empty string, which only adds
  ambiguity.
- Its rules are added to the grammar, and replace rules of the same name. Choose
  names that the grammar does not use.
- Whitespace is only optional. `'if' identifier` also matches `iffy`, so use
  `#'if\b'` for keywords.
- Tokens have to be single strings or regular expressions. A rule like
  `word = letter+` would allow whitespace between the letters.
- A regular expression that can match whitespace at its beginning, like `#'.*'`,
  leads to an ambiguity.

The whitespace before a token is part of the rule that contains the token, although
it is hidden. Therefore the span of a node can start with whitespace:

<!-- example ExampleWithAutoWhitespace_spans -->
```go
p := insta.MustNew(`
	words = word+
	word  = #'[a-z]+'`, insta.WithAutoWhitespace(insta.StandardWhitespace()))
text := "abc  def"
tree, _ := p.Parse(text)
for n := range tree.Nodes() {
	start, end, _ := n.Span()
	// The skipped whitespace belongs to the rule. The token itself is
	// at the end.
	token := end - len(n.Text())
	fmt.Printf("%q %q\n", text[start:end], text[token:end])
}
```

```text
"abc" "abc"
"  def" "def"
```
<!-- end -->

For error messages, `End` is the more precise position. The
[config example](../examples/config/main.go) computes the start of a token from it.

## Generating code

`New` parses the grammar every time the program starts. The tool `insta-gen` moves
this step to build time. It turns a grammar file into a Go file that builds the same
parser from combinators. Mistakes in the grammar then surface when the code is
generated. The tool is meant for `go generate`:

`//go:generate go run github.com/pgdad/insta-go/cmd/insta-gen -grammar query.ebnf -var queryParser -out query_parser.go -whitespace standard`

From this grammar

<!-- file examples/codegen/query.ebnf -->
```ebnf
query     = condition (<'and'> condition)*
condition = field operator value
field     = #'[a-z]+'
operator  = '=' | '<' | '>'
value     = #'[0-9]+'
```
<!-- end -->

it generates this file:

<!-- file examples/codegen/query_parser.go -->
```go
// Code generated by insta-gen; DO NOT EDIT.

package main

import insta "github.com/pgdad/insta-go"

// queryParser is a parser for the grammar in "query.ebnf".
var queryParser = insta.Must(insta.NewFromGrammar(insta.Grammar{
	{Name: "query", Expr: insta.Cat(insta.NT("condition"), insta.Star(insta.Cat(insta.Hide(insta.String("and")), insta.NT("condition"))))},
	{Name: "condition", Expr: insta.Cat(insta.NT("field"), insta.NT("operator"), insta.NT("value"))},
	{Name: "field", Expr: insta.Regexp("[a-z]+")},
	{Name: "operator", Expr: insta.Alt(insta.String("="), insta.String("<"), insta.String(">"))},
	{Name: "value", Expr: insta.Regexp("[0-9]+")},
}, insta.WithAutoWhitespace(insta.StandardWhitespace())))
```
<!-- end -->

The variable `queryParser` is used like any other parser, as the
[codegen example](../examples/codegen/main.go) shows. These are the flags:

| Flag | Meaning |
|---|---|
| `-grammar file` | the grammar, required |
| `-var name` | the variable to declare, required |
| `-out file` | the file to write; the default is standard output |
| `-package name` | the package; the default is the one `go generate` runs in |
| `-format ebnf\|abnf` | the notation; the default is `abnf` for files ending in `.abnf`, otherwise `ebnf` |
| `-output hiccup\|enlive` | like `WithOutputFormat` |
| `-start rule` | like `WithStart` |
| `-string-ci` | like `WithStringCI`; also `-string-ci=false` |
| `-namespaced` | like `WithNamespacedRules` |
| `-uppercase-rules` | like `WithUppercaseRules` |
| `-whitespace standard\|comma` | like `WithAutoWhitespace` |

The generated code relies on the verb `%#v`, which prints any expression as Go code.
You can use this for generators of your own. Only `Match` tokens cannot be printed
this way.

<!-- example ExampleExpr_GoString -->
```go
e := insta.Must(insta.EBNFExpr(`'a' B* | <#'\d+'>`))
fmt.Printf("%#v\n", e)
```

```text
insta.Alt(insta.Cat(insta.String("a"), insta.Star(insta.NT("B"))), insta.Hide(insta.Regexp("\\d+")))
```
<!-- end -->

## Tracing

`Trace` logs the steps of the parser. This helps to understand why a text does not
match, or why a parse takes so long:

<!-- example ExampleTrace -->
```go
p := insta.MustNew(`S = 'a'+ 'b'`)
_, err := p.Parse("ab", insta.Trace(os.Stdout))
if err != nil {
	panic(err)
}
```

```text
Initiating full parse: S at index 0 (ab)
Initiating full parse: "a"+ "b" at index 0 (ab)
Initiating parse: "a"+ at index 0 (ab)
Initiating parse: "a" at index 0 (ab)
Result for "a" at index 0 (ab) => ("a")
Result for "a"+ at index 0 (ab) => ("a")
Initiating full parse: "b" at index 1 (b)
Result for "b" at index 1 (b) => ("b")
Result for "a"+ "b" at index 0 (ab) => ("a" "b")
Result for S at index 0 (ab) => ([:S "a" "b"])
Successful parse.
```
<!-- end -->

Each line names an expression, a byte offset and the text found there. The lines mean
the following:

- *Initiating parse*: the parser starts to look for matches of an expression at a
  position. The results are remembered, so this is not repeated when another rule
  needs the same expression at the same position.
- *Initiating full parse*: the same, but only matches that extend to the end of the
  text are of interest.
- *Result for*: the expression matches, with this content.
- *No result for*: it does not match.
- *Exhausted results for*: there are no further matches. Now it is certain that a
  negative lookahead succeeds, or it is the turn of the second alternative of an
  ordered choice.

The steps of independent alternatives can be interleaved. Traces get long quickly, so
use a short text and, if possible, `Start` to look at a single rule. Without the
option, tracing costs next to nothing.

## Performance

The parser is a generalized LL parser. For grammars that do not need much lookahead,
which includes most practical ones, the time grows linearly with the length of the
text. Ambiguity makes it slower, but does not break it.

Such generality has its price: a hand-written parser is faster and needs less
memory. The parser remembers the results for all positions of the text until the
parse is finished. If you need more speed, try the following:

1. **Use regular expressions for whole tokens.** `#'[a-z]+'` is one step.
   `#'[a-z]'+` is several steps per character. The same goes for whitespace:
   `#'\s*'` rather than `#'\s'*`.
2. **Remove ambiguity**, also in hidden parts. See [Ambiguity](#ambiguity) for how to
   find it.
3. **Decide early.** Even if there is only one parse in the end, the parser may have
   to pursue several possibilities for a long time. `ParseAll` with `Partial` shows
   how many ways a rule has to match a piece of text.
4. **Prefer `*` and `+` to recursion** for simple repetitions.
5. **Prefer strings to regular expressions** for fixed text: `'apple'`, not
   `#'apple'`.
6. **Parse small pieces.** If the text consists of independent records, parse them one
   at a time:

<!-- example ExampleParser_records -->
```go
// One small parse per line, instead of one large parse.
p := insta.MustNew(`
	record = field (<','> field)*
	field  = #'[^,]*'`)
var input io.Reader = strings.NewReader("a,b\nc,,d\n")
lines := bufio.NewScanner(input)
for n := 1; lines.Scan(); n++ {
	tree, err := p.Parse(lines.Text())
	if err != nil {
		panic(err)
	}
	insta.AddLineColumnFrom(tree, lines.Text(), n, 1)
	fmt.Println(tree.Start.Line, tree)
}
```

```text
1 [:record [:field "a"] [:field "b"]]
2 [:record [:field "c"] [:field ""] [:field "d"]]
```
<!-- end -->

## Saving memory

If splitting the text beforehand is not possible, `OptimizeMemory` may help. It
applies if the start rule ends in a repetition, as in `log = entry+` or
`log = header entry+`. The parser then handles one entry at a time, and forgets the
details as soon as it has found the beginning of the next one:

<!-- example ExampleOptimizeMemory -->
```go
p := insta.MustNew(`
	log   = entry+
	entry = level <' '> text <'\n'>
	level = 'INFO' | 'WARN'
	text  = #'.*'`)
log := strings.Repeat("INFO all is well\nWARN or is it\n", 5000)
tree, err := p.Parse(log, insta.OptimizeMemory())
if err != nil {
	panic(err)
}
fmt.Println(len(tree.Children), tree.Children[1])
```

```text
10000 [:entry [:level "WARN"] [:text "or is it"]]
```
<!-- end -->

If this does not work out, because of an error in the text or because it takes more
than one entry to decide what is right, the parser starts over in the normal way. So
the option is safe to try, but does not save memory for texts with errors. If the
grammar is ambiguous, you may get another tree than without it. The option has no
effect together with `Total` or `Partial`.

## Concurrency

A `Parser` does not change after it was built. Any number of goroutines can use it at
the same time, without locking:

<!-- example ExampleParser_concurrent -->
```go
p := insta.MustNew(`sum = number (<'+'> number)*; number = #'[0-9]+'`)
texts := []string{"1", "1+2", "1+2+3"}
trees := make([]*insta.Node, len(texts))

var wg sync.WaitGroup
for i, text := range texts {
	wg.Go(func() { trees[i], _ = p.Parse(text) })
}
wg.Wait()
for _, tree := range trees {
	fmt.Println(tree)
}
```

```text
[:sum [:number "1"]]
[:sum [:number "1"] [:number "2"]]
[:sum [:number "1"] [:number "2"] [:number "3"]]
```
<!-- end -->

The same holds for grammars and expressions. Trees are ordinary data. Several
goroutines may read the same tree, but `AddLineColumn` modifies it.
