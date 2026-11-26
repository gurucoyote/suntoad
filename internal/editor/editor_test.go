package editor

import (
	"testing"
)

// ── helpers ──────────────────────────────────────────────────────────

func requireLines(t *testing.T, ed *Editor, want [][]rune) {
	t.Helper()
	got := ed.Lines()
	if len(got) != len(want) {
		t.Fatalf("Lines len: got %d, want %d", len(got), len(want))
	}
	for i := range got {
		if string(got[i]) != string(want[i]) {
			t.Fatalf("Lines[%d]: got %q, want %q", i, string(got[i]), string(want[i]))
		}
	}
}

func requireCursor(t *testing.T, ed *Editor, wantRow, wantCol int) {
	t.Helper()
	r, c := ed.Cursor()
	if r != wantRow || c != wantCol {
		t.Fatalf("Cursor: got (%d,%d), want (%d,%d)", r, c, wantRow, wantCol)
	}
}

func requireText(t *testing.T, ed *Editor, want string) {
	t.Helper()
	if got := ed.Text(); got != want {
		t.Fatalf("Text: got %q, want %q", got, want)
	}
}

// ── tests ────────────────────────────────────────────────────────────

func TestLineEditorInsert(t *testing.T) {
	ed := New([][]rune{[]rune("")})
	ed.InsertRune('h')
	ed.InsertRune('i')
	requireText(t, ed, "hi")
	requireCursor(t, ed, 0, 2)
}

func TestLineEditorInsertNewline(t *testing.T) {
	ed := New([][]rune{[]rune("ab"), []rune("cd")})
	ed.row = 0
	ed.col = 1
	ed.InsertNewline()
	// Split "ab" at col 1: "a" stays, "b" becomes its own line, "cd" moves
	// down. The break between "b" and "cd" is kept (corrected on 2026-11-26).
	requireLines(t, ed, [][]rune{[]rune("a"), []rune("b"), []rune("cd")})
	requireCursor(t, ed, 1, 0)
}

func TestLineEditorBackspace(t *testing.T) {
	ed := New([][]rune{[]rune("ab"), []rune("cd")})
	ed.row = 1
	ed.col = 0
	ed.Backspace()
	requireText(t, ed, "abcd")
	requireCursor(t, ed, 0, 2)
}

func TestLineEditorDelete(t *testing.T) {
	ed := New([][]rune{[]rune("abc")})
	ed.row = 0
	ed.col = 1
	ed.Delete()
	requireText(t, ed, "ac")
	requireCursor(t, ed, 0, 1)
}

func TestDeleteMergesNextLine(t *testing.T) {
	ed := New([][]rune{[]rune("ab"), []rune("cd")})
	// cursor at end of first line
	ed.row = 0
	ed.col = 2
	ed.Delete()
	// should merge: "ab" + "cd" → "abcd", cursor at col 2
	requireText(t, ed, "abcd")
	requireCursor(t, ed, 0, 2)
}

func TestLineEditorMoves(t *testing.T) {
	ed := New([][]rune{[]rune("abc"), []rune("de")})

	// MoveHome
	ed.row = 0
	ed.col = 2
	ed.MoveHome()
	requireCursor(t, ed, 0, 0)

	// MoveEnd
	ed.MoveEnd()
	requireCursor(t, ed, 0, 3)

	// MoveLeft
	ed.MoveLeft()
	requireCursor(t, ed, 0, 2)

	// MoveRight (should be clamped at line len)
	ed.MoveRight()
	requireCursor(t, ed, 0, 3)

	// MoveDown to shorter line → col should clamp from 3 to 2
	ed.MoveDown()
	requireCursor(t, ed, 1, 2)

	// MoveUp
	ed.MoveUp()
	requireCursor(t, ed, 0, 2) // col restored to 2 (not the saved 3 — we just clamp)
}

