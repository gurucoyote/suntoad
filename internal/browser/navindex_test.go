package browser

import (
	"testing"

	"github.com/gurucoyote/suntoad/nav"
)

// TestNavIndexFindsWhatTheKeysJumpTo is the acceptance of suntoad-chm on the
// data side: the index the reading keys use names the headings with their
// level, the first line of a list, the links and the fields - and a button is
// not an edit field.
func TestNavIndexFindsWhatTheKeysJumpTo(t *testing.T) {
	p := load(t, "../../testdata/probe.html", 60)

	var headings []int
	for _, e := range p.Nav.Entries() {
		if e.Kind == nav.Heading {
			headings = append(headings, e.Level)
		}
	}
	if len(headings) != 2 || headings[0] != 1 || headings[1] != 2 {
		t.Errorf("headings: %v, want levels [1 2]", headings)
	}
	if line, ok := p.Nav.First(nav.Heading, 0); !ok || p.Lines[line].Heading != 1 {
		t.Errorf("first heading: line %d (%v)", line, ok)
	}
	if n := p.Nav.Count(nav.Link); n != 1 {
		t.Errorf("links: %d, want 1", n)
	}
	// One list of two items: the index names the beginning, not both items.
	if n := p.Nav.Count(nav.List); n != 1 {
		t.Errorf("list starts: %d, want 1", n)
	}
	if line, ok := p.Nav.First(nav.List, 0); !ok || p.Lines[line].Text != "• Erster Punkt" {
		t.Errorf("first list line: %d (%v), text %q", line, ok, p.Lines[line].Text)
	}

	f := load(t, "../../testdata/form.html", 60)
	var fields, buttons int
	for _, e := range f.Nav.Entries() {
		if e.Kind != nav.Field {
			continue
		}
		if f.Lines[e.Line].Field >= 0 && f.Fields[f.Lines[e.Line].Field].Type == "submit" {
			buttons++
		} else {
			fields++
		}
	}
	if buttons != 0 {
		t.Errorf("%d buttons are offered as edit fields", buttons)
	}
	if fields != 6 { // q, benutzer, passwort, merken, sprache, notiz
		t.Errorf("edit fields: %d, want 6", fields)
	}
}

// TestNavIndexHasAHeadingLevelForEachLine is what key 1-6 depends on: the
// level has to be there, line by line, not guessed from the text.
func TestNavIndexHasAHeadingLevelForEachLine(t *testing.T) {
	p := load(t, "../../testdata/probe.html", 60)
	for _, e := range p.Nav.Entries() {
		if e.Kind != nav.Heading {
			continue
		}
		if got := p.Lines[e.Line].Heading; got != e.Level {
			t.Errorf("line %d: index says level %d, line says %d", e.Line, e.Level, got)
		}
		if e.Level < 1 || e.Level > 6 {
			t.Errorf("line %d: level %d out of range", e.Line, e.Level)
		}
	}
}
