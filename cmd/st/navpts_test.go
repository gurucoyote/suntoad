package main

import (
	"testing"

	"github.com/gurucoyote/suntoad/internal/browser"
	"github.com/gurucoyote/suntoad/nav"
)

func TestBuiltPageHeadingsAreNavPoints(t *testing.T) {
	p := browser.BuiltPage("shell", []browser.Line{
		{Text: "$ pwd", Heading: 1},
		{Text: "/root"},
		{Text: "$ ls", Heading: 1},
		{Text: "a b c"},
	})
	if line, ok := p.Nav.First(nav.Heading, 1); !ok || line != 0 {
		t.Fatalf("erste Überschrift: %d %v", line, ok)
	}
	if line, ok := p.Nav.Seek(0, nav.Heading, 1, 1); !ok || line != 2 {
		t.Fatalf("nächste Überschrift: %d %v", line, ok)
	}
}
