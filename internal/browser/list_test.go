package browser

import (
	"testing"

	"github.com/gurucoyote/suntoad/nav"
)

// TestListPageRowsAreLinks checks the shape the history view relies on: every
// row is a link, so Enter and Tab work there like on any page.
func TestListPageRowsAreLinks(t *testing.T) {
	p := ListPage("Verlauf", []ListItem{
		{Text: "19.11. 18:28  Wikipedia  https://de.wikipedia.org/wiki/X", Href: "https://de.wikipedia.org/wiki/X"},
		{Text: "19.11. 18:20  DuckDuckGo  https://lite.duckduckgo.com/lite/", Href: "https://lite.duckduckgo.com/lite/"},
	})
	if !p.Built {
		t.Error("a list page must be marked as built, so a resize rebuilds it")
	}
	if len(p.Lines) != 2 {
		t.Fatalf("lines: %d, want 2", len(p.Lines))
	}
	for i, l := range p.Lines {
		if len(l.Links) != 1 {
			t.Fatalf("line %d has %d links, want 1", i, len(l.Links))
		}
		if l.Links[0].Col != 0 {
			t.Errorf("line %d: link starts at column %d, want 0", i, l.Links[0].Col)
		}
	}
	if got := p.Lines[0].Links[0].Href; got != "https://de.wikipedia.org/wiki/X" {
		t.Errorf("first row leads to %q", got)
	}
	// The jump index has to see them as links, or Tab would skip the list.
	if n := p.Nav.Count(nav.Link); n != 2 {
		t.Errorf("the index counts %d links, want 2", n)
	}
	if row, ok := p.Nav.Seek(0, nav.Link, 0, 1); !ok || row != 1 {
		t.Errorf("next link from row 0: row %d, ok %v", row, ok)
	}
}
