package i18n

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
)

// Kind is the kind of a JSON value in a language file (SPEC §9.3).
type Kind uint8

// The kinds of value.
const (
	// KindString is a translatable token.
	KindString Kind = iota
	// KindNull is a missing value that needs a translation (SPEC §10.4).
	KindNull
	// KindObject is a tree node with keys in file order.
	KindObject
	// KindArray is a tree node whose elements are tokens "0", "1", ….
	KindArray
	// KindInvalid is a number or boolean: not part of the format, an error
	// that blocks Apply. Its literal text is kept so a write does not lose
	// it.
	KindInvalid
)

// String names the kind as the frontend sees it.
func (k Kind) String() string {
	switch k {
	case KindString:
		return "string"
	case KindNull:
		return "null"
	case KindObject:
		return "object"
	case KindArray:
		return "array"
	case KindInvalid:
		return "invalid"
	}
	return "unknown"
}

// Node is one value of a language or snapshot file. Objects keep their keys
// in file order; that order is what OAL writes back (SPEC §9.7).
type Node struct {
	Kind Kind
	// Str is the value of a string, or the literal text of an invalid
	// value (a number or boolean).
	Str string
	// Members are an object's keys and values, in order.
	Members []Member
	// Items are an array's elements.
	Items []*Node
}

// Member is one key of an object.
type Member struct {
	Key   string
	Value *Node
}

// NewObject returns an empty object.
func NewObject() *Node { return &Node{Kind: KindObject} }

// NewString returns a string value.
func NewString(s string) *Node { return &Node{Kind: KindString, Str: s} }

// NewNull returns a null value.
func NewNull() *Node { return &Node{Kind: KindNull} }

// IsContainer reports whether n is an object or an array.
func (n *Node) IsContainer() bool {
	return n != nil && (n.Kind == KindObject || n.Kind == KindArray)
}

// Get returns the child named key: an object member, or an array element
// when key is its index. It is nil when there is none.
func (n *Node) Get(key string) *Node {
	if n == nil {
		return nil
	}
	switch n.Kind {
	case KindObject:
		if i := n.index(key); i >= 0 {
			return n.Members[i].Value
		}
	case KindArray:
		if i, ok := arrayIndex(key); ok && i < len(n.Items) {
			return n.Items[i]
		}
	}
	return nil
}

func (n *Node) index(key string) int {
	return slices.IndexFunc(n.Members, func(m Member) bool { return m.Key == key })
}

// Keys returns the names of n's children in order: an object's keys, or an
// array's indexes.
func (n *Node) Keys() []string {
	if n == nil {
		return nil
	}
	switch n.Kind {
	case KindObject:
		out := make([]string, len(n.Members))
		for i, m := range n.Members {
			out[i] = m.Key
		}
		return out
	case KindArray:
		out := make([]string, len(n.Items))
		for i := range n.Items {
			out[i] = strconv.Itoa(i)
		}
		return out
	}
	return nil
}

// Set puts v under key, keeping the key's position when it exists and
// appending it otherwise. On an array, key must be an index no greater than
// the length; setting the index equal to the length appends.
func (n *Node) Set(key string, v *Node) error {
	switch n.Kind {
	case KindObject:
		if i := n.index(key); i >= 0 {
			n.Members[i].Value = v
			return nil
		}
		n.Members = append(n.Members, Member{Key: key, Value: v})
		return nil
	case KindArray:
		i, ok := arrayIndex(key)
		switch {
		case !ok:
			return fmt.Errorf("%q is not an array index", key)
		case i < len(n.Items):
			n.Items[i] = v
		default:
			// Gaps are filled with null: missing elements, to translate.
			for len(n.Items) < i {
				n.Items = append(n.Items, NewNull())
			}
			n.Items = append(n.Items, v)
		}
		return nil
	}
	return fmt.Errorf("cannot set %q on a %s", key, n.Kind)
}

// Delete removes key and reports whether it was there. Removing an array
// element shifts the elements after it.
func (n *Node) Delete(key string) bool {
	if n == nil {
		return false
	}
	switch n.Kind {
	case KindObject:
		if i := n.index(key); i >= 0 {
			n.Members = slices.Delete(n.Members, i, i+1)
			return true
		}
	case KindArray:
		if i, ok := arrayIndex(key); ok && i < len(n.Items) {
			n.Items = slices.Delete(n.Items, i, i+1)
			return true
		}
	}
	return false
}

// Clone returns a deep copy of n.
func (n *Node) Clone() *Node {
	if n == nil {
		return nil
	}
	c := &Node{Kind: n.Kind, Str: n.Str}
	if n.Members != nil {
		c.Members = make([]Member, len(n.Members))
		for i, m := range n.Members {
			c.Members[i] = Member{Key: m.Key, Value: m.Value.Clone()}
		}
	}
	if n.Items != nil {
		c.Items = make([]*Node, len(n.Items))
		for i, it := range n.Items {
			c.Items[i] = it.Clone()
		}
	}
	return c
}

