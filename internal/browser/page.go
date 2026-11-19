// Package browser turns an address into readable lines: it fetches or reads
// the page, lays it out at the terminal's width, and takes the text out of
// the paint stream with the text layer. Links keep their target, so a line
// knows what following it means.
//
// This is the part between the network and the screen; drawing and keys live
// in cmd/joshua.
package browser

import (
	"context"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"

	"joshua/fetch"
	"joshua/textlayer"
)

// pxPerCol is how wide one terminal column is in device pixels, and
// layoutHeight how tall a terminal page is laid out.
//
// pxPerCol is an estimate, not a measurement: at the default 16px font a
// proportional face averages about eight pixels a character, so the layout
// wraps to roughly the columns asked for. A page in a wide face wraps a
// little early, one in a narrow face a little late; against a real terminal
// this is the first number to correct.
var (
	pxPerCol     = 8.0
	layoutHeight = 20000.0
)

// LinkRef is a target found in a line.
type LinkRef struct {
	Col  int    // rune index in the line's text where the link starts
	Text string // the link's text as laid out
	Href string // absolute target
}

// Line is one line as the terminal shows it.
type Line struct {
	Text    string
	Heading int // 1..6 for a heading, 0 otherwise
	Links   []LinkRef
}

// Page is a loaded document: its lines, and the source they came from, so a
// resize can lay it out again without fetching it again.
type Page struct {
	URL    string // the address as the visitor sees it
	Title  string
	Lines  []Line
	Target string // what to load to get here again: a path or a URL

	html    string
	baseURL string
}

// IsURL reports whether the target is one the session fetches, rather than a
// file to read.
func IsURL(target string) bool {
	return strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://")
}

// Load fetches or reads the target and turns it into lines that fit cols
// columns.
//
// A file is laid out from its own directory, so relative images and links
// resolve; a URL is fetched with the session, which keeps the cookies.
func Load(ctx context.Context, s *fetch.Session, target string, cols int) (*Page, error) {
	p := &Page{Target: target}
	if IsURL(target) {
		doc, err := s.Get(ctx, target)
		if err != nil {
			return nil, err
		}
		p.URL, p.Title, p.html, p.baseURL = doc.URL, doc.Title, doc.HTML, doc.URL
	} else {
		path := strings.TrimPrefix(target, "file://")
		src, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		p.URL = "file://" + filepath.Join(absPath(filepath.Dir(path)), filepath.Base(path))
		p.html = string(src)
		p.baseURL = "file://" + absPath(filepath.Dir(path)) + "/"
	}
	if err := p.Relayout(ctx, s, cols); err != nil {
		return nil, err
	}
	return p, nil
}

// Relayout lays the page out again for cols columns. Used on a terminal
// resize, so the text rewraps without fetching it again.
func (p *Page) Relayout(ctx context.Context, s *fetch.Session, cols int) error {
	if cols < 20 {
		cols = 20
	}
	vp := image.Rect(0, 0, int(float64(cols)*pxPerCol+0.5), int(layoutHeight+0.5))
	lay, err := s.Engine().LayoutHTML(ctx, p.html, p.baseURL, vp)
	if err != nil {
		return err
	}
	if lay == nil {
		return fmt.Errorf("layout of %s came back empty", p.URL)
	}
	p.Lines = lines(textlayer.Record(lay))
	return nil
}

// Runes returns the lines as the viewer wants them.
func (p *Page) Runes() [][]rune {
	out := make([][]rune, len(p.Lines))
	for i, l := range p.Lines {
		out[i] = []rune(l.Text)
	}
	return out
}

// lines builds the display lines out of the text layer: a blank line between
// blocks, headings marked with as many # as their level, and every link
// attached to the lines its rectangle covers.
func lines(t *textlayer.Doc) []Line {
	out := make([]Line, 0, len(t.Lines))
	// src maps each display line back to its line in the text layer; the
	// blank lines between blocks have none.
	src := make([]int, 0, len(t.Lines))
	lastBlock := -1
	for i, l := range t.Lines {
		heading := 0
		if l.Block >= 0 && l.Block < len(t.Blocks) {
			heading = t.Blocks[l.Block].Level
		}
		text := l.Text
		if heading > 0 {
			text = strings.Repeat("#", heading) + " " + text
		}
		if lastBlock >= 0 && l.Block != lastBlock {
			out = append(out, Line{})
			src = append(src, -1)
		}
		lastBlock = l.Block
		out = append(out, Line{Text: text, Heading: heading})
		src = append(src, i)
	}

	for _, l := range t.Links {
		if l.Text == "" {
			continue // an image link has no text to put the cursor on
		}
		y0, y1 := l.Rect[1], l.Rect[3]
		for i := range out {
			if src[i] < 0 {
				continue
			}
			y := t.Lines[src[i]].Y
			if y < y0 || y > y1 {
				continue
			}
			col := strings.Index(out[i].Text, l.Text)
			if col < 0 {
				continue
			}
			out[i].Links = append(out[i].Links, LinkRef{
				Col:  len([]rune(out[i].Text[:col])),
				Text: l.Text,
				Href: l.Href,
			})
		}
	}
	return out
}

func absPath(p string) string {
	a, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	return a
}
