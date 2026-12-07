package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/gurucoyote/suntoad/fetch"
	"github.com/gurucoyote/suntoad/internal/browser"
)

// TestSwitchKeepsCursorPerBuffer: each buffer keeps its own line, and the page
// in front is the one that belongs to the buffer (suntoad-5ah.4).
func TestSwitchKeepsCursorPerBuffer(t *testing.T) {
	a := newTestApp(t, textLines(5))
	second := &browser.Page{URL: "file:///tmp/zwei.html", Title: "Zwei", Lines: textLines(9)}
	a.bufs = []*buffer{{page: a.page}, {page: second}}
	a.cur = 0

	a.view.CursorRow = 3
	a.switchTo(1)
	if a.page != second {
		t.Fatal("switchTo left the first page in front")
	}
	if a.view.CursorRow != 0 {
		t.Fatalf("the new buffer started on line %d, want 0", a.view.CursorRow)
	}
	a.view.CursorRow = 5
	a.switchTo(0)
	if a.view.CursorRow != 3 {
		t.Fatalf("back in buffer 1 the cursor sits on %d, want 3", a.view.CursorRow)
	}
	if !strings.Contains(a.msg, "buffer 1") {
		t.Fatalf("switch said %q", a.msg)
	}
}

// TestSwitchOutOfRange: a number nobody has says so and stays put.
func TestSwitchOutOfRange(t *testing.T) {
	a := newTestApp(t, textLines(3))
	a.bufs = []*buffer{{page: a.page}}
	a.switchTo(4)
	if !strings.Contains(a.msg, "no such buffer") {
		t.Fatalf("said %q", a.msg)
	}
	if a.cur != 0 {
		t.Fatalf("cur moved to %d", a.cur)
	}
}

// TestBufferByName: a number picks by position, a word by title or address.
func TestBufferByName(t *testing.T) {
	a := newTestApp(t, textLines(2))
	a.bufs = []*buffer{
		{page: &browser.Page{URL: "file:///tmp/eins.html", Title: "Kapitel eins"}},
		{page: &browser.Page{URL: "file:///tmp/zwei.html", Title: "Anmeldung"}},
	}
	for arg, want := range map[string]int{"2": 1, "anmeld": 1, "eins": 0, "zwei.html": 1} {
		got, ok := a.bufferByName(arg)
		if !ok || got != want {
			t.Errorf("bufferByName(%q) = %d, %v; want %d", arg, got, ok, want)
		}
	}
	if _, ok := a.bufferByName("nichts"); ok {
		t.Error("bufferByName found something for a word that is nowhere")
	}
}

// TestChangedOnDisk: a file written after the page was read is reported, and
// only when it really changed.
func TestChangedOnDisk(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "seite.html")
	if err := os.WriteFile(path, []byte("<p>alt</p>"), 0o644); err != nil {
		t.Fatal(err)
	}
	page := &browser.Page{URL: "file://" + path}
	b := &buffer{page: page, mod: time.Now().Add(-time.Hour)}
	if !changedOnDisk(b) {
		t.Fatal("an older timestamp was not reported as changed")
	}
	b.mod = fileMod(page)
	if changedOnDisk(b) {
		t.Fatal("a freshly read file was reported as changed")
	}
	// A page that never came from a file is never changed.
	if changedOnDisk(&buffer{page: &browser.Page{URL: "https://example.org/"}}) {
		t.Fatal("a web page was reported as changed on disk")
	}
}

// TestFollowNewOpensASecondBuffer: Shift-Enter on a link loads the target into a
// new buffer and leaves the first one where it was (suntoad-5ah.4). The target
// is a local file, so nothing goes to the network.
func TestFollowNewOpensASecondBuffer(t *testing.T) {
	abs, err := filepath.Abs("../../testdata/form.html")
	if err != nil {
		t.Fatal(err)
	}
	target := "file://" + filepath.ToSlash(abs)
	lines := []browser.Line{{
		Text:  "datei",
		Links: []browser.LinkRef{{Col: 0, Text: "datei", Href: target}},
	}}
	a := newTestApp(t, lines)
	a.sess = fetch.New()
	a.bufs = []*buffer{{page: a.page, name: "erst"}}
	a.cur = 0
	first := a.page

	a.dispatch(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModShift))
	if len(a.bufs) != 2 {
		t.Fatalf("after Shift-Enter there are %d buffers, want 2 (msg %q)", len(a.bufs), a.msg)
	}
	if a.cur != 1 {
		t.Fatalf("the new buffer is not in front (cur %d)", a.cur)
	}
	if a.page.URL != target {
		t.Fatalf("the new buffer holds %q, want %q", a.page.URL, target)
	}
	a.switchTo(0)
	if a.page != first {
		t.Fatal("the first buffer lost its page")
	}
}

// TestShowBuffersMarksCurrent: the list has one row per buffer and marks the
// one on screen.
func TestShowBuffersMarksCurrent(t *testing.T) {
	a := newTestApp(t, textLines(3))
	a.bufs = []*buffer{
		{page: &browser.Page{URL: "file:///tmp/eins.html", Title: "Eins"}},
		{page: &browser.Page{URL: "file:///tmp/zwei.html", Title: "Zwei"}},
	}
	a.cur = 1
	a.showBuffers()
	lines := a.page.Lines
	if len(lines) != 2 {
		t.Fatalf("list has %d rows, want 2", len(lines))
	}
	if !strings.HasPrefix(lines[0].Text, " ") || !strings.HasPrefix(lines[1].Text, "*") {
		t.Fatalf("star on the wrong row: %q / %q", lines[0].Text, lines[1].Text)
	}
	if a.bufferListPage != a.page {
		t.Fatal("the list page is not marked as the buffer list")
	}
	if a.view.CursorRow != 1 {
		t.Fatalf("cursor sits on row %d, want the current buffer 1", a.view.CursorRow)
	}
}
