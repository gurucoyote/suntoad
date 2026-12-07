package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/gurucoyote/suntoad/internal/render/cdp"
)

// newTestReader builds a reading screen on a simulated terminal around a fake
// page.
func newTestReader(t *testing.T, src *fakeSource) *cdpReader {
	t.Helper()
	scr := tcell.NewSimulationScreen("UTF-8")
	if err := scr.Init(); err != nil {
		t.Fatal(err)
	}
	scr.SetSize(80, 24)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	r := newCDPReader(ctx, scr, src, 80)
	r.fill()
	return r
}

// TestColonOpensTheCommandLine: ":" opens the line, an accepted command runs,
// and ":q" ends the screen.
func TestColonOpensTheCommandLine(t *testing.T) {
	r := newTestReader(t, &fakeSource{lines: []cdp.Line{{Text: "Text"}}, url: "https://x.test/"})
	r.key(tcell.NewEventKey(tcell.KeyRune, ':', tcell.ModNone))
	if !r.ps.Active {
		t.Fatal(": did not open the command line")
	}
	if r.ps.Prefix != ":" {
		t.Fatalf("the prefix is %q", r.ps.Prefix)
	}
	r.command("q")
	if !r.quitNow {
		t.Fatal(":q did not end the screen")
	}
}

// TestCommandHelpAndUnknown: a wrong command says so and points at the list;
// :help puts the list on screen.
func TestCommandHelpAndUnknown(t *testing.T) {
	r := newTestReader(t, &fakeSource{lines: []cdp.Line{{Text: "Text"}}, url: "https://x.test/"})
	r.command("quatsch")
	if !strings.Contains(r.msg, "unknown command") {
		t.Fatalf("the message is %q", r.msg)
	}
	r.command("help")
	if len(r.view.Lines) < 5 {
		t.Fatalf("the help has %d lines", len(r.view.Lines))
	}
	joined := ""
	for _, l := range r.view.Lines {
		joined += string(l) + "\n"
	}
	for _, want := range []string{":e URL", ":ls", ":w FILE", "S: submit the form", ":onew URL"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("the help does not mention %q", want)
		}
	}
}

// TestCommandTrailAndBack: the way here is listed with numbers, and :b N goes
// back to one of them.
func TestCommandTrailAndBack(t *testing.T) {
	start := &fakeSource{lines: []cdp.Line{{Text: "Start"}}, title: "Start", url: "https://start.test/"}
	ziel := &fakeSource{lines: []cdp.Line{{Text: "Ziel"}}, title: "Ziel", url: "https://ziel.test/"}
	home := &fakeSource{lines: []cdp.Line{{Text: "Startseite"}}, title: "Start", url: "https://start.test/"}
	start.pages = map[string]*fakeSource{"https://ziel.test/": ziel, "https://start.test/": home}
	ziel.pages = map[string]*fakeSource{"https://start.test/": home}
	r := newTestReader(t, start)
	r.openURL("https://ziel.test/")
	if len(r.trail) != 1 || r.trail[0].url != "https://start.test/" {
		t.Fatalf("the trail is %+v", r.trail)
	}
	r.command("hist")
	if len(r.view.Lines) != 2 {
		t.Fatalf("the listing has %d lines", len(r.view.Lines))
	}
	if !strings.Contains(string(r.view.Lines[0]), "1. Start") {
		t.Fatalf("the first line is %q", string(r.view.Lines[0]))
	}
	r.command("tb 1")
	if len(start.went) != 2 || start.went[1] != "https://start.test/" {
		t.Fatalf("it went %v", start.went)
	}
	if r.msg != "Start" {
		t.Fatalf("the message is %q", r.msg)
	}
}

// TestCommandSavesText: :w writes what is on screen, with absolute path.
func TestCommandSavesText(t *testing.T) {
	r := newTestReader(t, &fakeSource{lines: []cdp.Line{
		{Text: "Überschrift 1: Titel"}, {Text: "ein Absatz"},
	}, url: "https://x.test/"})
	path := filepath.Join(t.TempDir(), "seite.txt")
	r.command("w " + path)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(data); got != "Überschrift 1: Titel\nein Absatz\n" {
		t.Fatalf("the file holds %q", got)
	}
	if !strings.Contains(r.msg, "2 lines") {
		t.Fatalf("the message is %q", r.msg)
	}
}

// TestCommandReload: :r reads the same address again.
func TestCommandReload(t *testing.T) {
	src := &fakeSource{lines: []cdp.Line{{Text: "Text"}}, url: "https://x.test/seite"}
	r := newTestReader(t, src)
	r.command("r")
	if len(src.went) != 1 || src.went[0] != "https://x.test/seite" {
		t.Fatalf("it went %v", src.went)
	}
}
