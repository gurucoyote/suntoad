package cdp

import (
	"context"
	"os"
	"testing"
	"time"
)

// TestLivePage reads a page through a real browser: it is the proof probe, not a
// unit test. Set SUNTOAD_LIVE_URL (and optionally SUNTOAD_CDP_URL) to run it.
func TestLivePage(t *testing.T) {
	target := os.Getenv("SUNTOAD_LIVE_URL")
	if target == "" {
		t.Skip("SUNTOAD_LIVE_URL not set")
	}
	ep := os.Getenv("SUNTOAD_CDP_URL")
	stop := func() {}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if ep == "" {
		var err error
		ep, stop, err = Launch(ctx)
		if err != nil {
			t.Fatal(err)
		}
	}
	defer stop()
	start := time.Now()
	page, err := Open(ctx, ep, target, 80)
	if err != nil {
		t.Fatal(err)
	}
	defer page.Close()
	lines := page.Lines()
	headings, links, lists := 0, 0, 0
	for _, l := range lines {
		if l.Level > 0 {
			headings++
		}
		if l.Link != "" {
			links++
		}
		if l.List {
			lists++
		}
	}
	t.Logf("%s: %s (%d Zeilen, %d Ueberschriften, %d Linkzeilen, %d Listenzeilen) in %.1f s",
		target, page.Title(), len(lines), headings, links, lists, time.Since(start).Seconds())
	for _, l := range lines {
		if l.Level > 0 {
			t.Logf("  H%d %s", l.Level, l.Text)
			if headings > 4 {
				break
			}
		}
	}
}
