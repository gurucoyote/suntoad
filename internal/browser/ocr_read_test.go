package browser

import (
	"bytes"
	"context"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-pdfkit/pdfkit"

	"github.com/gurucoyote/suntoad/fetch"
	ocrmodels "github.com/gurucoyote/suntoad/internal/ocr/models"
	"github.com/gurucoyote/suntoad/internal/ocrtest"
	"github.com/gurucoyote/suntoad/internal/pdfdoc"
)

// scannedPDF builds a PDF that has no text at all: one page, one picture. That
// is what a scanner gives, and it is the input this path is for.
func scannedPDF(t *testing.T) string {
	t.Helper()
	picture := ocrtest.TextPNG(t, "Hallo Welt", "Zweite Zeile")
	html := `<html><body style="margin:0"><img src="file://` + picture + `" style="width:100%"></body></html>`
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
	// The cache is off here on purpose: this test is about reading and about
	// the warning, and a page that was read in an earlier run would answer from
	// the cache instead.
	NoOCRCache = true
	defer func() { NoOCRCache = false }()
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
	// The warning names the cost before anything is read, so nobody sits in
	// front of a terminal that seems dead for a minute (suntoad-ehc).
	found := false
	for _, s := range said {
		if strings.Contains(s, "needs OCR, about") {
			found = true
		}
	}
	if !found {
		t.Errorf("no warning with an estimate: %v", said)
	}
}

// scannedPDFPages builds a scan of n pages: the same card on every page and no
// text anywhere, which is what a scanner gives.
func scannedPDFPages(t *testing.T, n int) string {
	t.Helper()
	f, err := os.Open(ocrtest.TextPNG(t, "Hallo Welt", "Zweite Zeile"))
	if err != nil {
		t.Fatalf("picture: %v", err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("picture: %v", err)
	}
	doc := pdfkit.New(pdfkit.Options{Producer: "suntoad", Compress: true})
	for range n {
		page := doc.AddPage(pdfkit.PageSize{Width: 595, Height: 842})
		page.DrawImage(img, pdfkit.Rect{X: 0, Y: 0, Width: 595, Height: 842})
	}
	out := filepath.Join(t.TempDir(), "scan.pdf")
	var buf bytes.Buffer
	if err := doc.Write(&buf); err != nil {
		t.Fatalf("write the scan: %v", err)
	}
	if err := os.WriteFile(out, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("write the scan: %v", err)
	}
	return out
}

// TestOnlyTheFirstPagesAreRead: a long scan is not read while nobody looks at
// it. The first pages come at once, the rest after the reader asks - and until
// then the page says how much is left (suntoad-ehc).
func TestOnlyTheFirstPagesAreRead(t *testing.T) {
	requireModels(t)
	t.Setenv("SUNTOAD_STATE_HOME", t.TempDir())
	NoOCRCache = false
	path := scannedPDFPages(t, 4)
	p, err := LoadWith(context.Background(), fetch.New(), path, 60, nil)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if p.More == nil {
		t.Fatal("nothing more to read although three pages are unread")
	}
	text := pageText(p)
	if !strings.Contains(text, "not read yet") {
		t.Errorf("the page does not say what is left:\n%s", text)
	}
	if !strings.Contains(text, "pages 3 to 4 of 4") {
		t.Errorf("the note does not name the pages:\n%s", text)
	}
	// The second page was read as well: FirstPages is two.
	if n := strings.Count(text, "Hallo Welt"); n != 2 {
		t.Errorf("page 1 and 2 should both be there, found %d lines of that kind", n)
	}
	n, err := p.More(context.Background(), nil)
	if err != nil {
		t.Fatalf("read more: %v", err)
	}
	if n != 2 {
		t.Errorf("read %d page(s), want the two that were left", n)
	}
	if p.More != nil {
		t.Error("More is still set although every page has been read")
	}
	// Reading more changes the HTML; the lines follow a layout, as they do in
	// the browser after the key.
	sess := fetch.New()
	if err := p.Relayout(context.Background(), sess, 60); err != nil {
		t.Fatalf("lay out again: %v", err)
	}
	if strings.Contains(pageText(p), "not read yet") {
		t.Error("the note is still there although every page has been read")
	}
}

// TestSecondReadComesFromTheCache: the same page read twice costs nothing the
// second time - no OCR, no warning, no model load (suntoad-ehc).
func TestSecondReadComesFromTheCache(t *testing.T) {
	requireModels(t)
	home := t.TempDir()
	t.Setenv("SUNTOAD_STATE_HOME", home)
	NoOCRCache = false
	defer func() { NoOCRCache = false }()
	path := scannedPDF(t)
	first := 0
	if _, err := LoadWith(context.Background(), fetch.New(), path, 60, func(string) { first++ }); err != nil {
		t.Fatalf("first load: %v", err)
	}
	var said []string
	p, err := LoadWith(context.Background(), fetch.New(), path, 60, func(msg string) { said = append(said, msg) })
	if err != nil {
		t.Fatalf("second load: %v", err)
	}
	if !strings.Contains(pageText(p), "Hallo Welt") {
		t.Error("the cached text did not arrive")
	}
	for _, m := range said {
		if strings.Contains(m, "needs OCR") {
			t.Errorf("the second read warns about OCR again: %q", m)
		}
	}
	// The phases of the load are reported as well, so the cache line is one of
	// several; what matters is that it is there and that nothing warns about
	// OCR work (suntoad-3yu).
	joined := strings.Join(said, "\n")
	if !strings.Contains(joined, "from the cache") {
		t.Errorf("the second read did not come from the cache: %v", said)
	}
	if strings.Contains(joined, "needs OCR") {
		t.Errorf("the second read warns about OCR: %v", said)
	}
}

// TestNoCacheWhenSwitchedOff: the cache is a default, not a law. Switched off,
// nothing is kept and the second read reads again.
func TestNoCacheWhenSwitchedOff(t *testing.T) {
	requireModels(t)
	t.Setenv("SUNTOAD_STATE_HOME", t.TempDir())
	NoOCRCache = true
	defer func() { NoOCRCache = false }()
	path := scannedPDF(t)
	if _, err := LoadWith(context.Background(), fetch.New(), path, 60, nil); err != nil {
		t.Fatalf("first load: %v", err)
	}
	var said []string
	if _, err := LoadWith(context.Background(), fetch.New(), path, 60, func(msg string) { said = append(said, msg) }); err != nil {
		t.Fatalf("second load: %v", err)
	}
	for _, m := range said {
		if strings.Contains(m, "from the cache") {
			t.Errorf("something was cached although the cache is off: %q", m)
		}
	}
}

// requireModels skips a test when the OCR models are not in the profile: they
// are 31 MB and not part of the repository.
func requireModels(t *testing.T) {
	t.Helper()
	dir, err := ocrmodels.Dir()
	if err != nil {
		t.Skipf("no model folder: %v", err)
	}
	if err := ocrmodels.Check(dir); err != nil {
		t.Skipf("models are missing: %v", err)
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
	// The load reports its phases (suntoad-3yu); what must not appear is a word
	// about OCR, because a PDF with its own text has nothing to recognise.
	var said []string
	if _, err := LoadWith(context.Background(), fetch.New(), out, 60, func(msg string) { said = append(said, msg) }); err != nil {
		t.Fatalf("Load: %v", err)
	}
	for _, m := range said {
		if strings.Contains(m, "OCR") || strings.Contains(m, "no text layer") {
			t.Errorf("the reader spoke about OCR for a page that has text: %q", m)
		}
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
