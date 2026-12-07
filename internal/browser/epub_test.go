package browser

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gurucoyote/suntoad/fetch"
	"github.com/gurucoyote/suntoad/internal/epub"
)

// TestEPUBIsReadAsAPage: a book is a ZIP of XHTML chapters, so the browser lays
// out the chapters themselves instead of a rebuilt text. The fixture is built by
// this house's own EPUB writer from the probe page: what goes in has to come out,
// otherwise the reader is silently mangling books.
func TestEPUBIsReadAsAPage(t *testing.T) {
	src, err := os.ReadFile("../../testdata/probe.html")
	if err != nil {
		t.Fatalf("read probe: %v", err)
	}
	var book bytes.Buffer
	load := func(raw string) ([]byte, error) {
		return nil, os.ErrNotExist // the probe page has no pictures
	}
	if _, err := epub.FromHTML(&book, src, "file:///probe/", epub.Meta{Title: "Probe", Lang: "de"}, load); err != nil {
		t.Fatalf("build book: %v", err)
	}
	file := filepath.Join(t.TempDir(), "probe.epub")
	if err := os.WriteFile(file, book.Bytes(), 0o644); err != nil {
		t.Fatalf("write book: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := Load(ctx, fetch.New(), file, 70)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	text := pageText(p)
	for _, want := range []string{"Kapitel eins", "Erster Punkt", "Alpha"} {
		if !strings.Contains(text, want) {
			t.Errorf("page text lacks %q:\n%s", want, text)
		}
	}
	heading := false
	for _, l := range p.Lines {
		if l.Heading == 1 {
			heading = true
		}
	}
	if !heading {
		t.Errorf("no level one heading: h would have nothing to jump to")
	}
}

// TestEPUBWithoutTextIsRefused: a container that is not a book must not end as an
// empty page. The reader names the reason instead.
func TestBrokenEPUBIsReported(t *testing.T) {
	file := filepath.Join(t.TempDir(), "kaputt.epub")
	raw := []byte("PK\x03\x04 application/epub+zip but no chapters")
	if err := os.WriteFile(file, raw, 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := Load(ctx, fetch.New(), file, 70); err == nil {
		t.Fatalf("a broken container was read as a page without complaint")
	}
}
