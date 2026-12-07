package browser

import (
	"context"
	"image"
	"strings"
	"testing"

	"github.com/go-webengine/engine"
	"github.com/go-webengine/engine/dom"

	"github.com/gurucoyote/suntoad/fetch"
	"github.com/gurucoyote/suntoad/textlayer"
)

// blocksOf lays out an HTML string and gives the text layer's blocks.
func blocksOf(t *testing.T, html string) []textlayer.Block {
	t.Helper()
	root, err := dom.Parse(html)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	s := fetch.New()
	e := s.Engine()
	d := &engine.Document{URL: "file:///tmp/x.html", Root: root, HTML: html}
	lay := e.LayoutDocument(context.Background(), d, image.Rect(0, 0, 600, 2000))
	return textlayer.Record(lay).Blocks
}

// TestHeadingKeepsItsLevelWithFormattingInside: a heading whose text sits in
// <strong>, <em> or <a> is still a heading. It used to be accounted to the
// formatting element, and then the level was gone - in the text view and in the
// jump index (suntoad-2uh). Real cases: LibreOffice writes <strong> into every
// RTF heading, and a link inside a heading is common on the web.
func TestHeadingKeepsItsLevelWithFormattingInside(t *testing.T) {
	cases := []struct {
		name, html string
		level      int
	}{
		{"strong", `<h1><strong>Fett in H1</strong></h1>`, 1},
		{"em", `<h2><em>Kursiv in H2</em></h2>`, 2},
		{"link", `<h3><a href="https://example.com/">Verweis in H3</a></h3>`, 3},
		{"span plus b", `<h4><span><b>Zwei Hüllen</b></span></h4>`, 4},
	}
	for _, c := range cases {
		blocks := blocksOf(t, "<html><body>"+c.html+"</body></html>")
		if len(blocks) == 0 {
			t.Fatalf("%s: no block", c.name)
		}
		if blocks[0].Level != c.level {
			t.Errorf("%s: level = %d, want %d (role %q)", c.name, blocks[0].Level, c.level, blocks[0].Role)
		}
	}
}

// TestLinkDoesNotSplitItsParagraph: a link inside a sentence is part of the
// sentence. Two blocks would put a blank line into the middle of it.
func TestLinkDoesNotSplitItsParagraph(t *testing.T) {
	blocks := blocksOf(t, `<html><body><p>Ein <a href="https://example.com/">Verweis</a> im Satz.</p></body></html>`)
	if len(blocks) != 1 {
		for _, b := range blocks {
			t.Logf("block role=%q text=%q", b.Role, b.Text)
		}
		t.Fatalf("the sentence is split into %d blocks", len(blocks))
	}
	if !strings.Contains(blocks[0].Text, "Verweis") {
		t.Errorf("the link text is gone: %q", blocks[0].Text)
	}
}
