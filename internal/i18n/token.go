package i18n

import (
	"errors"
	"fmt"
	"strings"
)

// Path is where a token sits in a file: the keys from the top-level object
// down, with array indexes as decimal strings ("steps", "0"). A key that
// contains dots is one segment (SPEC §9.4).
type Path []string

// sep joins path segments in an ID. It cannot appear in a key that a
// person would write.
const sep = "\x1f"

// ID is a string that identifies the path, for maps and for the frontend.
func (p Path) ID() string { return strings.Join(p, sep) }

// ParseID turns an ID back into a path.
func ParseID(id string) Path {
	if id == "" {
		return Path{}
	}
	return strings.Split(id, sep)
}

// Dotted is the path as i18next resolves it with keySeparator ".":
// segments joined with dots.
func (p Path) Dotted() string { return strings.Join(p, ".") }

// Parent is the path without its last segment.
func (p Path) Parent() Path {
	if len(p) == 0 {
		return p
	}
	return p[:len(p)-1]
}

// Last is the last segment, or "" for the root.
func (p Path) Last() string {
	if len(p) == 0 {
		return ""
	}
	return p[len(p)-1]
}

// Child returns p with key appended, without sharing p's backing array.
func (p Path) Child(key string) Path {
	out := make(Path, len(p)+1)
	copy(out, p)
	out[len(p)] = key
	return out
}

// Leaf is one token of a file: a string, a null or an invalid value.
type Leaf struct {
	Path Path
	Node *Node
}

// Leaves lists the tokens of a tree in file order. Objects and arrays are
// not tokens; their elements are (SPEC §9.3).
func Leaves(root *Node) []Leaf {
	var out []Leaf
	var walk func(n *Node, p Path)
	walk = func(n *Node, p Path) {
		switch n.Kind {
		case KindObject:
			for _, m := range n.Members {
				walk(m.Value, p.Child(m.Key))
			}
		case KindArray:
			for i, k := range n.Keys() {
				walk(n.Items[i], p.Child(k))
			}
		default:
			out = append(out, Leaf{Path: p, Node: n})
		}
	}
	if root != nil {
		walk(root, Path{})
	}
	return out
}

// LeafMap is Leaves keyed by path ID.
func LeafMap(root *Node) map[string]*Node {
	m := map[string]*Node{}
	for _, l := range Leaves(root) {
		m[l.Path.ID()] = l.Node
	}
	return m
}

// Lookup returns the node at p, or nil.
func Lookup(root *Node, p Path) *Node {
	n := root
	for _, k := range p {
		n = n.Get(k)
		if n == nil {
			return nil
		}
	}
	return n
}

// ErrPathBlocked is a value standing where SetAt needs an object or an
// array: setting "home.title" when "home" is a string.
var ErrPathBlocked = errors.New("a value is in the way of the key")

// SetAt puts v at p in root, creating the objects and arrays on the way.
// Where a container is missing, shape (normally the primary file) says
// whether it is an object or an array; without a shape it is an object. A
// string, null or invalid value in the way is not replaced: that is
// ErrPathBlocked.
func SetAt(root *Node, p Path, v *Node, shape *Node) error {
	if len(p) == 0 {
		return fmt.Errorf("%w: empty path", ErrPathBlocked)
	}
	n := root
	for i, k := range p {
		if shape != nil {
			shape = shape.Get(k)
		}
		if i == len(p)-1 {
			return n.Set(k, v)
		}
		next := n.Get(k)
		switch {
		case next == nil:
			next = NewObject()
			if shape != nil && shape.Kind == KindArray {
				next = &Node{Kind: KindArray, Items: []*Node{}}
			}
			if err := n.Set(k, next); err != nil {
				return err
			}
		case !next.IsContainer():
			return fmt.Errorf("%w: %s", ErrPathBlocked, p[:i+1].Dotted())
		}
		n = next
	}
	return nil
}

// DeleteAt removes the token or node at p and then every object or array
// on the way that it left empty. It reports whether anything was removed.
func DeleteAt(root *Node, p Path) bool {
	if len(p) == 0 {
		return false
	}
	parent := Lookup(root, p.Parent())
	if !parent.Delete(p.Last()) {
		return false
	}
	for q := p.Parent(); len(q) > 0; q = q.Parent() {
		n := Lookup(root, q)
		if n == nil || len(n.Members) > 0 || len(n.Items) > 0 {
			break
		}
		Lookup(root, q.Parent()).Delete(q.Last())
	}
	return true
}

// Collision is a flat dotted key and a nested path that i18next resolves
// to the same key in one file (SPEC §9.4).
type Collision struct {
	// Key is the resolved key, e.g. "home.title".
	Key string
	// Paths are the colliding token paths, in file order.
	Paths []Path
}

// Collisions finds the dotted/nested collisions of a file read with
// keySeparator ".": two tokens whose paths join to the same dotted key.
// With literal dots there are none, so callers only ask in "." mode.
func Collisions(root *Node) []Collision {
	byKey := map[string][]Path{}
	var order []string
	for _, l := range Leaves(root) {
		k := l.Path.Dotted()
		if _, ok := byKey[k]; !ok {
			order = append(order, k)
		}
		byKey[k] = append(byKey[k], l.Path)
	}
	var out []Collision
	for _, k := range order {
		if ps := byKey[k]; len(ps) > 1 {
			out = append(out, Collision{Key: k, Paths: ps})
		}
	}
	return out
}
