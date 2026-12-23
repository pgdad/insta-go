package insta

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// MarshalJSON encodes the tree in the output format chosen with
// [WithOutputFormat].
//
// In the [Hiccup] format a node is an array of its tag and its children:
//
//	["tag", child, ...]
//
// In the [Enlive] format it is an object. The byte offsets start and end are
// left out if the node has no position information (see [Node.Span]):
//
//	{"tag": "tag", "content": [child, ...], "start": 0, "end": 5}
//
// In both formats, a node without a tag, which the root of a tree can be, is an
// array of its children. In the Hiccup format such an array looks the same as
// one with a tag if its first child is a string. Use Enlive if that matters.
//
// Children that are not nodes are encoded as by package [encoding/json]. That
// package rejects deeply nested values, such as trees with more than 10000
// levels, when it is given the tree. Calling MarshalJSON directly works for
// them, too.
func (n *Node) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	w := jsonWriter{buf: &b, enc: json.NewEncoder(&b), format: n.formatOf()}
	// Escaping for HTML is up to the caller, json.Marshal for example.
	w.enc.SetEscapeHTML(false)
	if err := w.node(n); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// A jsonWriter writes a whole tree to one buffer. Leaving the nested nodes to
// package json would take quadratic time for deep trees.
type jsonWriter struct {
	buf    *bytes.Buffer
	enc    *json.Encoder // writes to buf
	format OutputFormat
}

func (w *jsonWriter) node(n *Node) error {
	if n == nil {
		w.buf.WriteString("null")
		return nil
	}
	object := w.format == Enlive && n.Tag != ""
	if object {
		w.buf.WriteString(`{"tag":`)
		if err := w.value(n.Tag); err != nil {
			return err
		}
		w.buf.WriteString(`,"content":`)
	}
	w.buf.WriteByte('[')
	sep := false
	if !object && n.Tag != "" {
		if err := w.value(n.Tag); err != nil {
			return err
		}
		sep = true
	}
	for _, c := range n.Children {
		if sep {
			w.buf.WriteByte(',')
		}
		sep = true
		if err := w.value(c); err != nil {
			return err
		}
	}
	w.buf.WriteByte(']')
	if !object {
		return nil
	}
	if start, end, ok := n.Span(); ok {
		fmt.Fprintf(w.buf, `,"start":%d,"end":%d`, start, end)
	}
	w.buf.WriteByte('}')
	return nil
}

func (w *jsonWriter) value(v any) error {
	if n, ok := v.(*Node); ok {
		return w.node(n)
	}
	if err := w.enc.Encode(v); err != nil {
		return err
	}
	w.buf.Truncate(w.buf.Len() - 1) // Encode adds a newline
	return nil
}
