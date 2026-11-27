package cdp

import (
	"strings"
	"testing"
)

// TestTableRowIsOneLine: the cells of one row stay together, separated by " | ",
// and a link inside a cell keeps its place in the joined text (suntoad-6ao.7).
func TestTableRowIsOneLine(t *testing.T) {
	lines := []Line{
		{Text: "Vorher", Tag: "P"},
		{Text: "Name", Tag: "TH", Row: 1},
		{Text: "Wert", Tag: "TH", Row: 1},
		{Text: "Alpha", Tag: "TD", Row: 2},
		{Text: "1", Tag: "TD", Row: 2},
		{Text: "Beta", Tag: "TD", Row: 2},
		{Text: "siehe Quelle", Tag: "TD", Row: 2, Links: []LinkSpan{{Start: 6, End: 12, Href: "https://x.test/q"}}},
		{Text: "Nachher", Tag: "P"},
	}
	got := mergeCells(lines)
	if len(got) != 4 {
		t.Fatalf("%d lines: %+v", len(got), got)
	}
	if got[1].Text != "Name | Wert" || got[1].Tag != "TR" {
		t.Fatalf("the head row is %+v", got[1])
	}
	if got[2].Text != "Alpha | 1 | Beta | siehe Quelle" {
		t.Fatalf("the body row is %q", got[2].Text)
	}
	// The link was at runes 6..12 of its cell; in the joined text it sits at the
	// end, behind three separators and three cells.
	text := got[2].Text
	at := len([]rune("Alpha | 1 | Beta | ")) + 6
	if len(got[2].Links) != 1 || got[2].Links[0].Start != at {
		t.Fatalf("the link span is %+v, expected start %d", got[2].Links, at)
	}
	if !strings.HasPrefix(string([]rune(text)[at:]), "Quelle") {
		t.Fatalf("the link does not sit on its text: %q", string([]rune(text)[at:]))
	}
	if got[2].Link != "https://x.test/q" {
		t.Fatalf("the line's link is %q", got[2].Link)
	}
	if got[0].Text != "Vorher" || got[3].Text != "Nachher" {
		t.Fatalf("the paragraphs around the table changed: %+v", got)
	}
}

// TestOneCellRowStaysAsItIs: a row with a single cell is not worth a merge.
func TestOneCellRowStaysAsItIs(t *testing.T) {
	got := mergeCells([]Line{{Text: "Allein", Tag: "TD"}})
	if len(got) != 1 || got[0].Text != "Allein" || got[0].Tag != "TD" {
		t.Fatalf("%+v", got)
	}
}
