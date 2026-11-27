package cdp

import "testing"

// TestLinkSpansPlacesLinks: a link's text is found in the block text and its
// rune range is recorded - that range is what makes "Enter on this link"
// possible.
func TestLinkSpansPlacesLinks(t *testing.T) {
	text := "Erst hier, dann dort und zum Schluss da."
	links := []domLink{
		{Text: "hier", Href: "https://a.test/"},
		{Text: "dort", Href: "https://b.test/"},
	}
	spans := linkSpans(text, links)
	if len(spans) != 2 {
		t.Fatalf("%d spans: %+v", len(spans), spans)
	}
	runes := []rune(text)
	if got := string(runes[spans[0].Start:spans[0].End]); got != "hier" {
		t.Fatalf("the first span covers %q", got)
	}
	if got := string(runes[spans[1].Start:spans[1].End]); got != "dort" {
		t.Fatalf("the second span covers %q", got)
	}
	if spans[1].Href != "https://b.test/" {
		t.Fatalf("the second span leads to %q", spans[1].Href)
	}
}

// TestLinkSpansRepeatedText: the same link text twice is placed twice, in
// document order, not both at the first occurrence.
func TestLinkSpansRepeatedText(t *testing.T) {
	text := "mehr mehr"
	spans := linkSpans(text, []domLink{
		{Text: "mehr", Href: "https://eins.test/"},
		{Text: "mehr", Href: "https://zwei.test/"},
	})
	if len(spans) != 2 {
		t.Fatalf("%d spans", len(spans))
	}
	if spans[0].Start != 0 || spans[1].Start != 5 {
		t.Fatalf("the spans are %+v", spans)
	}
}

// TestLinkSpansCountsRunes: umlauts and non-BMP runes count as one each, so a
// span stays on its word.
func TestLinkSpansCountsRunes(t *testing.T) {
	text := "Über 😀 und hier"
	spans := linkSpans(text, []domLink{{Text: "hier", Href: "https://x.test/"}})
	if len(spans) != 1 {
		t.Fatalf("%d spans", len(spans))
	}
	runes := []rune(text)
	if got := string(runes[spans[0].Start:spans[0].End]); got != "hier" {
		t.Fatalf("the span covers %q", got)
	}
}

// TestWrapKeepsLinksOnTheirPiece: wrapping moves the spans with the words, and a
// link cut by the wrap is cut with it.
func TestWrapKeepsLinksOnTheirPiece(t *testing.T) {
	line := Line{
		Text:  "eins zwei drei vier",
		Links: []LinkSpan{{Start: 15, End: 19, Href: "https://vier.test/"}},
	}
	lines := wrapLines([]Line{line}, 9)
	if len(lines) != 2 {
		t.Fatalf("%d lines: %+v", len(lines), lines)
	}
	if sp := lines[0].LinkAt(0); sp != nil {
		t.Fatalf("the first piece carries a link: %+v", sp)
	}
	r := []rune(lines[1].Text)
	sp := lines[1].LinkAt(5)
	if sp == nil || sp.Href != "https://vier.test/" {
		t.Fatalf("the second piece does not carry the link: %+v", lines[1])
	}
	if got := string(r[sp.Start:sp.End]); got != "vier" {
		t.Fatalf("the moved span covers %q in %q", got, lines[1].Text)
	}
}

// TestWrapKeepsRefAndClick: the wrap must not lose what a key needs - a button
// lost its Click once (found 2026-11-27 on a local page), so it is pinned here.
func TestWrapKeepsRefAndClick(t *testing.T) {
	lines := wrapLines([]Line{{Text: "ein zwei drei vier", Ref: 9, Click: true}}, 9)
	if len(lines) != 2 {
		t.Fatalf("%d lines", len(lines))
	}
	for i, l := range lines {
		if l.Ref != 9 || !l.Click {
			t.Fatalf("line %d lost its ref or click: %+v", i, l)
		}
	}
}
