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
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if ep == "" {
		svc, err := Launch(ctx)
		if err != nil {
			t.Fatal(err)
		}
		ep = svc.Endpoint
		defer svc.Stop()
	}
	start := time.Now()
	page, err := Open(ctx, ep, target, 80)
	if err != nil {
		t.Fatal(err)
	}
	defer page.Close()
	lines := page.Lines()
	headings, links, lists := 0, 0, 0
	for i, l := range lines {
		t.Logf("  Zeile %d: ref=%d click=%v level=%d text=%q", i+1, l.Ref, l.Click, l.Level, l.Text)
		if i > 20 {
			break
		}
	}
	for i, l := range lines {
		if l.Field != nil {
			t.Logf("  Feld Zeile %d: %s (%v)", i+1, l.Text, l.Field.Label)
		}
	}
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
	withLinks := 0
	for _, l := range lines {
		if len(l.Links) > 0 {
			withLinks++
		}
	}
	for i, l := range lines {
		if len(l.Links) == 0 {
			continue
		}
		sp := l.Links[0]
		runes := []rune(l.Text)
		shown := l.Text
		if sp.End <= len(runes) {
			shown = string(runes[sp.Start:sp.End])
		}
		t.Logf("  Link Zeile %d: %q -> %s (Spalte %d-%d)", i+1, shown, sp.Href, sp.Start, sp.End)
		if withLinks > 0 && i > 40 {
			break
		}
	}
	t.Logf("%s: %s (%d Zeilen, %d Zeilen mit Link, %d Ueberschriften, %d Linkzeilen, %d Listenzeilen) in %.1f s",
		target, page.Title(), len(lines), withLinks, headings, links, lists, time.Since(start).Seconds())
	for i, l := range lines {
		t.Logf("  Zeile %d: ref=%d click=%v level=%d text=%q", i+1, l.Ref, l.Click, l.Level, l.Text)
		if i > 20 {
			break
		}
	}
	for i, l := range lines {
		if l.Field != nil {
			t.Logf("  Feld Zeile %d: %s (%v)", i+1, l.Text, l.Field.Label)
		}
	}
	for _, l := range lines {
		if l.Level > 0 {
			t.Logf("  H%d %s", l.Level, l.Text)
			if headings > 4 {
				break
			}
		}
	}
}