// Equal reports whether a and b hold the same values in the same order.
func Equal(a, b *Node) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.Kind != b.Kind || a.Str != b.Str || len(a.Members) != len(b.Members) || len(a.Items) != len(b.Items) {
		return false
	}
	for i := range a.Members {
		if a.Members[i].Key != b.Members[i].Key || !Equal(a.Members[i].Value, b.Members[i].Value) {
			return false
		}
	}
	for i := range a.Items {
		if !Equal(a.Items[i], b.Items[i]) {
			return false
		}
	}
	return true
}

func arrayIndex(key string) (int, bool) {
	if key == "" || (len(key) > 1 && key[0] == '0') {
		return 0, false
	}
	i, err := strconv.Atoi(key)
	return i, err == nil && i >= 0
}

// ErrSyntax is a file that is not valid JSON, or whose top level is not an
// object. It carries the line and column (SPEC §10.7).
var ErrSyntax = errors.New("invalid JSON")

// SyntaxError says where a file stops being valid JSON.
type SyntaxError struct {
	// Line and Column are 1-based.
	Line, Column int
	Msg          string
}

func (e *SyntaxError) Error() string {
	return fmt.Sprintf("invalid JSON at line %d, column %d: %s", e.Line, e.Column, e.Msg)
}

// Unwrap makes errors.Is(err, ErrSyntax) hold.
func (e *SyntaxError) Unwrap() error { return ErrSyntax }

// Parse reads a language or snapshot file into a tree, keeping key order.
// The top level must be an object. Numbers and booleans are read as
// KindInvalid values, not errors: they are problems in the file (SPEC
// §9.3). When a key appears twice in one object, the last value wins at
// the first key's position, as in JavaScript's JSON.parse.
func Parse(b []byte) (*Node, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	p := parser{dec: dec, src: b}
	tok, err := dec.Token()
	if err != nil {
		return nil, p.syntax(err)
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, p.at(0, "the file must hold a JSON object ({ … })")
	}
	root, err := p.object()
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, p.at(int(dec.InputOffset()), "unexpected content after the top-level object")
		}
		return nil, p.syntax(err)
	}
	return root, nil
}

type parser struct {
	dec *json.Decoder
	src []byte
}

func (p *parser) value(tok json.Token) (*Node, error) {
	switch v := tok.(type) {
	case json.Delim:
		switch v {
		case '{':
			return p.object()
		case '[':
			return p.array()
		}
		return nil, p.at(int(p.dec.InputOffset()), fmt.Sprintf("unexpected %q", rune(v)))
	case string:
		return NewString(v), nil
	case nil:
		return NewNull(), nil
	case json.Number:
		return &Node{Kind: KindInvalid, Str: v.String()}, nil
	case bool:
		return &Node{Kind: KindInvalid, Str: strconv.FormatBool(v)}, nil
	}
	return nil, p.at(int(p.dec.InputOffset()), "unexpected value")
}

func (p *parser) object() (*Node, error) {
	n := NewObject()
	for p.dec.More() {
		tok, err := p.dec.Token()
		if err != nil {
			return nil, p.syntax(err)
		}
		key, ok := tok.(string)
		if !ok {
			return nil, p.at(int(p.dec.InputOffset()), "expected a key")
		}
		tok, err = p.dec.Token()
		if err != nil {
			return nil, p.syntax(err)
		}
		v, err := p.value(tok)
		if err != nil {
			return nil, err
		}
		_ = n.Set(key, v) // Set on an object cannot fail.
	}
	if _, err := p.dec.Token(); err != nil {
		return nil, p.syntax(err)
	}
	return n, nil
}

func (p *parser) array() (*Node, error) {
	n := &Node{Kind: KindArray, Items: []*Node{}}
	for p.dec.More() {
		tok, err := p.dec.Token()
		if err != nil {
			return nil, p.syntax(err)
		}
		v, err := p.value(tok)
		if err != nil {
			return nil, err
		}
		n.Items = append(n.Items, v)
	}
	if _, err := p.dec.Token(); err != nil {
		return nil, p.syntax(err)
	}
	return n, nil
}

func (p *parser) syntax(err error) error {
	var se *json.SyntaxError
	if errors.As(err, &se) {
		return p.at(int(se.Offset), se.Error())
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return p.at(len(p.src), "the file ends too early")
	}
	return p.at(int(p.dec.InputOffset()), err.Error())
}

// at builds a SyntaxError at byte offset off.
func (p *parser) at(off int, msg string) error {
	off = min(max(off, 0), len(p.src))
	line, col := 1, 1
	for _, c := range p.src[:off] {
		if c == '\n' {
			line, col = line+1, 1
		} else {
			col++
		}
	}
	return &SyntaxError{Line: line, Column: col, Msg: msg}
}
