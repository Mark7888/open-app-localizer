package i18n

import (
	"bytes"
	"encoding/json"
	"strings"
)

// Format is how a project's files are laid out on disk. It is detected from
// the primary file and used for every file OAL writes in the project
// (SPEC §9.7).
type Format struct {
	// Indent is one level of indentation: some spaces or a tab.
	Indent string `json:"indent"`
	// FinalNewline is a newline after the closing brace.
	FinalNewline bool `json:"finalNewline"`
}

// DefaultFormat is used when there is no primary file to learn from: two
// spaces and a final newline, like most editors write JSON.
var DefaultFormat = Format{Indent: "  ", FinalNewline: true}

// DetectFormat learns the indentation and final newline of a JSON file:
// the leading whitespace of the first indented line is one level. A file
// written on one line keeps the default indentation.
func DetectFormat(b []byte) Format {
	f := DefaultFormat
	if len(bytes.TrimSpace(b)) == 0 {
		return f
	}
	f.FinalNewline = bytes.HasSuffix(b, []byte("\n"))
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSuffix(line, "\r")
		trimmed := strings.TrimLeft(line, " \t")
		if trimmed == "" || trimmed == line {
			continue
		}
		ws := line[:len(line)-len(trimmed)]
		if strings.HasPrefix(ws, "\t") {
			f.Indent = "\t"
		} else {
			f.Indent = strings.Repeat(" ", len(ws)-len(strings.TrimLeft(ws, " ")))
		}
		break
	}
	return f
}

// Marshal writes a tree as JSON in format f: keys in tree order,
// non-ASCII as is and no HTML escaping, so "Größe" and "<b>" stay readable
// (SPEC §9.7). Empty objects and arrays are written as {} and [].
func Marshal(n *Node, f Format) []byte {
	var b bytes.Buffer
	writeNode(&b, n, f.Indent, 0)
	if f.FinalNewline {
		b.WriteByte('\n')
	}
	return b.Bytes()
}

func writeNode(b *bytes.Buffer, n *Node, indent string, depth int) {
	if n == nil {
		b.WriteString("null")
		return
	}
	switch n.Kind {
	case KindString:
		writeString(b, n.Str)
	case KindNull:
		b.WriteString("null")
	case KindInvalid:
		b.WriteString(n.Str)
	case KindObject:
		if len(n.Members) == 0 {
			b.WriteString("{}")
			return
		}
		b.WriteByte('{')
		for i, m := range n.Members {
			if i > 0 {
				b.WriteByte(',')
			}
			newline(b, indent, depth+1)
			writeString(b, m.Key)
			b.WriteString(": ")
			writeNode(b, m.Value, indent, depth+1)
		}
		newline(b, indent, depth)
		b.WriteByte('}')
	case KindArray:
		if len(n.Items) == 0 {
			b.WriteString("[]")
			return
		}
		b.WriteByte('[')
		for i, it := range n.Items {
			if i > 0 {
				b.WriteByte(',')
			}
			newline(b, indent, depth+1)
			writeNode(b, it, indent, depth+1)
		}
		newline(b, indent, depth)
		b.WriteByte(']')
	}
}

func newline(b *bytes.Buffer, indent string, depth int) {
	b.WriteByte('\n')
	for range depth {
		b.WriteString(indent)
	}
}

func writeString(b *bytes.Buffer, s string) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s) // A string always encodes.
	b.Write(bytes.TrimSuffix(buf.Bytes(), []byte("\n")))
}

// Reorder arranges every object in n in the order of the same object in
// order (normally the primary file), recursively: keys the order has come
// first, in its order; keys it lacks stay after them in their own order
// (SPEC §9.7). Arrays keep their element order, but objects inside them
// are arranged like the element at the same index. n is changed in place.
func Reorder(n, order *Node) {
	if n == nil || order == nil {
		return
	}
	switch {
	case n.Kind == KindObject && order.Kind == KindObject:
		sorted := make([]Member, 0, len(n.Members))
		used := make([]bool, len(n.Members))
		for _, om := range order.Members {
			if i := n.index(om.Key); i >= 0 && !used[i] {
				sorted = append(sorted, n.Members[i])
				used[i] = true
			}
		}
		for i, m := range n.Members {
			if !used[i] {
				sorted = append(sorted, m)
			}
		}
		n.Members = sorted
		for _, m := range n.Members {
			Reorder(m.Value, order.Get(m.Key))
		}
	case n.Kind == KindArray && order.Kind == KindArray:
		for i, it := range n.Items {
			if i < len(order.Items) {
				Reorder(it, order.Items[i])
			}
		}
	}
}
