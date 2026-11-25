package main

import (
	"testing"

	"suntoad/internal/browser"
)

// sourceApp builds an app whose page is a text document with source lines.
func sourceApp(t *testing.T, content string) *app {
	t.Helper()
	a := newTestApp(t, textLines(3))
	a.page.Src = browser.SplitSource("notiz.md", []byte(content))
	a.page.URL = "file:///tmp/notiz.md"
	return a
}

// TestToggleSourceShowsTheFilesLines: R puts the source in front and R again
// goes back to the laid-out page.
func TestToggleSourceShowsTheFilesLines(t *testing.T) {
	a := sourceApp(t, "eins\nzwei\ndrei\n")
	before := a.page
	a.toggleSource()
	if !a.srcActive() {
		t.Fatalf("the source view did not open (%s)", a.msg)
	}
	if len(a.page.Lines) != 3 || a.page.Lines[1].Text != "zwei" {
		t.Fatalf("the source view shows %d lines, second %q", len(a.page.Lines), a.page.Lines[1].Text)
	}
	a.toggleSource()
	if a.page != before {
		t.Fatal("R did not go back to the reading view")
	}
	if a.srcActive() {
		t.Fatal("the source view is still marked open")
	}
}

// TestToggleSourceNeedsATextDocument: a page without source lines says so
// instead of opening an empty view.
func TestToggleSourceNeedsATextDocument(t *testing.T) {
	a := newTestApp(t, textLines(3))
	a.toggleSource()
	if a.srcActive() {
		t.Fatal("a page without source opened a source view")
	}
	if a.msg == "" {
		t.Fatal("no message for a page without source")
	}
}

// TestSourceViewMapsTheCursorLine: the source line under the cursor is the line
// the editor would change, also after a wrap put it on several screen lines.
func TestSourceViewMapsTheCursorLine(t *testing.T) {
	long := "eine sehr lange Zeile, die an einer schmalen Breite mehrfach umbrochen wird und deshalb auf mehreren Bildschirmzeilen steht"
	a := sourceApp(t, "kurz\n"+long+"\nende\n")
	a.toggleSource()
	// Walk every screen line that belongs to source line 1.
	seen := 0
	for row := 0; row < len(a.page.Lines); row++ {
		a.view.CursorRow = row
		if a.sourceLine() == 1 {
			seen++
		}
	}
	if seen < 2 {
		t.Fatalf("source line 1 is on %d screen lines", seen)
	}
	a.view.CursorRow = 0
	if got := a.sourceLine(); got != 0 {
		t.Fatalf("the first screen line maps to source line %d", got)
	}
}

// TestSourceViewSurvivesANewWidth: after a resize the view is laid out again and
// the cursor stays on its source line.
func TestSourceViewSurvivesANewWidth(t *testing.T) {
	long := "eine sehr lange Zeile, die bei achtzig Spalten zwei Bildschirmzeilen fuellt und bei dreissig deutlich mehr"
	a := sourceApp(t, "kopf\n"+long+"\nende\n")
	a.toggleSource()
	wide := len(a.page.Lines)
	a.rebuildSource(30)
	if len(a.page.Lines) <= wide {
		t.Fatalf("the narrow width made %d lines, the wide one %d", len(a.page.Lines), wide)
	}
	a.view.CursorRow = 1
	if got := a.sourceLine(); got != 1 {
		t.Fatalf("the cursor sits on source line %d after the resize", got)
	}
	if got := a.src.doc.Src.Lines[1]; got != long {
		t.Fatalf("the source line changed: %q", got)
	}
}
