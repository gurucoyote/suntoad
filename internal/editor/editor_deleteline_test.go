package editor

import "testing"

func TestLineEditorInsertLineBelow(t *testing.T) {
	e := New([][]rune{[]rune("ab"), []rune("cd")})
	e.row, e.col = 0, 1
	e.InsertLineBelow()
	if got := e.Text(); got != "ab\n\ncd" {
		t.Fatalf("got %q want ab\\n\\ncd", got)
	}
	if r, c := e.Cursor(); r != 1 || c != 0 {
		t.Fatalf("cursor %d,%d want 1,0", r, c)
	}
}

func TestLineEditorInsertLineBelowLast(t *testing.T) {
	e := New([][]rune{[]rune("ab")})
	e.InsertLineBelow()
	if got := e.Text(); got != "ab\n" {
		t.Fatalf("got %q want ab\\n", got)
	}
	if r, c := e.Cursor(); r != 1 || c != 0 {
		t.Fatalf("cursor %d,%d want 1,0", r, c)
	}
}

func TestLineEditorInsertLineAbove(t *testing.T) {
	e := New([][]rune{[]rune("ab"), []rune("cd")})
	e.row, e.col = 1, 0
	e.InsertLineAbove()
	if got := e.Text(); got != "ab\n\ncd" {
		t.Fatalf("got %q want ab\\n\\ncd", got)
	}
	if r, c := e.Cursor(); r != 1 || c != 0 {
		t.Fatalf("cursor %d,%d want 1,0", r, c)
	}
}

func TestLineEditorDeleteLine(t *testing.T) {
	e := New([][]rune{[]rune("ab"), []rune("cd"), []rune("ef")})
	e.row = 0
	deleted := e.DeleteLine()
	if deleted != "ab" {
		t.Fatalf("deleted %q want ab", deleted)
	}
	if got := e.Text(); got != "cd\nef" {
		t.Fatalf("got %q want cd\\nef", got)
	}
	if r, c := e.Cursor(); r != 0 || c != 0 {
		t.Fatalf("cursor %d,%d want 0,0", r, c)
	}
}

func TestLineEditorDeleteLineLast(t *testing.T) {
	e := New([][]rune{[]rune("ab"), []rune("cd")})
	e.row = 1
	deleted := e.DeleteLine()
	if deleted != "cd" {
		t.Fatalf("deleted %q want cd", deleted)
	}
	if got := e.Text(); got != "ab" {
		t.Fatalf("got %q want ab", got)
	}
	if r, _ := e.Cursor(); r != 0 {
		t.Fatalf("cursor row %d want 0", r)
	}
}

func TestLineEditorDeleteLineSingle(t *testing.T) {
	e := New([][]rune{[]rune("ab")})
	deleted := e.DeleteLine()
	if deleted != "ab" {
		t.Fatalf("deleted %q want ab", deleted)
	}
	// Buffer keeps at least one (now empty) line.
	if n := len(e.lines); n != 1 {
		t.Fatalf("lines %d want 1", n)
	}
	if got := e.Text(); got != "" {
		t.Fatalf("got %q want empty", got)
	}
}
