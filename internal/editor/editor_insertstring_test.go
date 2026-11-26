package editor

import "testing"

func TestLineEditorInsertString(t *testing.T) {
	e := New([][]rune{[]rune("ab")})
	e.row, e.col = 0, 1
	e.InsertString("XY")
	if got := e.Text(); got != "aXYb" {
		t.Fatalf("got %q want aXYb", got)
	}
	if r, c := e.Cursor(); r != 0 || c != 3 {
		t.Fatalf("cursor %d,%d want 0,3", r, c)
	}
}

func TestLineEditorInsertStringEmpty(t *testing.T) {
	e := New([][]rune{[]rune("")})
	e.InsertString("hello")
	if got := e.Text(); got != "hello" {
		t.Fatalf("got %q want hello", got)
	}
}

func TestLineEditorInsertStringWithNewlines(t *testing.T) {
	// Pasting a multi-line unit (e.g. a yanked selection) must create real
	// new lines, not embed '\n' inside one line.
	e := New([][]rune{[]rune("")})
	e.InsertString("abc\ndef\nghi")
	if got := e.Text(); got != "abc\ndef\nghi" {
		t.Fatalf("got %q want abc\\ndef\\nghi", got)
	}
	if n := len(e.lines); n != 3 {
		t.Fatalf("expected 3 lines, got %d", n)
	}
	if r, c := e.Cursor(); r != 2 || c != 3 {
		t.Fatalf("cursor %d,%d want 2,3", r, c)
	}
}

func TestLineEditorInsertStringWithNewlinesMidLine(t *testing.T) {
	// Insert at a non-zero position into existing text.
	e := New([][]rune{[]rune("ab")})
	e.row, e.col = 0, 1
	e.InsertString("X\nY")
	// "a" + "X" + newline + "Y" + "b" => ["aX", "Yb"]
	if got := e.Text(); got != "aX\nYb" {
		t.Fatalf("got %q want aX\\nYb", got)
	}
	if n := len(e.lines); n != 2 {
		t.Fatalf("expected 2 lines, got %d", n)
	}
}
