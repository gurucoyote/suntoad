// Package footnotes turns footnote markers into Markdown footnotes.
//
// Why: a page marks a footnote with a superscript link - "<sup><a href="#cite
// _note-3">[3]</a></sup>" - and a text conversion leaves "[3]" in the running
// text and the note itself somewhere at the end, without anything saying which
// note belongs where. Markdown has a form for exactly this: "[^3]" at the place,
// one "[^3]: text" line per note at the end. That reads well in a terminal and
// survives being mailed or pasted (Martin, 2026-11-27, out of the Defuddle note).
//
// Where it comes from: lait's webfetch (pkg/webfetch/markdown.go, rewriteFootnotes
// and its helpers, commit 79db922), adapted: one exported function, the package
// name says what it does, and the note lookup skips the return arrows by class.
package footnotes

import (
	"fmt"
	"regexp"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// marker matches the text of a footnote superscript: "[3]" or "3".
var marker = regexp.MustCompile(`^\[?(\d{1,3})\]?$`)

// Rewrite replaces every footnote marker in the tree with "[^n]" and returns the
// Markdown definitions, one per note, in the order they appear.
func Rewrite(root *html.Node) []string {
	type ref struct {
		num  string
		id   string
		node *html.Node
	}
	var refs []ref
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == html.ElementNode && c.Data == "sup" {
				text := strings.TrimSpace(content(c))
				if m := marker.FindStringSubmatch(text); m != nil {
					if id := targetID(c); id != "" {
						refs = append(refs, ref{num: m[1], id: id, node: c})
						continue
					}
				}
			}
			walk(c)
		}
	}
	walk(root)
	if len(refs) == 0 {
		return nil
	}
	seen := map[string]bool{}
	var defs []string
	for _, r := range refs {
		parent := r.node.Parent
		if parent == nil {
			continue
		}
		parent.InsertBefore(&html.Node{Type: html.TextNode, Data: "[^" + r.num + "]"}, r.node)
		parent.RemoveChild(r.node)
		if seen[r.num] {
			continue
		}
		target := find(root, r.id)
		if target == nil {
			continue
		}
		if p := target.Parent; p != nil && p.DataAtom == atom.Li && target.DataAtom != atom.Li {
			// Wikipedia keeps the note's text in a span inside the list item.
			target = p
		}
		text := noteText(target)
		if text == "" {
			continue
		}
		seen[r.num] = true
		defs = append(defs, fmt.Sprintf("[^%s]: %s", r.num, text))
		// The note list entry goes: its text is now a definition, and reading it
		// twice (once as the list at the end, once as the definition) is noise.
		// Only an entry with a return arrow is removed - that is the mark of a
		// footnote list, and nothing else is touched.
		if hasBacklink(target) && target.Parent != nil {
			target.Parent.RemoveChild(target)
		}
	}
	return defs
}

// targetID is the fragment a footnote marker points at ("#cite_note-3" -> the id
// "cite_note-3").
func targetID(sup *html.Node) string {
	var id string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if id != "" {
			return
		}
		if n.Type == html.ElementNode && n.Data == "a" {
			for _, a := range n.Attr {
				if a.Key == "href" && strings.HasPrefix(a.Val, "#") && len(a.Val) > 1 {
					id = a.Val[1:]
					return
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(sup)
	return id
}

// find is the element carrying id, or nil.
func find(root *html.Node, id string) *html.Node {
	var target *html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			for _, a := range n.Attr {
				if a.Key == "id" && a.Val == id {
					target = n
					return
				}
			}
		}
		for c := n.FirstChild; c != nil && target == nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return target
}

// noteText is the readable text of a note, without the return arrows and
// without the marker itself.
func noteText(target *html.Node) string {
	if target == nil {
		return ""
	}
	text := strings.Join(strings.Fields(withoutBacklinks(target)), " ")
	text = strings.TrimSpace(strings.Trim(strings.TrimPrefix(text, "^ "), "^↑ "))
	return text
}

// hasBacklink says whether a note hangs in a footnote list: such an entry carries
// a return arrow pointing back into the text.
func hasBacklink(n *html.Node) bool {
	if n.Type == html.ElementNode {
		for _, a := range n.Attr {
			if a.Key == "class" && (strings.Contains(a.Val, "backlink") || strings.Contains(a.Val, "mw-cite-backlink")) {
				return true
			}
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if hasBacklink(c) {
			return true
		}
	}
	return false
}

// withoutBacklinks drops the return arrows a footnote list carries, recognised
// by the classes Wikipedia and other wikis give them.
func withoutBacklinks(n *html.Node) string {
	if n.Type == html.TextNode {
		return n.Data
	}
	if n.Type == html.ElementNode {
		class := ""
		for _, a := range n.Attr {
			if a.Key == "class" {
				class = a.Val
			}
		}
		if strings.Contains(class, "backlink") || strings.Contains(class, "mw-cite-backlink") {
			return ""
		}
	}
	var b strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		b.WriteString(" " + withoutBacklinks(c))
	}
	return b.String()
}

func content(n *html.Node) string {
	if n.Type == html.TextNode {
		return n.Data
	}
	var b strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		b.WriteString(content(c))
	}
	return b.String()
}
