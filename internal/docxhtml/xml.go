package docxhtml

// The xml layer keeps raw bytes. Every element remembers the exact start tag it
// had in the file, every text node its exact content, so writing back an
// untouched tree reproduces the part byte for byte. encoding/xml cannot do
// that: it reorders and requotes attributes, drops the original prefixes and
// cannot tell a self-closing tag from an empty one.

import (
	"bytes"
	"fmt"
	"strings"
)

type kind int

const (
	kElement kind = iota
	kText
	kComment
	kPI
	kCDATA
)

type node struct {
	kind      kind
	raw       string // start tag bytes for elements, whole token for text and the rest
	name      string // element name for the end tag
	children  []*node
	parent    *node
	selfClose bool
}

func (n *node) isElement(name string) bool {
	return n != nil && n.kind == kElement && n.name == name
}

// child returns the first element child with that name.
func (n *node) child(name string) *node {
	for _, c := range n.children {
		if c.isElement(name) {
			return c
		}
	}
	return nil
}

// kids returns all element children with that name.
func (n *node) kids(name string) []*node {
	var out []*node
	for _, c := range n.children {
		if c.isElement(name) {
			out = append(out, c)
		}
	}
	return out
}

// text returns the concatenated text of all text children.
func (n *node) text() string {
	var b strings.Builder
	walk(n, func(x *node) bool {
		if x.kind == kText {
			b.WriteString(unescape(x.raw))
		}
		return true
	})
	return b.String()
}

// attr reads an attribute from the raw start tag. Prefixes are part of the
// name, as they are in the file.
func (n *node) attr(name string) (string, bool) {
	raw := n.raw
	i := strings.IndexAny(raw, " \t\r\n")
	if i < 0 {
		return "", false
	}
	rest := raw[i:]
	for {
		rest = strings.TrimLeft(rest, " \t\r\n")
		if rest == "" || rest[0] == '>' || rest[0] == '/' {
			return "", false
		}
		end := strings.IndexAny(rest, "=")
		if end < 0 {
			return "", false
		}
		key := strings.TrimSpace(rest[:end])
		rest = strings.TrimSpace(rest[end+1:])
		if rest == "" || (rest[0] != '"' && rest[0] != '\'') {
			return "", false
		}
		quote := rest[0]
		stop := strings.IndexByte(rest[1:], quote)
		if stop < 0 {
			return "", false
		}
		value := rest[1 : 1+stop]
		if key == name {
			return unescape(value), true
		}
		rest = rest[1+stop+1:]
	}
}

func unescape(s string) string {
	if !strings.ContainsAny(s, "&<") {
		return s
	}
	r := strings.NewReplacer("&lt;", "<", "&gt;", ">", "&quot;", `"`, "&apos;", "'", "&amp;", "&")
	return r.Replace(s)
}

func (n *node) escape(s string) {
	_ = s
}

