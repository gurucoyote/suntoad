package browser

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gurucoyote/suntoad/fetch"
)

// TestLocalPageHasItsTitle: a local file carries the name in <title> like a
// fetched page does. Before this, `st testdata/probe.html` showed no title at all
// (suntoad-5k9).
func TestLocalPageHasItsTitle(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "probe.html")
	page := `<!doctype html><html><head><title>Probe mit Titel</title></head>` +
		`<body><h1>Kapitel eins</h1><p>Ein Absatz.</p></body></html>`
	if err := os.WriteFile(path, []byte(page), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	p, err := Load(ctx, fetch.New(), path, 70)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if p.Title != "Probe mit Titel" {
		t.Fatalf("title %q, want %q", p.Title, "Probe mit Titel")
	}
}

// TestALocalPageWithoutATitleStaysEmpty: no <title>, no invented name.
func TestALocalPageWithoutATitleStaysEmpty(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "ohne.html")
	if err := os.WriteFile(path, []byte(`<html><body><p>nur text</p></body></html>`), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	p, err := Load(ctx, fetch.New(), path, 70)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if p.Title != "" {
		t.Fatalf("a title was invented: %q", p.Title)
	}
}
