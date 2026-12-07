package main

import (
	"context"
	"strings"
	"testing"

	"github.com/gurucoyote/suntoad/internal/browser"
)

// fakeRenderer counts that it was asked: the loading path must go through the
// table, so a third reader needs no change there (suntoad-y29).
type fakeRenderer struct {
	name  string
	calls []string
}

func (f *fakeRenderer) Name() string  { return f.name }
func (f *fakeRenderer) Label() string { return f.name + " (attrappe)" }

func (f *fakeRenderer) Load(ctx context.Context, target, dir string, cols int, log func(string)) (*browser.Page, error) {
	f.calls = append(f.calls, target)
	return &browser.Page{Target: target, URL: target, Title: f.name}, nil
}

// TestRendererIsChosenByName: a name a buffer carries picks the entry, and a
// third entry works without touching loadWay.
func TestRendererIsChosenByName(t *testing.T) {
	engine, third := &fakeRenderer{name: "engine"}, &fakeRenderer{name: "dritte"}
	a := &app{ways: map[string]renderer{"engine": engine, "dritte": third},
		bufs: []*buffer{{page: &browser.Page{URL: "https://x.test/"}}}}
	a.bufs[0].way = "dritte"
	p, err := a.loadWay(context.Background(), a.wayOf(), "https://x.test/seite", 80, nil)
	if err != nil {
		t.Fatal(err)
	}
	if p.Title != "dritte" || len(third.calls) != 1 || len(engine.calls) != 0 {
		t.Fatalf("dritte: %v, engine: %v, Titel %q", third.calls, engine.calls, p.Title)
	}
	if got := a.wayLabel("dritte"); got != "dritte" {
		t.Fatalf("Etikett %q", got)
	}
}

// TestUnknownWayIsRefusedAndKnownOnesAccepted: :cdp on names a reader that
// exists; a name nobody registered is said so, and the buffer keeps its way.
func TestUnknownWayIsRefusedAndKnownOnesAccepted(t *testing.T) {
	a := &app{ways: map[string]renderer{"engine": &fakeRenderer{name: "engine"}, "cdp": &fakeRenderer{name: "cdp"}},
		bufs: []*buffer{{page: &browser.Page{URL: "https://x.test/"}}}}
	a.setWay("cdp")
	if a.bufs[0].way != "cdp" || !strings.Contains(a.msg, "cdp") {
		t.Fatalf("way=%q msg=%q", a.bufs[0].way, a.msg)
	}
	a.setWay("mondlandung")
	if a.bufs[0].way != "cdp" {
		t.Fatalf("der Puffer wechselte auf %q", a.bufs[0].way)
	}
	if !strings.Contains(a.msg, "does not exist") {
		t.Fatalf("message %q", a.msg)
	}
}

// TestUnknownNameFallsBackToTheEngine: a buffer whose reader is gone must still
// be readable.
func TestUnknownNameFallsBackToTheEngine(t *testing.T) {
	engine := &fakeRenderer{name: "engine"}
	a := &app{ways: map[string]renderer{"engine": engine}}
	if _, err := a.loadWay(context.Background(), "weg", "https://x.test/", 80, nil); err != nil {
		t.Fatal(err)
	}
	if len(engine.calls) != 1 {
		t.Fatalf("engine rief %d mal", len(engine.calls))
	}
}
