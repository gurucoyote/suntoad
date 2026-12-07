package textpdf

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gurucoyote/suntoad/internal/ocr/blocks"
)

// TestRotatedLinesAreWrittenWhereTheyAre is the regression of a bug that cost
// two rounds: a line read at 90 or 180 degrees was written with the font size
// taken from the wrong side of its box, or from a corner where the turn carried
// it off the page. The text was recognised and the PDF did not have it, so a
// reader stayed silent about exactly the sideways writing.
func TestRotatedLinesAreWrittenWhereTheyAre(t *testing.T) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext not installed")
	}
	b := []blocks.Block{
		{Box: [4]int{100, 100, 800, 150}, Lines: []string{"Waagerecht gelesen"}},
		{Box: [4]int{850, 200, 880, 700}, Rotation: 90, Lines: []string{"Senkrecht von unten"}},
		{Box: [4]int{100, 800, 800, 850}, Rotation: 180, Lines: []string{"Kopfueber gedruckt"}},
	}
	// One line each, so every line is placed by its block's box.
	data, _, err := Build(page(1000, 1000), b, DefaultOptions())
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	path := filepath.Join(t.TempDir(), "rot.pdf")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("pdftotext", path, "-").Output()
	if err != nil {
		t.Fatalf("pdftotext: %v", err)
	}
	text := strings.Join(strings.Fields(string(out)), " ")
	for _, want := range []string{"Waagerecht", "Senkrecht", "Kopfueber"} {
		if !strings.Contains(text, want) {
			t.Errorf("the word %q is not in the written page: %q", want, text)
		}
	}
}
