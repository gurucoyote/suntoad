package main

import "testing"

// TestFindCharInLine: f lands on the character, t just before it, and a miss
// says so.
func TestFindCharInLine(t *testing.T) {
	a := newTestApp(t, textLines(2))
	a.view.Lines[0] = []rune("abcdef")
	a.view.CursorRow = 0
	a.view.CursorCol = 0
	a.findCharInLine('b', false)
	if a.view.CursorCol != 1 {
		t.Fatalf("f b put the cursor on %d", a.view.CursorCol)
	}
	a.findCharInLine('f', true)
	if a.view.CursorCol != 4 {
		t.Fatalf("t f put the cursor on %d, want 4 (one before the f at 5)", a.view.CursorCol)
	}
	a.findCharInLine('z', false)
	if a.msg == "" {
		t.Fatal("a missed f said nothing")
	}
}

// TestFirstNonBlank: ^ finds the first column that is not whitespace.
func TestFirstNonBlank(t *testing.T) {
	a := newTestApp(t, textLines(1))
	a.view.Lines[0] = []rune("    text")
	a.view.CursorRow = 0
	a.view.CursorCol = 6
	a.firstNonBlank()
	if a.view.CursorCol != 4 {
		t.Fatalf("^ put the cursor on %d, want 4", a.view.CursorCol)
	}
}
