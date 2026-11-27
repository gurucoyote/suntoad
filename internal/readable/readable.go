// Package readable cuts a page down to its article.
//
// Why: a page in the browser comes with the whole furniture - menus, cookie
// bars, sidebars, footers - and a screenreader reader walks through all of it
// before reaching the text. The extraction picks the one block that carries the
// article, so the reading view can offer only that (Martin, 2026-11-27).
//
// Where it comes from: the same shape lait's webfetch uses
// (/root/lait/pkg/webfetch, buildHTMLResult): the Readeck fork of go-readability
// plus a safety net. The net is the important half - an extraction that
// misidentifies the content area can empty a page, so the result is only used
// when it keeps a reasonable share of the page's words; otherwise the caller
// keeps the whole page. lait's threshold (0.4) is taken over unchanged.
//
// Licence: codeberg.org/readeck/go-readability/v2 is MIT (a fork of Radhi
// Fadlillah's go-shiori/go-readability), which fits suntoad's BSD-3; the
// copyright notice travels with the module, we do not copy its code.
package readable

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"strings"

	readability "codeberg.org/readeck/go-readability/v2"
	"golang.org/x/net/html"
)

// MinShare is the share of the page's words an extraction must keep. Below it
// the result is treated as a misidentification and the page is used whole.
const MinShare = 0.4

// ErrTooLittle says the extraction kept too little of the page to trust it.
var ErrTooLittle = errors.New("readable: extraction kept too little of the page")

// Doc is the article, plus what the page says about itself.
type Doc struct {
	HTML     string  // the article as an HTML document
	Title    string  // the page's own title for the text
	Byline   string  // who wrote it, when the page says so
	SiteName string  // the site's name
	Excerpt  string  // the page's own summary
	Language string  // the language the page declares
	Share    float64 // words kept, against the whole page
}

// Extract picks the article out of the page's HTML. base resolves the page's
// relative links, so a link in the article still means the same as before.
//
// It returns ErrTooLittle when the extraction kept less than MinShare of the
// page's words: the caller uses the whole page then, which is what a reader
// wants more than a page that suddenly has three lines.
func Extract(page string, base *url.URL) (Doc, error) {
	whole := wordCount(page)
	art, err := readability.FromReader(strings.NewReader(page), base)
	if err != nil {
		return Doc{}, fmt.Errorf("readability: %w", err)
	}
	if art.Node == nil {
		return Doc{}, ErrTooLittle
	}
	var buf bytes.Buffer
	if err := art.RenderHTML(&buf); err != nil {
		return Doc{}, fmt.Errorf("readability: %w", err)
	}
	article := buf.String()
	if strings.TrimSpace(article) == "" {
		return Doc{}, ErrTooLittle
	}
	d := Doc{
		HTML:     article,
		Title:    strings.TrimSpace(art.Title()),
		Byline:   strings.TrimSpace(art.Byline()),
		SiteName: strings.TrimSpace(art.SiteName()),
		Excerpt:  strings.TrimSpace(art.Excerpt()),
		Language: strings.TrimSpace(art.Language()),
	}
	kept := wordCount(article)
	if whole <= 0 {
		// Nothing to compare against: a page with no text has no article
		// either, and guessing is worse than saying so.
		if kept == 0 {
			return d, ErrTooLittle
		}
		d.Share = 1
		return d, nil
	}
	d.Share = float64(kept) / float64(whole)
	if !accept(kept, whole) {
		return d, ErrTooLittle
	}
	return d, nil
}

// accept is the safety net's decision: does the extraction keep enough of the
// page to be believed? A page without words has nothing to keep, and an
// extraction that leaves three lines of a page is a misidentification.
func accept(kept, whole int) bool {
	if whole <= 0 || kept <= 0 {
		return false
	}
	return float64(kept)/float64(whole) >= MinShare
}

// wordCount counts the words of a document's text, tags ignored. It is the
// yardstick for the safety net, so it counts what a reader would hear.
func wordCount(page string) int {
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		return len(strings.Fields(page))
	}
	var sb strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		switch n.Type {
		case html.TextNode:
			sb.WriteString(n.Data)
			sb.WriteByte(' ')
		case html.ElementNode:
			switch n.Data {
			case "script", "style", "noscript", "template":
				return
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return len(strings.Fields(sb.String()))
}
