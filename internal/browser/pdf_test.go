package browser

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gurucoyote/suntoad/fetch"
	"github.com/gurucoyote/suntoad/internal/pdfdoc"
)

// TestPDFFileIsReadAsAPage: a PDF is not a page of text, so until now `st
// datei.pdf` printed the raw bytes. Now the PDF reader turns it into HTML and
// the ordinary path takes over: headings are marked, the text is there, and the
// title comes from the document itself.
func TestPDFFileIsReadAsAPage(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "probe.pdf")
	if _, _, err := pdfdoc.BuildWith("../../testdata/probe.html", file, pdfdoc.Options{Tagged: true}); err != nil {
		t.Fatalf("build PDF: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := Load(ctx, fetch.New(), file, 70)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if p.Title != "Kapitel eins" {
		t.Errorf("title = %q, want the document's own title", p.Title)
	}
	text := pageText(p)
	for _, want := range []string{"Kapitel eins", "Erster Punkt", "Alpha"} {
		if !strings.Contains(text, want) {
			t.Errorf("page text lacks %q:\n%s", want, text)
		}
	}
	// A link in a PDF is an annotation the structure tree points at; without
	// following that reference the browser has text that cannot be followed.
	links := 0
	for _, l := range p.Lines {
		for _, lk := range l.Links {
			if strings.Contains(lk.Href, "example.com") {
				links++
			}
		}
	}
	if links == 0 {
		t.Errorf("no link target on the page, Enter would have nothing to open")
	}
	var levels []int
	for _, l := range p.Lines {
		if l.Heading > 0 {
			levels = append(levels, l.Heading)
		}
	}
	if len(levels) == 0 {
		t.Fatalf("no heading marked, h would have nothing to jump to")
	}
	if levels[0] != 1 {
		t.Errorf("first heading level = %d, want 1", levels[0])
	}
}

// TestScannedPDFSaysThereIsNoText: a page with nothing on it stays an error
// even after the recognition - an empty page would look like a broken reader.
// Since suntoad-o80 the pages of a scan are read first; what is left here is the
// case where even that finds no word.
func TestScannedPDFSaysThereIsNoText(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "leer.html")
	if err := os.WriteFile(src, []byte("<!doctype html><html><body><p></p></body></html>"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	file := filepath.Join(dir, "leer.pdf")
	if _, _, err := pdfdoc.BuildWith(src, file, pdfdoc.Options{Tagged: true}); err != nil {
		t.Fatalf("build PDF: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	_, err := Load(ctx, fetch.New(), file, 70)
	if err == nil {
		t.Fatalf("a PDF without text was read as a page without complaint")
	}
	if !strings.Contains(err.Error(), "no text layer") {
		t.Errorf("error = %v, want it to name the missing text layer", err)
	}
}
