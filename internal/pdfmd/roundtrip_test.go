package pdfmd

import (
	"os"
	"strings"
	"testing"

	"github.com/gurucoyote/suntoad/internal/pdfdoc"
)

// TestLinkTargetSurvivesTheRoundTrip: the address of a link is not on the
// structure element, it is on the annotation the element points at with an
// object reference. Reading the text without following that reference gave a
// sentence that mentioned a link and could not be followed - exactly the half a
// browser cannot use (suntoad-2g7.9).
func TestLinkTargetSurvivesTheRoundTrip(t *testing.T) {
	out := t.TempDir() + "/probe.pdf"
	if _, _, err := pdfdoc.BuildWith("../../testdata/probe.html", out, pdfdoc.Options{Tagged: true}); err != nil {
		t.Fatalf("build: %v", err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	page, err := HTML(data)
	if err != nil {
		t.Fatalf("HTML: %v", err)
	}
	if !strings.Contains(page, `<a href="https://example.com/">`) {
		t.Errorf("the link target did not survive:\n%s", page)
	}
	if !strings.Contains(page, "Der zweite Absatz") {
		t.Errorf("the sentence around the link got lost:\n%s", page)
	}
}

// TestLinkWithoutTargetKeepsItsText: a link annotation without a URI action is
// still text. Dropping the words because the target is missing would hide a
// sentence the page shows.
func TestLinkWithoutTargetKeepsItsText(t *testing.T) {
	e := &structElem{role: "/P"}
	e.kids = []any{&structElem{role: "/Link", kids: []any{}}}
	if html := htmlTree(e, structText{}, ""); strings.Contains(html, "<a ") {
		t.Errorf("an empty link element produced an anchor: %s", html)
	}
}

// TestHTMLOfOurOwnTaggedPDF: the round trip that matters. suntoad writes a
// tagged PDF from an HTML page; reading that PDF back has to give the
// structures the page had - a heading, a list, a table with its head row -
// because the structure tree is what a tagged PDF carries. Without the tree the
// reader has to guess, which is the fallback, not the claim.
func TestHTMLOfOurOwnTaggedPDF(t *testing.T) {
	out := t.TempDir() + "/probe.pdf"
	if _, _, err := pdfdoc.BuildWith("../../testdata/probe.html", out, pdfdoc.Options{Tagged: true}); err != nil {
		t.Fatalf("build: %v", err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	page, err := HTML(data)
	if err != nil {
		t.Fatalf("HTML: %v", err)
	}
	for _, want := range []string{"<h1", "<h2", "<p>", "<li>", "<table", "<th"} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q:\n%s", want, page)
		}
	}
	for _, want := range []string{"Kapitel eins", "Erster Punkt", "Alpha"} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks the text %q:\n%s", want, page)
		}
	}
	t.Logf("read back:\n%s", page)
}
