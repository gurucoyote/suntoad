package pdfdoc

// The figure probe: suntoad-05f.5. tags.go in pdfcanvas turns an <img> into a
// Figure with /Alt from its alt text, and the browser announces "[Image: ...]"
// in the text view. Neither was proven for this project before: the shared probe
// testdata/probe.html has no picture, and the line counts of the browser tests
// depend on it, so a figure lives in its own probe instead of moving every
// number in every test.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// buildFigureProbe builds testdata/figure.html and returns the PDF as text.
func buildFigureProbe(t *testing.T, tagged bool) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "figur.pdf")
	if _, _, err := Build("../../testdata/figure.html", out, tagged); err != nil {
		t.Fatalf("build: %v", err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read %s: %v", out, err)
	}
	return string(b)
}

// TestFigureCarriesItsAltText is the acceptance of suntoad-05f.5: the picture is
// a Figure in the structure tree, its description is the alt text, and both
// belong to the tagged document only. A screen reader reads "Ein rotes
// Rechteck" where a sighted reader sees the picture; without /Alt it would read
// nothing and the page would lose a whole paragraph's meaning.
func TestFigureCarriesItsAltText(t *testing.T) {
	pdf := buildFigureProbe(t, true)
	if !strings.Contains(pdf, "/S /Figure") {
		t.Errorf("no /S /Figure in the structure tree:\n%s", firstN(pdf, 600))
	}
	if !strings.Contains(pdf, "/Alt (Ein rotes Rechteck)") {
		t.Errorf("the alt text is not the figure's /Alt:\n%s", firstN(pdf, 600))
	}
	// The figure has to be a structure element, not an annotation or something
	// else that happens to carry the name.
	if n := roles(pdf)["Figure"]; n != 1 {
		t.Errorf("want exactly one Figure, got %d: %v", n, roles(pdf))
	}
}

// TestUntaggedHasNoFigure keeps the first test honest: with tagging off, none of
// this may appear. A test that passes because tagging is always on proves
// nothing.
func TestUntaggedHasNoFigure(t *testing.T) {
	pdf := buildFigureProbe(t, false)
	for _, unwanted := range []string{"/S /Figure", "/Alt (Ein rotes Rechteck)"} {
		if strings.Contains(pdf, unwanted) {
			t.Errorf("untagged PDF contains %q", unwanted)
		}
	}
}

// firstN keeps a failure readable in a screen reader.
func firstN(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
