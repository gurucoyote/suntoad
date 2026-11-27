package main

import (
	"context"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"suntoad/internal/render/cdp"
)

// fakeSource is a page as the reading screen sees it, without a browser.
type fakeSource struct {
	lines   []cdp.Line
	title   string
	url     string
	browser string
	layout  int
}

func (f *fakeSource) Lines() []cdp.Line { return f.lines }
func (f *fakeSource) Title() string     { return f.title }
func (f *fakeSource) URL() string       { return f.url }
func (f *fakeSource) Browser() string   { return f.browser }
func (f *fakeSource) Relayout(_ context.Context, cols int) error {
	f.layout = cols
	return nil
}

// TestAddPrefix: a heading says its level, a list item says "Punkt", plain text
// stays plain. This is what a screenreader user hears structure from.
func TestAddPrefix(t *testing.T) {
	if got := addPrefix(cdp.Line{Text: "Kapitel", Level: 2}); got != "Überschrift 2: Kapitel" {
		t.Fatalf("heading gave %q", got)
	}
	if got := addPrefix(cdp.Line{Text: "Punkt", List: true}); got != "* Punkt" {
		t.Fatalf("list item gave %q", got)
	}
	if got := addPrefix(cdp.Line{Text: "Absatz"}); got != "Absatz" {
		t.Fatalf("plain line gave %q", got)
	}
}

// TestCDPReaderScrollsAndQuits: the reading screen moves the cursor and ends on
// q. The screen is simulated, so no terminal is needed.
func TestCDPReaderScrollsAndQuits(t *testing.T) {
	lines := make([]cdp.Line, 50)
	for i := range lines {
		lines[i] = cdp.Line{Text: "Zeile"}
	}
	src := &fakeSource{lines: lines, title: "Titel", url: "https://example.test/", browser: "Fake/1.0"}
	scr := tcell.NewSimulationScreen("UTF-8")
	if err := scr.Init(); err != nil {
		t.Fatal(err)
	}
	scr.SetSize(80, 24)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := newCDPReader(ctx, scr, src, 80)
	r.fill()
	if len(r.view.Lines) != 50 {
		t.Fatalf("the reader took %d lines", len(r.view.Lines))
	}
	done := make(chan error, 1)
	go func() { done <- r.loop() }()
	// Three lines down, then quit.
	for i := 0; i < 3; i++ {
		r.events <- tcell.NewEventKey(tcell.KeyRune, 'j', tcell.ModNone)
	}
	r.events <- tcell.NewEventKey(tcell.KeyRune, 'q', tcell.ModNone)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the reader did not end on q")
	}
	if r.view.CursorRow != 3 {
		t.Fatalf("after three j the cursor is on %d", r.view.CursorRow)
	}
	if r.view.Status == "" {
		t.Fatal("no status line was drawn")
	}
}

// TestCDPReaderSearch: / opens the line, a term jumps to it, a miss says so.
func TestCDPReaderSearch(t *testing.T) {
	src := &fakeSource{lines: []cdp.Line{
		{Text: "eins"}, {Text: "zwei"}, {Text: "drei mit Nadel"}, {Text: "vier"},
	}, url: "https://example.test/", browser: "Fake/1.0"}
	scr := tcell.NewSimulationScreen("UTF-8")
	if err := scr.Init(); err != nil {
		t.Fatal(err)
	}
	scr.SetSize(80, 24)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := newCDPReader(ctx, scr, src, 80)
	r.fill()
	if quit := r.key(tcell.NewEventKey(tcell.KeyRune, '/', tcell.ModNone)); quit {
		t.Fatal("/ ended the reader")
	}
	if !r.ps.Active {
		t.Fatal("/ did not open the search line")
	}
	r.search("Nadel")
	if r.view.CursorRow != 2 {
		t.Fatalf("the search left the cursor on %d, want 2", r.view.CursorRow)
	}
	r.view.MoveTop()
	r.search("nichtda")
	if r.msg == "" {
		t.Fatal("a missed search said nothing")
	}
}
