package main

import (
	"context"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/gurucoyote/suntoad/internal/render/cdp"
)

// readerWithBuffers builds a reading screen whose :onew opens fakes.
func readerWithBuffers(t *testing.T, start *fakeSource, more ...*fakeSource) *cdpReader {
	t.Helper()
	r := newTestReader(t, start)
	next := 0
	r.newPage = func(ctx context.Context, url string, cols int) (pageSource, error) {
		if next >= len(more) {
			return start, nil
		}
		p := more[next]
		next++
		p.url = url
		return p, nil
	}
	return r
}

// TestBuffersOpenAndSwitch: :onew opens a page of its own, :ls lists both, :b 1
// comes back - and the place of the first buffer is where it was left.
func TestBuffersOpenAndSwitch(t *testing.T) {
	erste := &fakeSource{lines: []cdp.Line{{Text: "Zeile eins"}, {Text: "Zeile zwei"}}, title: "Erste", url: "https://eins.test/"}
	zweite := &fakeSource{lines: []cdp.Line{{Text: "Zweite Seite"}}, title: "Zweite"}
	r := readerWithBuffers(t, erste, zweite)
	r.view.CursorRow = 1
	r.saveCur()

	r.command("onew https://zwei.test/seite")
	if len(r.bufs) != 2 {
		t.Fatalf("%d buffers", len(r.bufs))
	}
	if r.title != "Zweite" || r.view.CursorRow != 0 {
		t.Fatalf("on buffer 2: title %q row %d", r.title, r.view.CursorRow)
	}

	r.command("ls")
	if len(r.view.Lines) != 2 {
		t.Fatalf("the listing has %d lines", len(r.view.Lines))
	}
	if !strings.HasPrefix(string(r.view.Lines[0]), "  1.") || !strings.HasPrefix(string(r.view.Lines[1]), "* 2.") {
		t.Fatalf("the listing is %q / %q", string(r.view.Lines[0]), string(r.view.Lines[1]))
	}

	r.command("b 1")
	if r.title != "Erste" {
		t.Fatalf("after :b 1 the title is %q", r.title)
	}
	if r.view.CursorRow != 1 {
		t.Fatalf("the place was lost: row %d", r.view.CursorRow)
	}
}

// TestBufferNextAndPrevious: :bn and :bp go round.
func TestBufferNextAndPrevious(t *testing.T) {
	a := &fakeSource{lines: []cdp.Line{{Text: "A"}}, title: "A", url: "https://a.test/"}
	b := &fakeSource{lines: []cdp.Line{{Text: "B"}}, title: "B"}
	r := readerWithBuffers(t, a, b)
	r.command("onew https://b.test/")
	r.command("bn")
	if r.title != "A" {
		t.Fatalf(":bn from the last buffer gives %q", r.title)
	}
	r.command("bp")
	if r.title != "B" {
		t.Fatalf(":bp gives %q", r.title)
	}
}

// TestTheLastBufferIsNotClosed: :bd keeps one page open, and says why.
func TestTheLastBufferIsNotClosed(t *testing.T) {
	r := readerWithBuffers(t, &fakeSource{lines: []cdp.Line{{Text: "A"}}, url: "https://a.test/"})
	r.command("bd")
	if len(r.bufs) != 1 {
		t.Fatalf("%d buffers left", len(r.bufs))
	}
	if !strings.Contains(r.msg, "last buffer stays") {
		t.Fatalf("the message is %q", r.msg)
	}
}

// TestHistoryListsEveryPageAndOpensOne: v shows what the session has read, and
// Enter opens the line under the cursor in the current buffer.
func TestHistoryListsEveryPageAndOpensOne(t *testing.T) {
	start := &fakeSource{lines: []cdp.Line{{Text: "Start"}}, title: "Start", url: "https://start.test/"}
	ziel := &fakeSource{lines: []cdp.Line{{Text: "Ziel"}}, title: "Ziel", url: "https://ziel.test/"}
	home := &fakeSource{lines: []cdp.Line{{Text: "Startseite"}}, title: "Start", url: "https://start.test/"}
	start.pages = map[string]*fakeSource{"https://ziel.test/": ziel, "https://start.test/": home}
	ziel.pages = map[string]*fakeSource{"https://start.test/": home}

	r := newTestReader(t, start)
	r.all = []trailEntry{{url: "https://start.test/", title: "Start"}}
	r.openURL("https://ziel.test/")
	if len(r.all) != 2 || r.all[1].url != "https://ziel.test/" {
		t.Fatalf("the history is %+v", r.all)
	}

	r.key(tcell.NewEventKey(tcell.KeyRune, 'v', tcell.ModNone))
	if r.pick == nil || len(r.pick) != 2 {
		t.Fatalf("v gave %v", r.pick)
	}
	if len(r.view.Lines) != 2 || !strings.Contains(string(r.view.Lines[0]), "Start") {
		t.Fatalf("the listing is %v", r.view.Lines)
	}

	r.view.CursorRow = 0
	r.key(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone))
	if r.url != "https://start.test/" {
		t.Fatalf("Enter opened %q", r.url)
	}
	if r.pick != nil {
		t.Fatal("the picking list stayed open")
	}
}
