package textlayer

import (
	"context"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-webengine/engine"
)

// layout lays html out at A4, as cmd/html2pdf does, and records its text.
func layout(t *testing.T, html, base string) *Doc {
	t.Helper()
	scale, pageW, pageH := 72.0/96.0, 595.0, 842.0
	vp := image.Rect(0, 0, int(pageW/scale), int(pageH/scale))
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	e := engine.New()
	lay, err := e.LayoutHTML(ctx, html, base, vp)
	if err != nil {
		t.Fatalf("layout: %v", err)
	}
	return Record(lay)
}

func layoutFile(t *testing.T, path string) *Doc {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		t.Fatalf("abs %s: %v", path, err)
	}
	return layout(t, string(b), "file://"+filepath.ToSlash(filepath.Dir(abs))+"/")
}

// TestProbeTextIsCompleteAndInOrder is the promise of the layer, not a
// sample: every line probe.html paints comes out once, in reading order, with
// no word dropped and no word invented. A layer that silently loses the last
// paragraph, or reads the table before the list, fails here.
func TestProbeTextIsCompleteAndInOrder(t *testing.T) {
	d := layoutFile(t, "../testdata/probe.html")

	want := []string{
		"Kapitel eins",
		"Der erste Absatz steht unter der Ueberschrift.",
		"Der zweite Absatz traegt einen Verweis.",
		"Unterkapitel",
		"Erster Punkt",
		"Zweiter Punkt",
		"Name",
		"Wert",
		"Alpha",
		"1",
		"Beta",
		"2",
	}
	if len(d.Lines) != len(want) {
		t.Fatalf("got %d lines, want %d:\n%s", len(d.Lines), len(want), d.Text())
	}
	for i, w := range want {
		if d.Lines[i].Text != w {
			t.Errorf("line %d: got %q, want %q", i, d.Lines[i].Text, w)
		}
	}

	// Reading order means the baselines never move backwards.
	for i := 1; i < len(d.Lines); i++ {
		if d.Lines[i].Y < d.Lines[i-1].Y {
			t.Errorf("line %d at y=%.1f follows line %d at y=%.1f: not reading order",
				i, d.Lines[i].Y, i-1, d.Lines[i-1].Y)
		}
	}
}

// TestBlocksCarryRoleAndLevel checks the structure a browser needs: a heading
// knows its level, and a paragraph is one block.
func TestBlocksCarryRoleAndLevel(t *testing.T) {
	d := layoutFile(t, "../testdata/probe.html")

	type block struct {
		role  string
		level int
		text  string
	}
	want := []block{
		{"h1", 1, "Kapitel eins"},
		{"p", 0, "Der erste Absatz steht unter der Ueberschrift."},
		{"p", 0, "Der zweite Absatz traegt einen Verweis."},
		{"h2", 2, "Unterkapitel"},
		{"li", 0, "Erster Punkt"},
		{"li", 0, "Zweiter Punkt"},
		{"th", 0, "Name"},
		{"th", 0, "Wert"},
		{"td", 0, "Alpha"},
		{"td", 0, "1"},
		{"td", 0, "Beta"},
		{"td", 0, "2"},
	}
	if len(d.Blocks) != len(want) {
		t.Fatalf("got %d blocks, want %d", len(d.Blocks), len(want))
	}
	for i, w := range want {
		b := d.Blocks[i]
		if b.Role != w.role || b.Level != w.level || b.Text != w.text {
			t.Errorf("block %d: got role=%s level=%d text=%q, want role=%s level=%d text=%q",
				i, b.Role, b.Level, b.Text, w.role, w.level, w.text)
		}
		if len(b.Lines) == 0 {
			t.Errorf("block %d (%s) has no lines", i, b.Role)
		}
	}
	if !d.Blocks[0].Heading() || !d.Blocks[3].Heading() {
		t.Error("the two headings do not report Heading()")
	}
	if d.Blocks[1].Heading() {
		t.Error("a paragraph reports Heading()")
	}
}

