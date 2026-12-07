// Package doc is the one shape a document has before it is written: markup,
// the address relative references resolve against, and a title.
//
// Why: a PDF, a DOCX and an HTML file are built from the same three things, and
// there are two ways to arrive at them - a page that was read (the engine or the
// CDP browser) and bytes on disk (any format docread reads). Today each way has
// its own glue in cmd/st, three times, with its own file name, message and error
// path (docs/design/ui-schichten.md). This package is that glue's data.
//
// It decides nothing: docread still decides what a document is (bytes first,
// name second), and the writers still take HTML as bytes. Nothing here knows the
// screen, the keys or the terminal.
package doc

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"golang.org/x/net/html"

	"github.com/gurucoyote/suntoad/internal/docread"
)

// Document is what a writer needs.
type Document struct {
	// HTML is the markup the writer sets: the live DOM for a page, the
	// converted text for a file.
	HTML []byte
	// Base is the address relative links and pictures resolve against -
	// "https://example.com/" for a page, "file:///tmp/" for a file.
	Base string
	// Title is what the file name and the document's title are made of.
	Title string
}

// Page is the little a document needs from a page: no lines, no keys, no
// screen. Both renderers satisfy it - browser.Page (engine) and the CDP session.
type Page interface {
	// HTML is the page as it stands after its scripts ran. For the engine that
	// is the page it fetched, for the CDP way the live DOM (suntoad-6ao.5).
	HTML(ctx context.Context) (string, error)
	Title() string
	URL() string
}

// FromPage takes a page that was read. The base is the address the page ended
// up at, so a relative reference in the markup still points where it did.
func FromPage(ctx context.Context, p Page) (Document, error) {
	if p == nil {
		return Document{}, fmt.Errorf("no page to write")
	}
	markup, err := p.HTML(ctx)
	if err != nil {
		return Document{}, err
	}
	return Document{
		HTML:  []byte(markup),
		Base:  p.URL(),
		Title: strings.TrimSpace(p.Title()),
	}, nil
}

// FromFile takes bytes and a name. docread decides which reader reads them;
// pictures stay where they are (an empty imagesDir means "keep the description
// and skip the files"), which is what a terminal reader wants.
func FromFile(path string, raw []byte) (Document, error) {
	base := docread.BaseFor(path)
	_, markup, _, err := docread.ToHTML(path, raw, base, "")
	if err != nil {
		return Document{}, err
	}
	if strings.TrimSpace(PlainText(markup)) == "" {
		return Document{}, fmt.Errorf("%s: the reader gave no text", filepath.Base(path))
	}
	title := TitleOf(markup)
	if title == "" {
		title = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	return Document{HTML: []byte(markup), Base: base, Title: title}, nil
}

// PlainText is the readable text of markup: what a reader would hear. An empty
// result means there is nothing to write.
func PlainText(markup string) string {
	if markup == "" {
		return ""
	}
	root, err := html.Parse(strings.NewReader(markup))
	if err != nil {
		return markup
	}
	return text(root)
}

// TitleOf is the <title> of a page's markup, whitespace folded; empty when there
// is none.
func TitleOf(markup string) string {
	if !strings.Contains(strings.ToLower(markup), "<title") {
		return ""
	}
	root, err := html.Parse(strings.NewReader(markup))
	if err != nil {
		return ""
	}
	var title string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if title != "" {
			return
		}
		if n.Type == html.ElementNode && n.Data == "title" {
			title = strings.Join(strings.Fields(text(n)), " ")
			return
		}
		for c := n.FirstChild; c != nil && title == ""; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return title
}

func text(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}
