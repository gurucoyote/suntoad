package browser

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"suntoad/fetch"
	ocrmodels "suntoad/internal/ocr/models"
	"suntoad/internal/pdfdoc"
)

// scannedPDF builds a PDF that has no text at all: one page, one picture. That
// is what a scanner gives, and it is the input this path is for.
func scannedPDF(t *testing.T) string {
	t.Helper()
	png, err := filepath.Abs("../../testdata/cards/card-01.png")
	if err != nil {
		t.Fatal(err)
	}
	html := `<html><body style="margin:0"><img src="file://` + png + `" style="width:100%"></body></html>`
	out := filepath.Join(t.TempDir(), "scan.pdf")
	// No chrome: a running title and a page number are text, and a page with
	// text is not scanned.
	opts := pdfdoc.Options{Tagged: true}
	if _, _, err := pdfdoc.BuildHTML([]byte(html), "file:///", "/", "scan.pdf", out, opts); err != nil {
		t.Fatalf("build the scan: %v", err)
	}
	return out
}

// TestScannedPDFIsReadWithoutAsking: a PDF without a text layer is read page by
// page, and the reader gets words instead of a message about a missing layer
// (suntoad-o80). The models are 31 MB and not part of the repository, so the
// test skips when they are not there - like the OCR engine's own tests.
func TestScannedPDFIsReadWithoutAsking(t *testing.T) {
	dir, err := ocrmodels.Dir()
	if err != nil {
		t.Skipf("no model folder: %v", err)
	}
	if err := ocrmodels.Check(dir); err != nil {
		t.Skipf("models are missing: %v", err)
	}
	path := scannedPDF(t)
	var said []string
	p, err := LoadWith(context.Background(), fetch.New(), path, 60, func(msg string) {
		said = append(said, msg)
	})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	text := pageText(p)
	if !strings.Contains(text, "Hallo Welt") {
		t.Errorf("the recognised words are not on the page:\n%s", text)
	}
	// The reader has to be told that something is happening: a page takes about
	// two seconds, and a silent terminal looks broken.
	if len(said) == 0 {
		t.Error("the reader said nothing while it worked")
	}
	found := false
	for _, s := range said {
		if strings.Contains(s, "no text layer") {
			found = true
		}
	}
	if !found {
		t.Errorf("no line about the missing text layer: %v", said)
	}
}

// TestPageWithTextIsNotRead: a page with its own text must not go through the
// recognition - it would be slower and worse.
func TestPageWithTextIsNotRead(t *testing.T) {
	out := filepath.Join(t.TempDir(), "probe.pdf")
	p, err := os.ReadFile("../../testdata/probe.html")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := pdfdoc.BuildHTML(p, "file://"+absOf(t, "../../testdata")+"/", absOf(t, "../../testdata"), "probe.pdf", out, pdfdoc.Options{Tagged: true}); err != nil {
		t.Fatalf("build: %v", err)
	}
	said := 0
	if _, err := LoadWith(context.Background(), fetch.New(), out, 60, func(string) { said++ }); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if said != 0 {
		t.Errorf("the reader spoke %d time(s) about a page that has text", said)
	}
}

func absOf(t *testing.T, path string) string {
	t.Helper()
	abs, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	return abs
}
