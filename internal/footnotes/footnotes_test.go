package footnotes

import (
	"strings"
	"testing"

	"golang.org/x/net/html"
)

// TestMarkerBecomesMarkdown: the superscript link goes, "[^n]" stands in its
// place, and one definition per note comes back - without the return arrow.
func TestMarkerBecomesMarkdown(t *testing.T) {
	page := `<html><body>
<p>Behauptung eins<sup id="cite_ref-1"><a href="#cite_note-1">[1]</a></sup> und
Behauptung zwei<sup><a href="#cite_note-2">[2]</a></sup>.</p>
<ol>
<li id="cite_note-1"><span class="mw-cite-backlink"><a href="#cite_ref-1">↑</a></span>
<span class="reference-text">Erste Quelle, ein Buch.</span></li>
<li id="cite_note-2"><span class="mw-cite-backlink"><a href="#cite_ref-2">↑</a></span>
<span class="reference-text">Zweite Quelle, ein Aufsatz.</span></li>
</ol>
</body></html>`
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		t.Fatal(err)
	}
	defs := Rewrite(doc)
	if len(defs) != 2 {
		t.Fatalf("%d definitions: %v", len(defs), defs)
	}
	if defs[0] != "[^1]: Erste Quelle, ein Buch." {
		t.Fatalf("first note = %q", defs[0])
	}
	if defs[1] != "[^2]: Zweite Quelle, ein Aufsatz." {
		t.Fatalf("second note = %q", defs[1])
	}
	var b strings.Builder
	if err := html.Render(&b, doc); err != nil {
		t.Fatal(err)
	}
	got := b.String()
	if !strings.Contains(got, "Behauptung eins[^1] und") {
		t.Fatalf("the marker is not in place:\n%s", got)
	}
	if strings.Contains(got, "<sup") {
		t.Fatalf("the superscript survived:\n%s", got)
	}
	if strings.Contains(got, "↑") {
		t.Fatalf("the return arrow survived:\n%s", got)
	}
}

// TestSameNoteTwiceGivesOneDefinition: a note cited twice is one definition, and
// both markers point at it.
func TestSameNoteTwiceGivesOneDefinition(t *testing.T) {
	page := `<html><body><p>a<sup><a href="#n1">[1]</a></sup> b<sup><a
href="#n1">[1]</a></sup></p><div id="n1">Die eine Quelle.</div></body></html>`
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		t.Fatal(err)
	}
	defs := Rewrite(doc)
	if len(defs) != 1 || defs[0] != "[^1]: Die eine Quelle." {
		t.Fatalf("%v", defs)
	}
}

// TestNoFootnotesNoChange: a page without footnote markers is left alone, and no
// definitions come back.
func TestNoFootnotesNoChange(t *testing.T) {
	doc, err := html.Parse(strings.NewReader(`<html><body><p>2 hoch 3
ist 8<sup>3</sup>.</p></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	// "<sup>3</sup>" without a link is not a footnote: there is nothing to
	// point at, so the marker stays as it is.
	if defs := Rewrite(doc); len(defs) != 0 {
		t.Fatalf("a plain superscript became a footnote: %v", defs)
	}
}
