package insta

import (
	"slices"
	"strings"
	"testing"
)

// failure_test.cljc
func TestMarker(t *testing.T) {
	const line = "\t\ti'm a sample error line with tabs."
	if got, want := marker(line, 16), "\t\t             ^"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	e := &ParseError{
		Pos:      Position{Line: 3, Column: 16},
		LineText: line,
		Expected: []Expectation{{Kind: ExpectString, Value: "A"}},
	}
	want := "Parse error at line 3, column 16:\n" + line + "\n\t\t             ^\nExpected:\n\"A\"\n"
	if got := e.Detail(); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	// A column past the end of the line.
	if got := marker("ab", 9); got != "  ^" {
		t.Errorf("got %q", got)
	}
}

func TestFailurePosition(t *testing.T) {
	p := MustNew("Start = (#'[^x]+' | <'xx'>)+")
	eof := MustNew("Start = #'[^x]+' 'x'")
	for _, tt := range []struct {
		p                    *Parser
		text                 string
		offset, line, column int
		lineText, marker     string
	}{
		{p, "\rxa", 1, 2, 1, "xa", "^"},
		{p, "\nxa", 1, 2, 1, "xa", "^"},
		{p, "\r\nxa", 2, 2, 1, "xa", "^"},
		{p, "a\r\nbxa", 4, 2, 2, "bxa", " ^"},
		{p, "\r\n\r\nxa", 4, 3, 1, "xa", "^"},
		{p, "a\rb\nc\r\nxa", 7, 4, 1, "xa", "^"},
		{eof, "a\r\n", 3, 2, 1, "", "^"},
		{eof, "a\r\nb", 4, 2, 2, "b", " ^"},
		// Not from upstream.
		{eof, "", 0, 1, 1, "", "^"},
		{eof, "é世\tb", 7, 1, 5, "é世\tb", "  \t ^"},
		{p, "é世xa\nb", 5, 1, 3, "é世xa", "  ^"},
		{eof, "a\xffb", 3, 1, 4, "a\xffb", "   ^"},
		{eof, "\n\n\n", 3, 4, 1, "", "^"},
	} {
		e := failureOf(t, tt.p, tt.text)
		if want := (Position{tt.offset, tt.line, tt.column}); e.Pos != want {
			t.Errorf("%q: position %+v, want %+v", tt.text, e.Pos, want)
		}
		if e.LineText != tt.lineText {
			t.Errorf("%q: LineText = %q, want %q", tt.text, e.LineText, tt.lineText)
		}
		lines := strings.Split(e.Detail(), "\n")
		if lines[1] != tt.lineText || lines[2] != tt.marker {
			t.Errorf("%q: detail shows\n%q\n%q\nwant\n%q\n%q", tt.text, lines[1], lines[2], tt.lineText, tt.marker)
		}
	}
}

func TestFailureMessage(t *testing.T) {
	for _, tt := range []struct {
		name, grammar, text string
		want                string   // after the position
		detail              []string // the expectations, sorted
	}{
		{"string", "S = 'a' 'b' 'c'", "ax", `line 1, column 2: expected "b"`, []string{`"b"`}},
		{"string at end", "S = 'a' 'b'", "ax", `line 1, column 2: expected "b" (followed by end-of-string)`,
			[]string{`"b" (followed by end-of-string)`}},
		{"too long", "S = 'a'", "ab", `line 1, column 1: expected "a" (followed by end-of-string)`,
			[]string{`"a" (followed by end-of-string)`}},
		{"regexp", "S = #'[a-z]+' ';'?", "a1", "line 1, column 2: expected ", []string{
			`";" (followed by end-of-string)`, `end-of-string`}},
		{"regexp expected", "S = 'a' #'\\d' 'c'", "ab", `line 1, column 2: expected #"\d"`, []string{`#"\d"`}},
		{"epsilon", "S = ε", "x", "line 1, column 1: expected end-of-string", []string{`end-of-string`}},
		{"negation", "S = !'a' #'.'", "a", `line 1, column 1: expected NOT "a"`, []string{`NOT "a"`}},
		{"negation again", "S = !A #'.' | A 'b'; A = 'a'", "ac", `line 1, column 2: expected "b" (followed by end-of-string)`,
			[]string{`"b" (followed by end-of-string)`}},
		{"lookahead at end", "S = 'a' &'b'", "ab", `line 1, column 2: expected end-of-string`, []string{`end-of-string`}},
		{"no duplicates", "S = A 'x' | B 'x' | 'a' 'x'; A = 'a'; B = 'a'", "ay",
			`line 1, column 2: expected "x" (followed by end-of-string)`, []string{`"x" (followed by end-of-string)`}},
		{"furthest wins", "S = 'a' 'b' 'c' 'd' | 'a' 'x' 'y'", "abz", `line 1, column 3: expected "c"`, []string{`"c"`}},
		{"second line", "S = (#'\\w+' <'\\n'>)*", "ab\ncd\n!", `line 3, column 1: expected #"\w+"`, []string{`#"\w+"`}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := failureOf(t, MustNew(tt.grammar), tt.text)
			if got := e.Error(); !strings.HasPrefix(got, "parse error at "+tt.want) || len(tt.detail) == 1 && got != "parse error at "+tt.want {
				t.Errorf("got error %q, want %q", got, tt.want)
			}
			heading := "Expected:"
			if len(tt.detail) > 1 {
				heading = "Expected one of:"
			}
			lines := strings.Split(strings.TrimSuffix(e.Detail(), "\n"), "\n")
			if lines[3] != heading {
				t.Errorf("got heading %q, want %q", lines[3], heading)
			}
			if got := slices.Sorted(slices.Values(lines[4:])); !slices.Equal(got, tt.detail) {
				t.Errorf("got expectations %q, want %q", got, tt.detail)
			}
		})
	}
}