func TestLineEditorMovesHomeEnd(t *testing.T) {
	// Extra: MoveHome/MoveEnd boundary tests
	ed := New([][]rune{[]rune("abc"), []rune("de")})

	// MoveEnd from middle
	ed.row = 1
	ed.col = 1
	ed.MoveEnd()
	requireCursor(t, ed, 1, 2)

	// MoveLeft at col 0 should clamp to 0
	ed.row = 0
	ed.col = 0
	ed.MoveLeft()
	requireCursor(t, ed, 0, 0)

	// MoveUp at row 0 should clamp to row 0
	ed.MoveUp()
	requireCursor(t, ed, 0, 0)

	// MoveDown at last row should clamp
	ed.row = 1
	ed.col = 2
	ed.MoveDown()
	requireCursor(t, ed, 1, 2)
}

func TestLineEditorMovesPageUpDown(t *testing.T) {
	ed := New([][]rune{
		[]rune("line0"),
		[]rune("line1"),
		[]rune("line2"),
		[]rune("line3"),
		[]rune("line4"),
		[]rune("line5"),
		[]rune("line6"),
		[]rune("line7"),
	})

	// Page down 3 from top
	ed.row = 0
	ed.col = 5
	ed.MovePageDown(3)
	requireCursor(t, ed, 3, 5)

	// Page down past end
	ed.MovePageDown(10)
	requireCursor(t, ed, 7, 5)

	// Page up past start
	ed.MovePageUp(20)
	requireCursor(t, ed, 0, 5)

	// Page up at top
	ed.MovePageUp(1)
	requireCursor(t, ed, 0, 5)
}

func TestLineEditorText(t *testing.T) {
	ed := New([][]rune{[]rune("hello"), []rune("world")})
	requireText(t, ed, "hello\nworld")
}

func TestLineEditorTextSingleLine(t *testing.T) {
	ed := New([][]rune{[]rune("single")})
	requireText(t, ed, "single")
}

func TestNewLineEditorDeepCopy(t *testing.T) {
	original := [][]rune{[]rune("abc"), []rune("def")}
	ed := New(original)

	// Mutate the returned lines slice
	lines := ed.Lines()
	lines[0] = []rune("XXX")

	// Original must be unchanged
	if string(original[0]) != "abc" {
		t.Fatalf("original mutated: got %q", string(original[0]))
	}

	// The editor's own lines should be independent too:
	// create a second editor from the same original, it should still see "abc"
	ed2 := New(original)
	if string(ed2.Lines()[0]) != "abc" {
		t.Fatalf("second editor affected: got %q", string(ed2.Lines()[0]))
	}
}

func TestNewLineEditorEmptyInput(t *testing.T) {
	ed := New(nil)
	if len(ed.Lines()) != 1 {
		t.Fatalf("expected 1 line, got %d", len(ed.Lines()))
	}
	if string(ed.Lines()[0]) != "" {
		t.Fatalf("expected empty line, got %q", string(ed.Lines()[0]))
	}
}

func TestBackspaceAtColZeroNoOp(t *testing.T) {
	// Backspace at (0,0) on the only line should be a no-op
	ed := New([][]rune{[]rune("abc")})
	ed.row = 0
	ed.col = 0
	ed.Backspace()
	requireText(t, ed, "abc")
	requireCursor(t, ed, 0, 0)
}

func TestDeleteAtEndOfLastLineNoOp(t *testing.T) {
	ed := New([][]rune{[]rune("abc")})
	ed.row = 0
	ed.col = 3
	ed.Delete()
	requireText(t, ed, "abc")
	requireCursor(t, ed, 0, 3)
}

func TestInsertRuneAtEnd(t *testing.T) {
	ed := New([][]rune{[]rune("ab")})
	ed.row = 0
	ed.col = 2
	ed.InsertRune('c')
	requireText(t, ed, "abc")
	requireCursor(t, ed, 0, 3)
}

func TestInsertNewlineEmptyLine(t *testing.T) {
	ed := New([][]rune{[]rune("")})
	ed.row = 0
	ed.col = 0
	ed.InsertNewline()
	requireLines(t, ed, [][]rune{[]rune(""), []rune("")})
	requireCursor(t, ed, 1, 0)
}
