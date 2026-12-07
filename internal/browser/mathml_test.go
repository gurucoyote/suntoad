package browser

// Formulas survive both text views: the Markdown view and the article view.

import (
	"context"
	"strings"
	"testing"

	"github.com/gurucoyote/suntoad/fetch"
)

func mathPage(t *testing.T) (*Page, *fetch.Session) {
	t.Helper()
	sess := fetch.New()
	p, err := LoadWith(context.Background(), sess, "../../testdata/math.html", 70, nil)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return p, sess
}

// TestMarkdownViewKeepsFormulas: the Markdown view carries LaTeX, not a character
// run, and the navigation is still there (this is the whole page, not the article).
func TestMarkdownViewKeepsFormulas(t *testing.T) {
	p, sess := mathPage(t)
	if err := p.SetDisplay(DisplayMD, sess, context.Background(), 70); err != nil {
		t.Fatalf("markdown view: %v", err)
	}
	md := strings.Join(lineTexts(p.Lines), "\n")
	if !strings.Contains(md, `\sqrt{`) {
		t.Fatalf("the root is not LaTeX:\n%s", md)
	}
	if !strings.Contains(md, `\frac{9+1+1+1+0+0+4+16}{8}`) {
		t.Fatalf("the fraction is not LaTeX:\n%s", md)
	}
	if !strings.Contains(md, `{\sigma}^{2}`) {
		t.Fatalf("the square is not LaTeX:\n%s", md)
	}
	if strings.Contains(md, "<math") {
		t.Fatalf("the markup survived:\n%s", md)
	}
}

// TestArticleViewKeepsFormulas: the extraction would drop MathML as unknown
// markup, so the rewrite runs before it - and the formula is still there.
func TestArticleViewKeepsFormulas(t *testing.T) {
	p, sess := mathPage(t)
	if err := p.SetDisplay(DisplayArticle, sess, context.Background(), 70); err != nil {
		t.Fatalf("article view: %v", err)
	}
	text := strings.Join(lineTexts(p.Lines), "\n")
	if !strings.Contains(text, `\sqrt{`) || !strings.Contains(text, `{\sigma}^{2}`) {
		t.Fatalf("the article lost the formulas:\n%s", text)
	}
	if strings.Contains(text, "Menuepunkt") {
		t.Fatalf("the navigation came along:\n%s", text)
	}
}

// TestUnescapeMathOnlyInsideFormulas: the double backslash the converter puts in
// every LaTeX command comes off inside $...$, and nothing else changes.
func TestUnescapeMathOnlyInsideFormulas(t *testing.T) {
	in := `Preis: 5 \$ oder 6 \$ ... a ${\\sigma}^{2}$ und b \\\\ ausserhalb`
	got := unescapeMath(in)
	want := `Preis: 5 \$ oder 6 \$ ... a ${\sigma}^{2}$ und b \\\\ ausserhalb`
	if got != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
}

// TestMarkdownViewTurnsFootnotesIntoMarkdownFootnotes: the marker stays in the
// text as [^1], the note becomes a definition at the end, and the note list does
// not repeat it.
func TestMarkdownViewTurnsFootnotesIntoMarkdownFootnotes(t *testing.T) {
	sess := fetch.New()
	p, err := LoadWith(context.Background(), sess, "../../testdata/footnotes.html", 70, nil)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if err := p.SetDisplay(DisplayMD, sess, context.Background(), 70); err != nil {
		t.Fatalf("markdown view: %v", err)
	}
	md := strings.Join(lineTexts(p.Lines), "\n")
	if !strings.Contains(md, "Beleg[^1]") {
		t.Fatalf("the marker is not in place:\n%s", md)
	}
	if !strings.Contains(md, "[^1]: Erste Quelle, ein Buch aus dem Jahr 1999.") {
		t.Fatalf("the first note is not a definition:\n%s", md)
	}
	if !strings.Contains(md, "[^2]: Zweite Quelle, ein Aufsatz.") {
		t.Fatalf("the second note is not a definition:\n%s", md)
	}
	if n := strings.Count(md, "Erste Quelle"); n != 1 {
		t.Fatalf("the note text appears %d times, want once:\n%s", n, md)
	}
	if strings.Contains(md, "↑") {
		t.Fatalf("the return arrow is in the text:\n%s", md)
	}
}

// TestWideTableIsSetUpright: a table wider than the window becomes blocks of
// named fields, one block per row; a table that fits stays a table (Martin,
// 2026-11-28).
func TestWideTableIsSetUpright(t *testing.T) {
	sess := fetch.New()
	p, err := LoadWith(context.Background(), sess, "../../testdata/wide-table.html", 40, nil)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if err := p.SetDisplay(DisplayMD, sess, context.Background(), 40); err != nil {
		t.Fatalf("markdown view: %v", err)
	}
	md := strings.Join(lineTexts(p.Lines), "\n")
	for _, want := range []string{
		"Staat: Albanien",
		"Amtssprache: Albanisch",
		"Hauptstadt: Tirana",
		"Einwohner: 2.930.187",
		"Staat: Andorra",
	} {
		if !strings.Contains(md, want) {
			t.Fatalf("%q is missing:\n%s", want, md)
		}
	}
	if strings.Contains(md, "Staat |") {
		t.Fatalf("the wide table is still a grid:\n%s", md)
	}
	// The narrow table further down still fits and stays one.
	if !strings.Contains(md, "Name | Wert") {
		t.Fatalf("the small table was taken apart too:\n%s", md)
	}
	// A row's fields stay together: next field right after, next row after a gap.
	if !strings.Contains(md, "Staat: Albanien\nAmtssprache: Albanisch") {
		t.Fatalf("the fields of one row are not together:\n%s", md)
	}
}
