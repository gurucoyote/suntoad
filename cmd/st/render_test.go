package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/gurucoyote/suntoad/internal/browser"
	"github.com/gurucoyote/suntoad/internal/render/cdp"
)

// TestInitialWay: our own browser is the way, always. The headless one is asked
// for - by --cdp, by --renderer=cdp, and in the running browser by :cdp.
func TestInitialWay(t *testing.T) {
	cases := []struct {
		renderer string
		cdpFlag  bool
		want     string
		note     bool
	}{
		{"engine", false, "engine", false},
		{"cdp", false, "cdp", false},
		{"engine", true, "cdp", false},
		{"auto", false, "engine", false}, // the old name of the default
		{"quatsch", false, "engine", true},
	}
	for _, c := range cases {
		got, note := initialWay(c.renderer, c.cdpFlag)
		if got != c.want {
			t.Fatalf("%q cdp=%v: way %q, want %q", c.renderer, c.cdpFlag, got, c.want)
		}
		if (note != "") != c.note {
			t.Fatalf("%q cdp=%v: note %q", c.renderer, c.cdpFlag, note)
		}
	}
}

// TestEngineAsksForCDP: :cdp switches the buffer in front, not the whole run -
// another buffer keeps its own reader (suntoad-y29).
func TestEngineAsksForCDP(t *testing.T) {
	a := &app{page: &browser.Page{URL: "https://x.test/seite"}, bufs: []*buffer{{page: &browser.Page{URL: "https://x.test/seite"}}},
		ways: map[string]renderer{"engine": &fakeRenderer{name: "engine"}, "cdp": &fakeRenderer{name: "cdp"}}}
	a.askCDP("")
	if got := a.bufs[0].way; got != "cdp" {
		t.Fatalf("buffer reads with %q, want cdp", got)
	}
	if !strings.Contains(a.msg, "cdp") {
		t.Fatalf("the message is %q", a.msg)
	}
	a.askCDP("off")
	if got := a.bufs[0].way; got != "engine" {
		t.Fatalf("buffer reads with %q, want engine", got)
	}
	a.askCDP("vielleicht")
	if !strings.Contains(a.msg, "cdp on or cdp off") {
		t.Fatalf("the message is %q", a.msg)
	}
}

// TestReaderAsksForTheOwnBrowser: :cdp in the reading screen leaves for our own
// browser with the same address, and the loop reports the switch.
func TestReaderAsksForTheOwnBrowser(t *testing.T) {
	src := &fakeSource{lines: []cdp.Line{{Text: "Text"}}, url: "https://x.test/seite"}
	scr := tcell.NewSimulationScreen("UTF-8")
	if err := scr.Init(); err != nil {
		t.Fatal(err)
	}
	scr.SetSize(80, 24)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := newCDPReader(ctx, scr, src, 80)
	r.fill()
	r.command("cdp")
	if r.switchTo != "engine" || !r.quitNow {
		t.Fatalf("switch %q quit %v", r.switchTo, r.quitNow)
	}
	r2 := newCDPReader(ctx, scr, &fakeSource{url: "https://y.test/"}, 80)
	r2.fill()
	r2.command("cdp on")
	if r2.switchTo != "" || !strings.Contains(r2.msg, "is already reading") {
		t.Fatalf("cdp on: switch %q msg %q", r2.switchTo, r2.msg)
	}
}

// TestSwitchEndsTheLoopWithARequest: the screen leaves with a request, not with
// silence, so main can hand over instead of quitting.
func TestSwitchEndsTheLoopWithARequest(t *testing.T) {
	src := &fakeSource{lines: []cdp.Line{{Text: "Text"}}, url: "https://x.test/seite"}
	scr := tcell.NewSimulationScreen("UTF-8")
	if err := scr.Init(); err != nil {
		t.Fatal(err)
	}
	scr.SetSize(80, 24)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := newCDPReader(ctx, scr, src, 80)
	r.fill()
	done := make(chan error, 1)
	go func() { done <- r.loop() }()
	r.events <- tcell.NewEventKey(tcell.KeyRune, ':', tcell.ModNone)
	for _, ch := range "cdp" {
		r.events <- tcell.NewEventKey(tcell.KeyRune, ch, tcell.ModNone)
	}
	r.events <- tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone)
	select {
	case err := <-done:
		var sw *switchRequest
		if !errors.As(err, &sw) {
			t.Fatalf("the loop ended with %v", err)
		}
		if sw.way != "engine" || sw.url != "https://x.test/seite" {
			t.Fatalf("the request is %+v", sw)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the loop did not end")
	}
}

// TestCDPAddressTurnsAPathIntoAnAddress: the browser reads addresses, not paths;
// before this `st --cdp testdata/probe.html` printed nothing (2026-11-27).
func TestCDPAddressTurnsAPathIntoAnAddress(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "seite.html"), []byte("<p>x</p>"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	if got := cdpAddress("seite.html"); !strings.HasPrefix(got, "file:///") || !strings.HasSuffix(got, "seite.html") {
		t.Fatalf("the path became %q", got)
	}
	if got := cdpAddress("https://example.com/"); got != "https://example.com/" {
		t.Fatalf("an address was changed: %q", got)
	}
	if got := cdpAddress("file:///tmp/x.html"); got != "file:///tmp/x.html" {
		t.Fatalf("a file address was changed: %q", got)
	}
	if got := cdpAddress("gibt-es-nicht.html"); got != "gibt-es-nicht.html" {
		t.Fatalf("a missing file was invented: %q", got)
	}
}
