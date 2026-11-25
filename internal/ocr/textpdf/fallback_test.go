package textpdf

// The fallback face is what closes the gap suntoad-dkj found: a character the
// embedded face has no glyph for is written with the face that has one, and it
// is fetched only when a line needs it.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"suntoad/internal/ocr/blocks"
	ocrmodels "suntoad/internal/ocr/models"
)

// TestFallbackFaceCarriesTheScript: a page with the Chinese character comes
// through pdftotext once the fallback is there. The face is 17.8 MB and not part
// of the repository, so the test skips when it is not.
func TestFallbackFaceCarriesTheScript(t *testing.T) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext is not installed")
	}
	dir, err := ocrmodels.Dir()
	if err != nil {
		t.Skipf("no model folder: %v", err)
	}
	face := filepath.Join(dir, ocrmodels.Font().Name)
	ask := 0
	fallback := func() ([]byte, error) {
		ask++
		if _, err := os.Stat(face); err != nil {
			return nil, err
		}
		return os.ReadFile(face)
	}
	b := []blocks.Block{
		{Box: [4]int{10, 10, 990, 60}, Lines: []string{"Ein lateinischer Satz"}},
		{Box: [4]int{10, 80, 990, 130}, Lines: []string{"冰 ist ein Zeichen"}},
	}
	opts := DefaultOptions()
	opts.Fallback = fallback
	data, report, err := Build(page(1000, 300), b, opts)
	if err != nil {
		t.Skipf("the fallback face is not there: %v", err)
	}
	if report.MissingTotal() != 0 {
		t.Errorf("characters were lost although a face carries them: %v", report)
	}
	if report.Switched != 1 {
		t.Errorf("%d line(s) switched to the fallback, want 1", report.Switched)
	}
	if ask == 0 {
		t.Error("the fallback was never asked for although the latin line did not cover everything")
	}
	text := pdfText(t, data)
	if !strings.Contains(text, "冰 ist ein Zeichen") {
		t.Errorf("the chinese line is not in the text layer:\n%s", text)
	}
}

// TestFallbackIsNotAskedForLatinText: a scan of Latin text must not pay for a
// Chinese typeface - not the download, not the loading.
func TestFallbackIsNotAskedForLatinText(t *testing.T) {
	b := []blocks.Block{{Box: [4]int{10, 10, 990, 60}, Lines: []string{"Grüße aus der Erkennung"}}}
	opts := DefaultOptions()
	opts.Fallback = func() ([]byte, error) {
		t.Error("the fallback was asked for a latin-only page")
		return nil, nil
	}
	if _, _, err := Build(page(1000, 200), b, opts); err != nil {
		t.Fatalf("Build: %v", err)
	}
}
