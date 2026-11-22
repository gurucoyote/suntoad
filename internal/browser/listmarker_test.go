package browser

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"suntoad/fetch"
)

// TestListsCarryMarkers is the acceptance of Martin's request of 2026-11-19:
// a list in the display shows its items as items, unordered with a bullet,
// ordered with a number, nested indented - and a link inside an item keeps
// its column, so Tab still lands on it.
func TestListsCarryMarkers(t *testing.T) {
	const page = `<!doctype html><html lang="de"><head><title>Listen</title></head><body>
<h1>Listen</h1>
<ul>
  <li>Äpfel</li>
  <li>Birnen mit <a href="https://example.com/birne">Verweis</a></li>
</ul>
<ol start="5">
  <li>fünf</li>
  <li>sechs</li>
</ol>
<ul>
  <li>oben
    <ul><li>tiefer</li></ul>
  </li>
</ul>
<ol>
  <li>eins
    <ol><li>eins-a</li></ol>
  </li>
</ol>
<p>Kein Listeneintrag.</p>
</body></html>`
	p := loadPage(t, page)
	lines := texts(p)

	want := []string{
		"# Listen",
		"• Äpfel",
		"• Birnen mit Verweis",
		"5. fünf",
		"6. sechs",
		"• oben",
		"  • tiefer",
		"1. eins",
		"  1. eins-a",
		"Kein Listeneintrag.",
	}
	for _, w := range want {
		if !hasLine(lines, w) {
			t.Errorf("missing line %q in:\n%s", w, strings.Join(lines, "\n"))
		}
	}

	// The link sits in an item with a bullet in front of it: its column has to
	// count the marker, or Tab and Enter land on the wrong text.
	var linkLine *Line
	for i := range p.Lines {
		if len(p.Lines[i].Links) > 0 {
			linkLine = &p.Lines[i]
		}
	}
	if linkLine == nil {
		t.Fatalf("no link found:\n%s", strings.Join(lines, "\n"))
	}
	lk := linkLine.Links[0]
	runes := []rune(linkLine.Text)
	if got := string(runes[lk.Col : lk.Col+len([]rune(lk.Text))]); got != lk.Text {
		t.Errorf("link column %d points at %q in %q", lk.Col, got, linkLine.Text)
	}

	// The paragraph after the lists must not be marked.
	if hasLine(lines, "• Kein Listeneintrag.") {
		t.Errorf("a paragraph outside a list got a marker")
	}
}

// loadPage loads inline HTML through a data-free route: a file the test
// writes, so the same code path as a real page runs.
func loadPage(t *testing.T, html string) *Page {
	t.Helper()
	dir := t.TempDir()
	file := dir + "/seite.html"
	if err := os.WriteFile(file, []byte(html), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := Load(ctx, fetch.New(), file, 70)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return p
}

func texts(p *Page) []string {
	out := make([]string, 0, len(p.Lines))
	for _, l := range p.Lines {
		if strings.TrimSpace(l.Text) == "" {
			continue
		}
		out = append(out, l.Text)
	}
	return out
}

func hasLine(lines []string, want string) bool {
	for _, l := range lines {
		if l == want {
			return true
		}
	}
	return false
}
