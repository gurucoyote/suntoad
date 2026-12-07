package textpdf

import (
	"bytes"
	"image"
	"image/color"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gurucoyote/suntoad/internal/ocr/blocks"
)

// page is a white sheet with two known line boxes, so the test does not depend
// on a scanner or on the OCR weights.
func page(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.White)
		}
	}
	return img
}

func twoBlocks() []blocks.Block {
	return []blocks.Block{
		{
			Box:   [4]int{100, 100, 900, 160},
			Lines: []string{"Grüße aus der Erkennung"},
		},
		{
			Box:   [4]int{100, 200, 900, 260},
			Lines: []string{"Zweite Zeile mit Umlauten: äöüß"},
		},
	}
}

// TestTextLayerIsFoundByAPDFReader: the point of the layer is that another
// program finds the words. pdftotext is that program, and the font has to be
// embedded with a Unicode map - without it the reader gets glyph numbers.
func TestTextLayerIsFoundByAPDFReader(t *testing.T) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext not installed")
	}
	data, _, err := Build(page(1000, 1400), twoBlocks(), DefaultOptions())
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	path := filepath.Join(t.TempDir(), "scan.pdf")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	out, err := exec.Command("pdftotext", path, "-").Output()
	if err != nil {
		t.Fatalf("pdftotext: %v", err)
	}
	text := string(out)
	for _, want := range []string{"Grüße aus der Erkennung", "Zweite Zeile mit Umlauten", "äöüß"} {
		if !strings.Contains(text, want) {
			t.Errorf("pdftotext does not find %q:\n%s", want, text)
		}
	}
}

// TestFontIsEmbeddedWithUnicode: an embedded font alone is not enough; a
// reader needs the Unicode map to turn glyphs back into characters.
func TestFontIsEmbeddedWithUnicode(t *testing.T) {
	if _, err := exec.LookPath("pdffonts"); err != nil {
		t.Skip("pdffonts not installed")
	}
	data, _, err := Build(page(1000, 1400), twoBlocks(), DefaultOptions())
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	path := filepath.Join(t.TempDir(), "scan.pdf")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	out, err := exec.Command("pdffonts", path).Output()
	if err != nil {
		t.Fatalf("pdffonts: %v", err)
	}
	lines := strings.Split(string(out), "\n")
	if len(lines) < 3 {
		t.Fatalf("pdffonts printed no font line:\n%s", out)
	}
	fontLine := lines[2]
	if !strings.Contains(fontLine, " yes ") {
		t.Errorf("font is not embedded: %s", fontLine)
	}
	if !strings.Contains(fontLine, "yes") || strings.Contains(fontLine, " no ") {
		t.Errorf("font has no Unicode map: %s", fontLine)
	}
}

// TestNoTextMeansNoTextLayer: an empty page must stay a valid PDF with the
// picture and nothing else. A page without text that still claims text would
// make a reader report words that nobody said.
func TestEmptyPageIsStillAValidPDF(t *testing.T) {
	data, _, err := Build(page(200, 300), nil, DefaultOptions())
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF")) {
		t.Fatalf("no PDF header: %q", data[:10])
	}
	if bytes.Contains(data, []byte("BT")) {
		t.Errorf("a page without text contains a text object")
	}
}
