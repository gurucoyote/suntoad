package main

import (
	"testing"

	"github.com/gurucoyote/suntoad/internal/browser"
)

// TestSameLinesSpotsAnUnchangedPage: while the text only grows inside the line
// that is held back, the page is unchanged - and an unchanged page must not be
// drawn again, or the terminal rewrites it and a screenreader reads it once
// more (Martin, 04.12.).
func TestSameLinesSpotsAnUnchangedPage(t *testing.T) {
	a := &browser.Page{Lines: []browser.Line{{Text: "eins"}, {Text: "zwei"}}}
	b := &browser.Page{Lines: []browser.Line{{Text: "eins"}, {Text: "zwei"}}}
	if !sameLines(a, b) {
		t.Error("gleiche Seiten gelten als verschieden")
	}
	b.Lines[1].Text = "zwei drei"
	if sameLines(a, b) {
		t.Error("geaenderte Zeile nicht erkannt")
	}
	if sameLines(a, &browser.Page{Lines: []browser.Line{{Text: "eins"}}}) {
		t.Error("kuerzere Seite nicht erkannt")
	}
	if sameLines(nil, b) || sameLines(a, nil) {
		t.Error("nil gilt als gleich")
	}
}
