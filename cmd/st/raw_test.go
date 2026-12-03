package main

import (
	"testing"

	"github.com/gdamore/tcell/v2"
)

// TestRawKeySendsWhatATerminalSends: while a program owns the line, a key press
// has to arrive as the bytes a terminal would send, or vim cannot be driven
// (suntoad-z3s).
func TestRawKeySendsWhatATerminalSends(t *testing.T) {
	cases := []struct {
		name string
		key  *tcell.EventKey
		want string
	}{
		{"Buchstabe", tcell.NewEventKey(tcell.KeyRune, 'a', tcell.ModNone), "a"},
		{"Enter", tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone), "\r"},
		{"Esc", tcell.NewEventKey(tcell.KeyEscape, 0, tcell.ModNone), "\x1b"},
		{"hoch", tcell.NewEventKey(tcell.KeyUp, 0, tcell.ModNone), "\x1b[A"},
		{"links", tcell.NewEventKey(tcell.KeyLeft, 0, tcell.ModNone), "\x1b[D"},
		{"Bild ab", tcell.NewEventKey(tcell.KeyPgDn, 0, tcell.ModNone), "\x1b[6~"},
		{"Rueck", tcell.NewEventKey(tcell.KeyBackspace2, 0, tcell.ModNone), "\x7f"},
		{"Strg-A", tcell.NewEventKey(tcell.KeyCtrlA, 0, tcell.ModCtrl), "\x01"},
		{"Strg-Z", tcell.NewEventKey(tcell.KeyCtrlZ, 0, tcell.ModCtrl), "\x1a"},
	}
	for _, c := range cases {
		if got := string(rawKey(c.key)); got != c.want {
			t.Fatalf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
