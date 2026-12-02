package main

import (
	"strings"
	"testing"
	"time"

	"suntoad/internal/sessions"
)

// TestRunningSessionIsMarked: the conversation that is live here must not look
// like another stored one - a blind visitor cannot see two windows.
func TestRunningSessionIsMarked(t *testing.T) {
	p := &picker{
		harness: "claude@host",
		running: "bbb",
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
