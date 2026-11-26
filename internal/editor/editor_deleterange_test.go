package editor

import "testing"

func newEditorWithLines(lines ...string) *Editor {
	return New(toLines(lines...))
}

func toLines(lines ...string) [][]rune {
	out := make([][]rune, len(lines))
	for i, l := range lines {
		out[i] = []rune(l)
	}
	return out
}

// DeleteRange on a single line within the same row.
func TestDeleteRangeSameRow(t *testing.T) {
	e := newEditorWithLines("hello world")
	deleted := e.DeleteRange(0, 0, 0, 5) // "hello "
	if deleted != "hello" {
		t.Fatalf("deleted = %q, want %q", deleted, "hello")
	}
	if e.Text() != " world" {
		t.Fatalf("text = %q, want %q", e.Text(), " world")
	}
	r, c := e.Cursor()
	if r != 0 || c != 0 {
		t.Fatalf("cursor = (%d,%d), want (0,0)", r, c)
	}
}

// DeleteRange across two lines.
func TestDeleteRangeAcrossTwoLines(t *testing.T) {
	e := newEditorWithLines("hello there", "world foo")
	// Delete "there\nworld" -> from (0,6) inclusive to (1,5) exclusive.
	// Position (0,6) is 't', (1,5) exclusive means after "world".
	// Remaining: "hello " + " foo" = "hello  foo" (two spaces).
	deleted := e.DeleteRange(0, 6, 1, 5)
	if deleted != "there\nworld" {
		t.Fatalf("deleted = %q, want %q", deleted, "there\nworld")
	}
	if e.Text() != "hello  foo" {
		t.Fatalf("text = %q, want %q", e.Text(), "hello  foo")
	}
	r, c := e.Cursor()
	if r != 0 || c != 6 {
		t.Fatalf("cursor = (%d,%d), want (0,6)", r, c)
	}
}

// DeleteRange to end of line.
func TestDeleteRangeToEndOfLine(t *testing.T) {
	e := newEditorWithLines("hello")
	deleted := e.DeleteRange(0, 2, 0, 5)
	if deleted != "llo" {
		t.Fatalf("deleted = %q, want %q", deleted, "llo")
	}
	if e.Text() != "he" {
		t.Fatalf("text = %q, want %q", e.Text(), "he")
	}
}

// DeleteRange from start to middle.
func TestDeleteRangeFromStart(t *testing.T) {
	e := newEditorWithLines("hello")
	deleted := e.DeleteRange(0, 0, 0, 3)
	if deleted != "hel" {
		t.Fatalf("deleted = %q, want %q", deleted, "hel")
	}
	if e.Text() != "lo" {
		t.Fatalf("text = %q, want %q", e.Text(), "lo")
	}
	r, c := e.Cursor()
	if r != 0 || c != 0 {
		t.Fatalf("cursor = (%d,%d), want (0,0)", r, c)
	}
}

// DeleteRange on a single character.
func TestDeleteRangeSingleChar(t *testing.T) {
	e := newEditorWithLines("hello")
	deleted := e.DeleteRange(0, 0, 0, 1)
	if deleted != "h" {
		t.Fatalf("deleted = %q, want %q", deleted, "h")
	}
	if e.Text() != "ello" {
		t.Fatalf("text = %q, want %q", e.Text(), "ello")
	}
	r, c := e.Cursor()
	if r != 0 || c != 0 {
		t.Fatalf("cursor = (%d,%d), want (0,0)", r, c)
	}
}

// DeleteRange at end produces empty string and cursor at end.
func TestDeleteRangeEmptyRange(t *testing.T) {
	e := newEditorWithLines("hello")
	deleted := e.DeleteRange(0, 5, 0, 5) // empty range
	if deleted != "" {
		t.Fatalf("deleted = %q, want %q", deleted, "")
	}
	if e.Text() != "hello" {
		t.Fatalf("text = %q, want %q", e.Text(), "hello")
	}
}

// DeleteRange from middle of one line to middle of later line.
func TestDeleteRangeThreeLines(t *testing.T) {
	e := newEditorWithLines("abc", "defghi", "jkl")
	// delete from (0,1) to (2,2): removes "bc\ndefghi\njk"
	deleted := e.DeleteRange(0, 1, 2, 2)
	if deleted != "bc\ndefghi\njk" {
		t.Fatalf("deleted = %q, want %q", deleted, "bc\ndefghi\njk")
	}
	if e.Text() != "al" {
		t.Fatalf("text = %q, want %q", e.Text(), "al")
	}
	r, c := e.Cursor()
	if r != 0 || c != 1 {
		t.Fatalf("cursor = (%d,%d), want (0,1)", r, c)
	}
}

// DeleteRange last character leaves cursor at end.
func TestDeleteRangeLastChar(t *testing.T) {
	e := newEditorWithLines("hello")
	deleted := e.DeleteRange(0, 4, 0, 5)
	if deleted != "o" {
		t.Fatalf("deleted = %q, want %q", deleted, "o")
	}
	if e.Text() != "hell" {
		t.Fatalf("text = %q, want %q", e.Text(), "hell")
	}
	r, c := e.Cursor()
	if r != 0 || c != 4 {
		t.Fatalf("cursor = (%d,%d), want (0,4)", r, c)
	}
}
