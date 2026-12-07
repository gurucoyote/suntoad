package browser

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gurucoyote/suntoad/fetch"
	"github.com/gurucoyote/suntoad/nav"
)

const sampleMD = `---
lang: de
---

# Überschrift eins

Ein Absatz mit einem [Link zu Beispiel](https://example.com/x) darin und
etwas **fettem** Text.

## Zweite Ebene

- erster Punkt
- zweiter Punkt mit [relativem Link](zweite.md)

1. nummeriert eins
2. nummeriert zwei

` + "```\ncode steht hier\n```\n"

// TestMarkdownFileNavigatesLikeAPage is the acceptance of the feature request:
// a Markdown file gets headings, lists and links, so h, Tab and Enter work as
// on any web page.
func TestMarkdownFileNavigatesLikeAPage(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "probe.md")
	if err := os.WriteFile(file, []byte(sampleMD), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "zweite.md"), []byte("# Zweite\n\nInhalt.\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := Load(ctx, fetch.New(), file, 70)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if p.Title != "Überschrift eins" {
		t.Errorf("title = %q, want the first heading", p.Title)
	}

	// Headings: h jumps between them, so they must be marked.
	var levels []int
	for _, l := range p.Lines {
		if l.Heading > 0 {
			levels = append(levels, l.Heading)
		}
	}
	if len(levels) != 2 || levels[0] != 1 || levels[1] != 2 {
		t.Fatalf("heading levels in the lines: %v, want [1 2]", levels)
	}
	if row, ok := p.Nav.Seek(0, nav.Heading, 0, 1); !ok || row == 0 {
		t.Errorf("no heading below the top: row %d, ok %v", row, ok)
	}

	// Links: absolute and relative both have to be followable.
	var hrefs []string
	for _, l := range p.Lines {
		for _, lk := range l.Links {
			hrefs = append(hrefs, lk.Href)
		}
	}
	joined := strings.Join(hrefs, " ")
	if !strings.Contains(joined, "https://example.com/x") {
		t.Errorf("absolute link missing: %v", hrefs)
	}
	if !strings.Contains(joined, "zweite.md") {
		t.Errorf("relative link missing: %v", hrefs)
	}

	// Lists: the list start is what l jumps to.
	if n := p.Nav.Count(nav.List); n == 0 {
		t.Errorf("no list found in the Markdown page")
	}

	// Text survives, and the front matter does not become body text.
	all := pageText(p)
	if !strings.Contains(all, "erster Punkt") || !strings.Contains(all, "code steht hier") {
		t.Errorf("text missing:\n%s", all)
	}
	if strings.Contains(all, "lang: de") {
		t.Errorf("front matter leaked into the text:\n%s", all)
	}
}

// TestMarkdownLinkToMarkdownOpens follows a relative .md link to the page it
// names, so a README can be read as a book.
func TestMarkdownLinkToMarkdownOpens(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "start.md"), []byte("# Start\n\nWeiter bei [zwei](zwei.md).\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "zwei.md"), []byte("# Zwei\n\nDer zweite Text.\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := Load(ctx, fetch.New(), filepath.Join(dir, "start.md"), 70)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	var href string
	for _, l := range p.Lines {
		for _, lk := range l.Links {
			href = lk.Href
		}
	}
	if href == "" {
		t.Fatalf("no link on the start page:\n%s", pageText(p))
	}
	next, err := Load(ctx, fetch.New(), href, 70)
	if err != nil {
		t.Fatalf("Load %q: %v", href, err)
	}
	if !strings.Contains(pageText(next), "Der zweite Text") {
		t.Errorf("the linked Markdown file did not render:\n%s", pageText(next))
	}
}
