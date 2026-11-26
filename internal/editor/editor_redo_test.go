package editor

import (
	"strings"
	"testing"
)

func TestRedoRestoresUndoneChange(t *testing.T) {
	ed := mkEditor("alpha")
	ed.MoveEnd()
	ed.PushUndo()
	ed.InsertRune('!')

	if !ed.Undo() {
		t.Fatal("Undo returned false")
	}
	if got := ed.Text(); got != "alpha" {
		t.Fatalf("after undo: got %q want alpha", got)
	}
	if !ed.Redo() {
		t.Fatal("Redo returned false with one step available")
	}
	if got := ed.Text(); got != "alpha!" {
		t.Fatalf("after redo: got %q want alpha!", got)
	}
	r, c := ed.Cursor()
	if r != 0 || c != 6 {
		t.Fatalf("cursor after redo: got (%d,%d) want (0,6)", r, c)
	}
}

func TestRedoWithoutHistoryReturnsFalse(t *testing.T) {
	ed := mkEditor("alpha")
	if ed.Redo() {
		t.Fatal("Redo returned true without a redo step")
	}
	if ed.RedoLen() != 0 {
		t.Fatalf("RedoLen: got %d want 0", ed.RedoLen())
	}
}

func TestRedoIsDiscardedByNewChange(t *testing.T) {
	ed := mkEditor("a")
	ed.MoveEnd()
	ed.PushUndo()
	ed.InsertRune('b')
	ed.Undo()
	if !ed.CanRedo() {
		t.Fatal("expected a redo step after undo")
	}
	// A new change makes the undone state unreachable, as in vim.
	ed.PushUndo()
	ed.InsertRune('z')
	if ed.CanRedo() {
		t.Fatal("a new change must discard the redo history")
	}
	if ed.Redo() {
		t.Fatal("Redo must fail after the redo history was discarded")
	}
}

func TestUndoAndRedoAlternate(t *testing.T) {
	ed := mkEditor("a")
	ed.MoveEnd()
	ed.PushUndo()
	ed.InsertRune('b')
	ed.PushUndo()
	ed.InsertRune('c')

	ed.Undo()
	ed.Undo()
	if got := ed.Text(); got != "a" {
		t.Fatalf("after two undos: got %q want a", got)
	}
	ed.Redo()
	if got := ed.Text(); got != "ab" {
		t.Fatalf("after one redo: got %q want ab", got)
	}
	ed.Redo()
	if got := ed.Text(); got != "abc" {
		t.Fatalf("after two redos: got %q want abc", got)
	}
	// Back again: undo/redo must keep alternating.
	ed.Undo()
	if got := ed.Text(); got != "ab" {
		t.Fatalf("after undo again: got %q want ab", got)
	}
	// Only the state before the first change is left on the undo stack: the
	// other one now sits on the redo stack.
	if ed.UndoLen() != 1 {
		t.Fatalf("UndoLen: got %d want 1", ed.UndoLen())
	}
	if ed.RedoLen() != 1 {
		t.Fatalf("RedoLen: got %d want 1", ed.RedoLen())
	}
}

func TestRedoKeepsUndoWorkingAfterwards(t *testing.T) {
	ed := mkEditor("a")
	ed.MoveEnd()
	ed.PushUndo()
	ed.InsertRune('b')
	ed.Undo()
	ed.Redo()
	// Undo must still reach the state before the change.
	ed.Undo()
	if got := ed.Text(); got != "a" {
		t.Fatalf("after undo: got %q want a", got)
	}
	if ed.UndoLen() != 0 {
		t.Fatalf("UndoLen: got %d want 0", ed.UndoLen())
	}
}

func TestRedoStackHonoursLimits(t *testing.T) {
	// Each snapshot holds half the rune budget, so at most two fit.
	const lineLen = maxUndoRunes / 2
	ed := mkEditor(strings.Repeat("x", lineLen))
	for i := 0; i < 5; i++ {
		ed.PushUndo()
	}
	// The undo stack holds at most two snapshots (budget), so at most two
	// undos are possible; both fill the redo stack and push the oldest out.
	for i := 0; i < 3; i++ {
		ed.Undo()
	}
	if got := ed.UndoLen(); got != 0 {
		t.Fatalf("UndoLen: got %d want 0", got)
	}
	if got := ed.RedoLen(); got != 2 {
		t.Fatalf("RedoLen: got %d want 2 (rune budget)", got)
	}
}
