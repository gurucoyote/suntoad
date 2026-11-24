package pdfmd

import (
	"os"
	"strings"
	"testing"

	"suntoad/internal/pdfdoc"
)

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
