package main

import (
	"strings"
	"testing"
	"time"

	"github.com/gurucoyote/suntoad/internal/sessions"
)

// TestRunningSessionIsMarked: the conversation that is live here must not look
// like another stored one - a blind visitor cannot see two windows.
func TestRunningSessionIsMarked(t *testing.T) {
	p := &picker{
		harness: "claude@host",
		running: map[string]bool{"bbb": true},
		entries: []sessions.Entry{
			{ID: "aaa", Last: time.Date(2026, 12, 2, 21, 0, 0, 0, time.UTC), LastText: "erste"},
			{ID: "bbb", Last: time.Date(2026, 12, 2, 20, 0, 0, 0, time.UTC), LastText: "zweite"},
		},
	}
	page := p.build(80, "/home/martin", false)
	var got []string
	for _, l := range page.Lines {
		if strings.Contains(l.Text, "läuft hier") {
			got = append(got, l.Text)
		}
	}
	if len(got) != 1 {
		t.Fatalf("%d Zeilen markiert, want 1: %v", len(got), got)
	}
	if !strings.Contains(got[0], "zweite") {
		t.Fatalf("falsche Zeile markiert: %q", got[0])
	}
}

// TestIdleTextSaysHowLongNobodyWrote: the idle time is the only sign of whether
// somebody may still be working in an open session.
func TestIdleTextSaysHowLongNobodyWrote(t *testing.T) {
	now := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	cases := []struct {
		last time.Time
		want string
	}{
		{now.Add(-20 * time.Second), "gerade eben"},
		{now.Add(-12 * time.Minute), "12 min ago"},
		{now.Add(-3 * time.Hour), "3 h ago"},
		{now.Add(-30 * time.Hour), "gestern"},
		{now.Add(-5 * 24 * time.Hour), "5 days ago"},
		{time.Time{}, ""},
	}
	for _, c := range cases {
		if got := idleText(c.last, now); got != c.want {
			t.Errorf("idleText(%v) = %q, want %q", c.last, got, c.want)
		}
	}
}

// TestOpenSessionSaysSo: without an end record the row must say "open", next to
// the idle time.
func TestOpenSessionSaysSo(t *testing.T) {
	p := &picker{
		harness: "hermes",
		entries: []sessions.Entry{{
			ID: "x", Last: time.Now().Add(-2 * time.Hour), LastText: "letzte Aussage",
			Open: true, OpenKnown: true,
		}},
	}
	page := p.build(80, "/root/suntoad", false)
	var row string
	for _, l := range page.Lines {
		if strings.Contains(l.Text, "letzte Aussage") {
			row = l.Text
		}
	}
	if !strings.Contains(row, "open") || !strings.Contains(row, "2 h ago") {
		t.Fatalf("Zeile ohne open/Idle: %q", row)
	}
}
