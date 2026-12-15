package main

// HTML mail is laid out by the same engine that lays out a web page, so a
// message reads like the page it was written as and not like Markdown. The
// session behind it has scripts off and a transport that refuses every
// request: a mail body never reaches the network and never runs its own code.

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/gurucoyote/suntoad/fetch"
	"github.com/gurucoyote/suntoad/internal/browser"
)

var mailURLRE = regexp.MustCompile(`https?://[^\s<>"']+`)

// plainLinks finds http and https URLs in a plain-text line and makes them
// links, so Enter on a URL in a text-only mail opens the page like in HTML.
func plainLinks(text string) []browser.LinkRef {
	locs := mailURLRE.FindAllStringIndex(text, -1)
	if len(locs) == 0 {
		return nil
	}
	out := make([]browser.LinkRef, 0, len(locs))
	for _, loc := range locs {
		href := strings.TrimRight(text[loc[0]:loc[1]], ".,;:!?)]")
		if len(href) < len("http://") || href == "http://" || href == "https://" {
			continue
		}
		col := utf8.RuneCountInString(text[:loc[0]])
		out = append(out, browser.LinkRef{Col: col, Text: href, Href: href})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

var mailHTMLSession = sync.OnceValue(func() *fetch.Session {
	s := fetch.New()
	s.Engine().DisableJS = true
	s.Client().Transport = mailBlockTransport{}
	return s
})

// mailBlockTransport is the wall between a mail's HTML and the network.
type mailBlockTransport struct{}

func (mailBlockTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return nil, fmt.Errorf("mail HTML: external fetch blocked: %s", req.URL)
}

// collapseBlankLines keeps at most one blank line in a row, so a mail with
// runs of empty lines does not turn into pages of silence. Whitespace-only
// lines count as blank and are shown as empty.
func collapseBlankLines(lines []browser.Line) []browser.Line {
	out := make([]browser.Line, 0, len(lines))
	prevBlank := false
	for _, l := range lines {
		blank := strings.TrimSpace(l.Text) == ""
		if blank {
			if prevBlank {
				continue
			}
			l.Text = ""
		}
		out = append(out, l)
		prevBlank = blank
	}
	return out
}

// trimBlankEnds drops blank lines at both ends of a body.
func trimBlankEnds(lines []browser.Line) []browser.Line {
	for len(lines) > 0 && strings.TrimSpace(lines[0].Text) == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1].Text) == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}
