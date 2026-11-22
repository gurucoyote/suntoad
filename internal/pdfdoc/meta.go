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
// least true. A document without lang falls back to what the page itself
// declares elsewhere (meta http-equiv="content-language", meta name="language");
// beyond that it gets none — an invented tag would tell a screen reader the
// wrong voice. What the server answered in is added by the caller, because the
// HTML cannot know it.
func documentMeta(src []byte, fallbackTitle string) (title, lang string) {
	root, err := dom.Parse(string(src))
	if err != nil {
		return fallbackTitle, ""
	}
	title = strings.TrimSpace(dom.Title(root))
	if title == "" {
		title = fallbackTitle
	}
	lang = documentLanguage(root)
	if lang == "" {
		lang = metaLanguage(root)
	}
	return title, lang
}

// metaLanguage reads the two ways a page names its language in a <meta>: the
// HTML 4 form http-equiv="content-language" and the equally common
// name="language". A list ("de, en") gives its first entry.
func metaLanguage(root *dom.Node) string {
	var found string
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if found != "" {
			return
		}
		if n.Type == dom.Element && n.Tag == "meta" {
			httpEquiv, _ := n.Attribute("http-equiv")
			name, _ := n.Attribute("name")
			content, _ := n.Attribute("content")
			key := strings.ToLower(strings.TrimSpace(httpEquiv))
			if key == "" {
				key = strings.ToLower(strings.TrimSpace(name))
			}
			if (key == "content-language" || key == "language") && content != "" {
				tag := strings.TrimSpace(content)
				if i := strings.IndexAny(tag, ",;"); i >= 0 {
					tag = strings.TrimSpace(tag[:i])
				}
				found = tag
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)
	return found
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
