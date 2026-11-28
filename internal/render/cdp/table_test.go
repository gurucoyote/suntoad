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
	// A row of header cells keeps its mark (TH), so the upright form can name
	// the columns; the body rows are TR.
	if got[1].Text != "Name | Wert" || got[1].Tag != "TH" {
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

// TestWideTableIsSetUpright: a row wider than the window becomes named fields,
// one block per row; a row that fits stays a row (suntoad-045).
func TestWideTableIsSetUpright(t *testing.T) {
	lines := []Line{
		{Text: "Vorher", Tag: "P"},
		{Text: "Staat | Amtssprache | Hauptstadt | Einwohner", Tag: "TH", Row: 1},
		{Text: "Albanien | Albanisch | Tirana | 2.930.187", Tag: "TR", Row: 2},
		{Text: "Andorra | Katalanisch | Andorra la Vella | 76.177", Tag: "TR", Row: 3},
	}
	got := wrapLines(lines, 40)
	var texts []string
	for _, l := range got {
		texts = append(texts, l.Text)
	}
	joined := strings.Join(texts, "\n")
	for _, want := range []string{
		"Staat: Albanien",
		"Amtssprache: Albanisch",
		"Hauptstadt: Tirana",
		"Einwohner: 2.930.187",
		"Staat: Andorra",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("%q is missing:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, " | ") {
		t.Fatalf("the wide row is still a grid:\n%s", joined)
	}
	// A row's fields sit together, the next row comes after a blank line.
	if !strings.Contains(joined, "Staat: Albanien\nAmtssprache: Albanisch") {
		t.Fatalf("the fields of one row are apart:\n%s", joined)
	}
	if !strings.Contains(joined, "Einwohner: 2.930.187\n\nStaat: Andorra") {
		t.Fatalf("the rows are not separated:\n%s", joined)
	}

	// The same table in a wide window keeps its grid, header included.
	wide := wrapLines(lines, 100)
	var wideTexts []string
	for _, l := range wide {
		wideTexts = append(wideTexts, l.Text)
	}
	w := strings.Join(wideTexts, "\n")
	if !strings.Contains(w, "Staat | Amtssprache | Hauptstadt | Einwohner") {
		t.Fatalf("the header row is gone:\n%s", w)
	}
	if !strings.Contains(w, "Albanien | Albanisch | Tirana | 2.930.187") {
		t.Fatalf("the row is not a row any more:\n%s", w)
	}
}
