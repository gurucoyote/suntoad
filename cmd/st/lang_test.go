package main

import (
	"context"
	"strings"
	"testing"
)

// TestGermanCommandWordsAreGone: the project language is English, so the old
// German command words must not work and must not appear in the help.
func TestGermanCommandWordsAreGone(t *testing.T) {
	for _, word := range []string{
		"fokus", "auftraege", "sitzungen", "liste", "gespraech", "fortsetzen",
		"weiter", "ansicht", "links", "linkliste", "felder", "formulare",
		"puffer", "neu", "quelle", "meldungen",
	} {
		a := newTestApp(t, textLines(1))
		if _, err := a.command(context.Background(), word); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(a.msg, "unknown command") {
			t.Errorf("%q still works: %q", word, a.msg)
		}
	}

	help := pageText(helpPage())
	for _, bad := range []string{
		":fokus", ":auftraege", ":sitzungen", ":gespraech", ":fortsetzen",
		":weiter", ":ansicht", ":links ", ":linkliste", ":felder",
		":formulare", ":puffer", ":neu", ":quelle", ":meldungen",
		"[an|aus]", "artikel", "lesen", ":pandoc [alle]",
	} {
		if strings.Contains(help, bad) {
			t.Errorf("help still contains %q", bad)
		}
	}
	for _, good := range []string{":linklist", ":fields", "buffers", ":focus [on|off]", ":display [read|md|html|article]"} {
		if !strings.Contains(help, good) {
			t.Errorf("help is missing %q", good)
		}
	}

	a := newTestApp(t, textLines(1))
	if _, err := a.command(context.Background(), "display artikel"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(a.msg, "unknown view") {
		t.Errorf(":display artikel still works: %q", a.msg)
	}
}
