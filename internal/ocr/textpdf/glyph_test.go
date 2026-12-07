package textpdf

// The embedded face covers Latin, Greek and Cyrillic - and nothing else. A
// character outside its character map cannot be written, and until suntoad-dkj
// it vanished without a word: the page looked complete and was not.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gurucoyote/suntoad/internal/ocr/blocks"
)

// pdfText reads a written PDF back with poppler, the reader a screenreader user
// would use.
func pdfText(t *testing.T, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "probe.pdf")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("pdftotext", path, "-").Output()
	if err != nil {
		t.Fatalf("pdftotext: %v", err)
	}
	return string(out)
}

// TestMissingGlyphsAreReported: Cyrillic comes through (Lora has it), the
// Chinese character does not - and the report names it.
func TestMissingGlyphsAreReported(t *testing.T) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext is not installed")
	}
	// Three blocks, one line each: a block is drawn at its own box, so this is
	// how three separate lines land on three separate places.
	b := []blocks.Block{
		{Box: [4]int{10, 10, 990, 60}, Lines: []string{"Ein lateinischer Satz"}},
		{Box: [4]int{10, 80, 990, 130}, Lines: []string{"Привет из России"}},
		{Box: [4]int{10, 150, 990, 200}, Lines: []string{"冰 ist ein Zeichen"}},
	}
	data, report, err := Build(page(1000, 400), b, DefaultOptions())
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if report.MissingTotal() != 1 {
		t.Errorf("missing = %d, want exactly the one chinese character: %v", report.MissingTotal(), report)
	}
	if r := report.MissingRunes(); len(r) != 1 || r[0] != '冰' {
		t.Errorf("the report names %q, want the chinese character", string(r))
	}
	if !strings.Contains(report.String(), "冰") {
		t.Errorf("the message does not name the character: %q", report.String())
	}

	text := pdfText(t, data)
	if !strings.Contains(text, "Привет") {
		t.Errorf("the cyrillic word is not in the text layer:\n%s", text)
	}
	if strings.Contains(text, "冰") {
		t.Log("the chinese character did come through - the face has grown, the report would be wrong")
	}
	// What the font can carry is written: the rest of the line survives.
	if !strings.Contains(text, "ist ein Zeichen") {
		t.Errorf("the readable part of the line is lost too:\n%s", text)
	}
}

// TestNothingMissingOnLatinText: the ordinary case reports no gap, so the
// message means something when it appears.
func TestNothingMissingOnLatinText(t *testing.T) {
	b := []blocks.Block{{Box: [4]int{10, 10, 990, 200}, Lines: []string{"Grüße aus der Erkennung"}}}
	_, report, err := Build(page(1000, 300), b, DefaultOptions())
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if report.String() != "" {
		t.Errorf("a latin page reports a gap: %q", report.String())
	}
	if report.Written == 0 {
		t.Error("no character was counted as written")
	}
}
