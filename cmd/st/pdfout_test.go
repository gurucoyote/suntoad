package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gurucoyote/suntoad/fetch"
)

// TestPDFOutOfALocalFile: the headless document path works from a plain file,
// without a browser and without the network - that is the engine way.
func TestPDFOutOfALocalFile(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "seite")
	code := writePDF(context.Background(), fetch.New(), "engine", "",
		filepath.Join("..", "..", "testdata", "probe.html"), 80, out, 30*time.Second)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	// The extension is added when the caller leaves it off (they asked for a
	// file, and a PDF without .pdf is a file nobody opens).
	name := out + ".pdf"
	raw, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("no document: %v", err)
	}
	if !strings.HasPrefix(string(raw), "%PDF-") {
		t.Fatalf("not a PDF: %q", string(raw[:8]))
	}
	if len(raw) < 2000 {
		t.Fatalf("the document is empty: %d bytes", len(raw))
	}
}

// TestPDFOutSaysWhenThereIsNothingToBuild: a file that holds no HTML is refused
// instead of producing an empty document.
func TestPDFOutSaysWhenThereIsNothingToBuild(t *testing.T) {
	dir := t.TempDir()
	empty := filepath.Join(dir, "leer.html")
	if err := os.WriteFile(empty, []byte("   \n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "leer.pdf")
	if code := writePDF(context.Background(), fetch.New(), "engine", "", empty, 80, out, 5*time.Second); code == 0 {
		t.Fatalf("an empty page became a document")
	}
	if _, err := os.Stat(out); err == nil {
		t.Fatalf("a document was written anyway")
	}
}
