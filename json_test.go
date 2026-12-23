package insta_test

import (
	"encoding/json"
	"strings"
	"testing"

	insta "github.com/pgdad/insta-go"
)

func TestMarshalJSON(t *testing.T) {
	parsed := func(grammar, text string, f insta.OutputFormat) *insta.Node {
		return mustParse(t, insta.MustNew(grammar, insta.WithOutputFormat(f)), text)
	}
	transformed := func(n *insta.Node, funcs map[string]insta.TransformFunc) *insta.Node {
		v, err := insta.Transform(n, funcs)
		if err != nil {
			t.Fatal(err)
		}
		return v.(*insta.Node)
	}
	const (
		ab       = `S = A B; A = 'a'; B = eps`
		rootless = `<S> = 'x' A; A = 'a'`
	)
	toNumber := map[string]insta.TransformFunc{"A": func([]any) (any, error) { return 1.5, nil }}
	newNode := map[string]insta.TransformFunc{
		"A": func([]any) (any, error) { return insta.NewNode("N", insta.NewNode("M")), nil }}

	tests := []struct {
		name string
		tree *insta.Node
		want string
	}{
		{"nil", nil, `null`},
		{"hiccup", parsed(ab, "a", insta.Hiccup), `["S",["A","a"],["B"]]`},
		{"hiccup rootless", parsed(rootless, "xa", insta.Hiccup), `["x",["A","a"]]`},
		{"hiccup empty rootless", parsed(`<S> = eps`, "", insta.Hiccup), `[]`},
		{"enlive", parsed(ab, "a", insta.Enlive),
			`{"tag":"S","content":[{"tag":"A","content":["a"],"start":0,"end":1},` +
				`{"tag":"B","content":[],"start":1,"end":1}],"start":0,"end":1}`},
		{"enlive rootless", parsed(rootless, "xa", insta.Enlive),
			`["x",{"tag":"A","content":["a"],"start":1,"end":2}]`},
		{"enlive value", transformed(parsed(ab, "a", insta.Enlive), toNumber),
			`{"tag":"S","content":[1.5,{"tag":"B","content":[],"start":1,"end":1}],"start":0,"end":1}`},
		{"enlive without span", transformed(parsed(`S = A; A = 'a'`, "a", insta.Enlive), newNode),
			`{"tag":"S","content":[{"tag":"N","content":[{"tag":"M","content":[]}],"start":0,"end":1}],"start":0,"end":1}`},
		{"values", insta.NewNode("S", nil, true, (*insta.Node)(nil), []any{insta.NewNode("A")}),
			`["S",null,true,null,[["A"]]]`},
		{"escapes", insta.NewNode("a\"b", "\n\\é"), `["a\"b","\n\\é"]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for name, marshal := range map[string]func() ([]byte, error){
				"MarshalJSON":  tt.tree.MarshalJSON,
				"json.Marshal": func() ([]byte, error) { return json.Marshal(tt.tree) },
			} {
				got, err := marshal()
				if err != nil || string(got) != tt.want {
					t.Errorf("%s: got  %s, %v\nwant %s", name, got, err, tt.want)
				}
			}
		})
	}
}

func TestMarshalJSONEscapesHTMLOnRequest(t *testing.T) {
	n := insta.NewNode("S", "<&>")
	if got, err := n.MarshalJSON(); err != nil || string(got) != `["S","<&>"]` {
		t.Errorf("MarshalJSON: got %s, %v", got, err)
	}
	if got, err := json.Marshal(n); err != nil || string(got) != `["S","\u003c\u0026\u003e"]` {
		t.Errorf("json.Marshal: got %s, %v", got, err)
	}
}

func TestMarshalJSONError(t *testing.T) {
	tree := insta.NewNode("S", insta.NewNode("A", make(chan int)))
	if got, err := tree.MarshalJSON(); err == nil || got != nil {
		t.Errorf("got %s, %v; want an error", got, err)
	}
}

func TestMarshalJSONDeepTree(t *testing.T) {
	tree, _ := deepTree(t)
	got, err := tree.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Repeat(`["S","a",`, deep) + `["S"]` + strings.Repeat("]", deep)
	if string(got) != want {
		t.Errorf("wrong result of length %d, want %d", len(got), len(want))
	}
	// Documented behavior of package json.
	if _, err := json.Marshal(tree); err == nil {
		t.Error("json.Marshal accepts deep trees; update the documentation")
	}
}
