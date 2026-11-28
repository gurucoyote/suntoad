package cdp

import (
	"context"
	"os"
	"testing"
	"time"
)

// TestLiveRefsSurviveARelayout is the proof probe for suntoad-6ao.7 point 2: a Ref
// taken before a relayout still points at the same element afterwards, and a Ref
// whose element left the page says so instead of acting on a stranger.
//
// It needs a real browser: set SUNTOAD_LIVE_URL (and optionally SUNTOAD_CDP_URL).
func TestLiveRefsSurviveARelayout(t *testing.T) {
	target := os.Getenv("SUNTOAD_LIVE_URL")
	if target == "" {
		t.Skip("SUNTOAD_LIVE_URL not set")
	}
	ep := os.Getenv("SUNTOAD_CDP_URL")
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	if ep == "" {
		svc, err := Launch(ctx)
		if err != nil {
			t.Fatal(err)
		}
		ep = svc.Endpoint
		defer svc.Stop()
	}
	page, err := Open(ctx, ep, target, 80)
	if err != nil {
		t.Fatal(err)
	}
	defer page.Close()

	// Take a field's Ref, then read the same page at another width.
	var fieldRef int
	var fieldLabel string
	for _, l := range page.Lines() {
		if l.Field != nil {
			fieldRef, fieldLabel = l.Ref, l.Field.Label
			break
		}
	}
	if fieldRef == 0 {
		t.Fatalf("no field on %s - the probe needs a page with a form", target)
	}
	genBefore := page.RefGen()
	if err := page.Relayout(ctx, 40); err != nil {
		t.Fatalf("relayout: %v", err)
	}
	// A new width is not a new page: the generation stays, or the view would
	// refuse to type into a field that is still there.
	if got := page.RefGen(); got != genBefore {
		t.Fatalf("the relayout counted as a new read: %d -> %d", genBefore, got)
	}
	lines := page.Lines()
	var again *Line
	for i := range lines {
		if lines[i].Ref == fieldRef {
			again = &lines[i]
			break
		}
	}
	if again == nil {
		t.Fatalf("ref %d is gone after the relayout", fieldRef)
	}
	if again.Field == nil || again.Field.Label != fieldLabel {
		t.Fatalf("ref %d now points at %q instead of the field %q", fieldRef, again.Text, fieldLabel)
	}
	t.Logf("Feld %q behaelt Ref %d ueber den Umbau bei %d Zeilen", fieldLabel, fieldRef, len(lines))

	// And the old Ref still types into the right field: that is what it is for.
	if err := page.SetText(ctx, fieldRef, "Stichwort"); err != nil {
		t.Fatalf("typing into ref %d after the relayout: %v", fieldRef, err)
	}
	value := ""
	for _, l := range page.Lines() {
		if l.Ref == fieldRef && l.Field != nil {
			value = l.Field.Value
		}
	}
	if value != "Stichwort" {
		t.Fatalf("the field holds %q after typing", value)
	}

	// A Ref that was never given out must not click anything.
	if err := page.Click(ctx, 999999); err == nil {
		t.Fatalf("a ref that does not exist was clicked")
	}
}