func TestFailureList(t *testing.T) {
	// Expectations that include the end of the text come first.
	p := grammarOf(t, Rule{"S", Cat(String("("), Alt(
		Cat(CharRange('0', '9'), String(")")),
		Cat(StringCI("x"), String(")")),
		Match("token", MatcherFunc(func(string) (int, bool) { return 0, false }))))})
	e := failureOf(t, p, "(?")
	want := []Expectation{
		{ExpectToken, "token", true},
		{ExpectString, "x", false},
		{ExpectChar, "%x0030-0039", false},
	}
	got := slices.Clone(e.Expected)
	if len(got) == 0 || got[0] != want[0] {
		t.Errorf("got %+v, want %+v first", got, want[0])
	}
	key := func(a, b Expectation) int { return strings.Compare(a.Value, b.Value) }
	slices.SortFunc(got, key)
	slices.SortFunc(want, key)
	if !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}

	e = &ParseError{Pos: Position{Line: 1, Column: 1}}
	if got, want := e.Error(), "parse error at line 1, column 1"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, want := e.Detail(), "Parse error at line 1, column 1:\n\n^\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	e.Expected = []Expectation{{Kind: ExpectString, Value: "a"}, {Kind: ExpectEOF}, {Kind: ExpectNot, Value: "b c"}}
	if got, want := e.Error(), `parse error at line 1, column 1: expected "a", end-of-string or NOT b c`; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestTotal(t *testing.T) {
	const F = ":" + FailureTag
	for _, tt := range []struct {
		grammar, text string
		want          []string
	}{
		{"S = 'a'+", "aabb", []string{`[:S "a" "a" [` + F + ` "bb"]]`}},
		{"S = 'a'+", "", []string{`[:S]`}}, // there is no unparsable text
		{"S = 'a'+", "b", []string{`[:S [` + F + ` "b"]]`}},
		{"S = AB*; AB = A B; A = 'a'+; B = 'b'+", "aaaaabbbaacabb", []string{
			`[:S [:AB [:A "a" "a" "a" "a" "a"] [:B "b" "b" "b"]] [:AB [:A "a" "a"] [:B [` + F + ` "cabb"]]]]`,
			`[:S [:AB [:A "a" "a" "a" "a" "a"] [:B "b" "b" "b"]] [:AB [:A "a" "a" [` + F + ` "cabb"]]]]`}},
		{"<S> = 'a' 'b'", "ax", []string{`("a" [` + F + ` "x"])`}},
		{"S = 'a' <'b'>", "ax", []string{`[:S "a"]`}},
		{"S = ε", "x", []string{`[:S [` + F + ` "x"]]`}},
		{"S = 'a' !'b' 'c'?", "ab", []string{`[:S "a" [` + F + ` "b"]]`, `[:S "a"]`}},
	} {
		p := MustNew(tt.grammar)
		tree, err := p.Parse(tt.text, Total())
		if tree == nil {
			t.Errorf("%s on %q: no tree", p, tt.text)
			continue
		}
		if !slices.Contains(tt.want, tree.String()) {
			t.Errorf("%s on %q:\ngot  %s\nwant %s", p, tt.text, tree, strings.Join(tt.want, "\n  or "))
		}
		// The error is the same as without the option.
		if plain := failureOf(t, p, tt.text); err == nil || err.Error() != plain.Error() {
			t.Errorf("%s on %q: got error %v, want %v", p, tt.text, err, plain)
		}
		for tree, err := range p.Parses(tt.text, Total()) {
			if tree == nil || err == nil {
				t.Errorf("%s on %q: got tree %v and error %v, want both", p, tt.text, tree, err)
			}
			break
		}
	}
	// It does nothing if the text matches.
	wantParses(t, MustNew("S = 'a'+"), "aa", []ParseOption{Total()}, `[:S "a" "a"]`)
	p := coreParser(t, "eat-a", WithOutputFormat(Enlive))
	tree, _ := p.Parse("aabb", Total())
	if want := `{:tag :Aeater, :content ("a" "a" {:tag :instaparse/failure, :content ("bb")})}`; tree.String() != want {
		t.Errorf("got  %s\nwant %s", tree, want)
	}
	// Left recursion without a base case has no failure to replace.
	tree, err := MustNew("S = S 'a'").Parse("aa", Total())
	if want := `[:S [` + F + ` "aa"]]`; err == nil || tree.String() != want {
		t.Errorf("got %s, error %v; want %s and an error", tree, err, want)
	}
	if want := "([0 2] ([0 2] \"aa\"))"; spans(tree) != want {
		t.Errorf("got spans %s, want %s", spans(tree), want)
	}
}