// scan splits an XML part into nodes without interpreting it.
func scan(src []byte) ([]*node, error) {
	var (
		nodes []*node
		stack []*node
		i     int
	)
	appendNode := func(n *node) {
		if len(stack) == 0 {
			nodes = append(nodes, n)
			return
		}
		parent := stack[len(stack)-1]
		n.parent = parent
		parent.children = append(parent.children, n)
	}
	for i < len(src) {
		if src[i] != '<' {
			j := bytes.IndexByte(src[i:], '<')
			if j < 0 {
				j = len(src) - i
			}
			appendNode(&node{kind: kText, raw: string(src[i : i+j])})
			i += j
			continue
		}
		rest := src[i:]
		switch {
		case bytes.HasPrefix(rest, []byte("<!--")):
			end := bytes.Index(rest, []byte("-->"))
			if end < 0 {
				return nil, fmt.Errorf("unterminated comment at %d", i)
			}
			appendNode(&node{kind: kComment, raw: string(rest[:end+3])})
			i += end + 3
		case bytes.HasPrefix(rest, []byte("<![CDATA[")):
			end := bytes.Index(rest, []byte("]]>"))
			if end < 0 {
				return nil, fmt.Errorf("unterminated cdata at %d", i)
			}
			appendNode(&node{kind: kCDATA, raw: string(rest[:end+3])})
			i += end + 3
		case bytes.HasPrefix(rest, []byte("<?")):
			end := bytes.Index(rest, []byte("?>"))
			if end < 0 {
				return nil, fmt.Errorf("unterminated processing instruction at %d", i)
			}
			appendNode(&node{kind: kPI, raw: string(rest[:end+2])})
			i += end + 2
		case bytes.HasPrefix(rest, []byte("</")):
			end := bytes.IndexByte(rest, '>')
			if end < 0 {
				return nil, fmt.Errorf("unterminated end tag at %d", i)
			}
			if len(stack) == 0 {
				return nil, fmt.Errorf("end tag without start at %d", i)
			}
			stack = stack[:len(stack)-1]
			i += end + 1
		case bytes.HasPrefix(rest, []byte("<!")):
			end := bytes.IndexByte(rest, '>')
			if end < 0 {
				return nil, fmt.Errorf("unterminated declaration at %d", i)
			}
			appendNode(&node{kind: kPI, raw: string(rest[:end+1])})
			i += end + 1
		default:
			end := tagEnd(rest)
			if end < 0 {
				return nil, fmt.Errorf("unterminated start tag at %d", i)
			}
			raw := string(rest[:end+1])
			n := &node{kind: kElement, raw: raw, name: tagName(raw), selfClose: strings.HasSuffix(strings.TrimSpace(raw), "/>")}
			appendNode(n)
			if !n.selfClose {
				stack = append(stack, n)
			}
			i += end + 1
		}
	}
	if len(stack) != 0 {
		return nil, fmt.Errorf("%d elements left open", len(stack))
	}
	return nodes, nil
}

// tagEnd finds the '>' that closes a start tag, skipping quoted attribute values.
func tagEnd(b []byte) int {
	var quote byte
	for i := 0; i < len(b); i++ {
		switch c := b[i]; {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '>':
			return i
		}
	}
	return -1
}

func tagName(raw string) string {
	s := strings.TrimPrefix(raw, "<")
	end := len(s)
	for i := 0; i < len(s); i++ {
		if s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r' || s[i] == '/' || s[i] == '>' {
			end = i
			break
		}
	}
	return s[:end]
}

func emit(nodes []*node, w *bytes.Buffer) {
	for _, n := range nodes {
		switch n.kind {
		case kElement:
			w.WriteString(n.raw)
			if n.selfClose {
				continue
			}
			emit(n.children, w)
			w.WriteString("</" + n.name + ">")
		default:
			w.WriteString(n.raw)
		}
	}
}

func walk(n *node, f func(*node) bool) bool {
	if !f(n) {
		return false
	}
	for _, c := range n.children {
		if !walk(c, f) {
			return false
		}
	}
	return true
}

// ancestor returns the closest ancestor with that element name.
func ancestor(n *node, name string) *node {
	for p := n.parent; p != nil; p = p.parent {
		if p.isElement(name) {
			return p
		}
	}
	return nil
}

func deepCopy(n *node) *node {
	if n == nil {
		return nil
	}
	c := &node{kind: n.kind, raw: n.raw, name: n.name, selfClose: n.selfClose}
	for _, ch := range n.children {
		cc := deepCopy(ch)
		cc.parent = c
		c.children = append(c.children, cc)
	}
	return c
}

// findAll collects text nodes whose content contains the given string.
func findAll(nodes []*node, s string) []*node {
	var out []*node
	for _, n := range nodes {
		walk(n, func(x *node) bool {
			if x.kind == kText && strings.Contains(unescape(x.raw), s) {
				out = append(out, x)
			}
			return true
		})
	}
	return out
}
