package pdfdoc

import (
	"strings"

	"github.com/go-webengine/engine/dom"
)

// documentMeta is what a PDF/UA reader needs from the source: the title and
// the document language. Both come from the HTML, not from the caller: the
// title from <title>, the language from the lang attribute (the <html>
// element's first, since that is the document's own).
//
// A document without <title> gets the file's base name: PDF/UA wants a
// non-empty title, and a made-up one would be a lie while a file name is at
// least true. A document without lang gets none — an invented tag would tell a
// screen reader the wrong voice.
func documentMeta(src []byte, fallbackTitle string) (title, lang string) {
	root, err := dom.Parse(string(src))
	if err != nil {
		return fallbackTitle, ""
	}
	title = strings.TrimSpace(dom.Title(root))
	if title == "" {
		title = fallbackTitle
	}
	return title, documentLanguage(root)
}

// documentLanguage is the first lang attribute on the <html> element, or the
// first lang anywhere in the document when the root element carries none.
func documentLanguage(root *dom.Node) string {
	var html, any string
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if n.Type == dom.Element {
			if v, ok := n.Attribute("lang"); ok && v != "" {
				if n.Tag == "html" && html == "" {
					html = v
				}
				if any == "" {
					any = v
				}
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)
	if html != "" {
		return html
	}
	return any
}