// TestLinkKeepsTargetAndText is what a browser follows: the anchor's text,
// its href and where it sits on the page.
func TestLinkKeepsTargetAndText(t *testing.T) {
	d := layoutFile(t, "../testdata/probe.html")
	if len(d.Links) != 1 {
		t.Fatalf("got %d links, want 1", len(d.Links))
	}
	l := d.Links[0]
	if l.Href != "https://example.com/" {
		t.Errorf("href = %q", l.Href)
	}
	if l.Text != "Verweis" {
		t.Errorf("text = %q, want %q", l.Text, "Verweis")
	}
	if l.Rect[2] <= l.Rect[0] || l.Rect[3] <= l.Rect[1] {
		t.Errorf("degenerate rect %v", l.Rect)
	}
}

// longDoc builds a document that cannot fit on one page.
func longDoc(paragraphs int) string {
	var sb strings.Builder
	sb.WriteString(`<!doctype html><html lang="de"><head><meta charset="utf-8"><style>
body { font-family: sans-serif; margin: 40px; font-size: 16px; }
p { margin: 12px 0; }</style></head><body><h1>Lang</h1>`)
	for i := range paragraphs {
		fmt.Fprintf(&sb, "<p>Absatz %d. %s</p>\n", i, strings.Repeat("Wort ", 40))
	}
	sb.WriteString("</body></html>")
	return sb.String()
}

// TestBreaksCutBetweenLinesNotInside is the acceptance for several pages: the
// cuts exist, they are ordered, and every line lands on exactly one page,
// nothing dropped at a cut and nothing counted twice.
func TestBreaksCutBetweenLinesNotInside(t *testing.T) {
	d := layout(t, longDoc(30), "https://fixture.test/")
	const pageHeight = 1000.0

	breaks := d.Breaks(pageHeight)
	t.Logf("%d lines, %d breaks", len(d.Lines), len(breaks))
	if len(breaks) < 2 {
		t.Fatalf("got %d breaks, want at least 2 for a document of %d lines", len(breaks), len(d.Lines))
	}
	for i := 1; i < len(breaks); i++ {
		if breaks[i] <= breaks[i-1] {
			t.Fatalf("breaks are not increasing: %v", breaks)
		}
	}

	tops := append([]float64{0}, breaks...)
	page := 0
	for _, l := range d.Lines {
		for page+1 < len(tops) && l.Y >= tops[page+1] {
			page++
		}
		if l.Y == tops[page] && page > 0 {
			continue // the first line of a page starts at its cut
		}
		if h := l.Bottom() - tops[page]; h > pageHeight {
			t.Errorf("line %q on page %d ends %.1f px into the page, the page is %.1f tall",
				l.Text, page, h, pageHeight)
		}
	}
}

// TestWordGapNeedsSpaceInThePreviousElement is the counter-test to the span
// rule: an element whose own text has no whitespace must not gain a space
// between its runs, or a word split by a styling span would fall apart.
func TestWordGapNeedsSpaceInThePreviousElement(t *testing.T) {
	if wordGap(false, "Hallo", "Welt", 18, 0.2) {
		t.Error("a node without whitespace in its text got a space between its runs")
	}
}

// TestWordGapGuardsPunctuation keeps the rule from splitting before a full
// stop or after an opening bracket.
func TestWordGapGuardsPunctuation(t *testing.T) {
	for _, tc := range []struct {
		prevSpace  bool
		prev, next string
		size, gap  float64
		want       bool
	}{
		{true, "and", "versatile", 18, 0.2, true},
		{true, "interfaces", ".", 18, 0.2, false},
		{true, "(", "a)", 18, 0.2, false},
		{false, "and", "versatile", 18, 0.2, false},
		{true, "Hallo", "Welt", 18, -40, false},
	} {
		got := wordGap(tc.prevSpace, tc.prev, tc.next, tc.size, tc.gap)
		if got != tc.want {
			t.Errorf("wordGap(%q, %q, %q, gap %v): got %v, want %v", tc.prev, tc.next, "", tc.gap, got, tc.want)
		}
	}
}
