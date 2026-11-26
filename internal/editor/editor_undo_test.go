package editor

import (
	"strings"
	"testing"
)

func mkEditor(lines ...string) *Editor {
	rs := make([][]rune, 0, len(lines))
	for _, l := range lines {
		rs = append(rs, []rune(l))
	}
	return New(rs)
}

func TestUndoRestoresLinesAndCursor(t *testing.T) {
	ed := mkEditor("alpha")
	ed.MoveEnd()
	ed.PushUndo()
	ed.InsertRune('!')

	if got := ed.Text(); got != "alpha!" {
		t.Fatalf("after edit: got %q want alpha!", got)
	}
	if !ed.Undo() {
		t.Fatal("Undo returned false with one step available")
	}
	if got := ed.Text(); got != "alpha" {
		t.Fatalf("after undo: got %q want alpha", got)
	}
	row, col := ed.Cursor()
	if row != 0 || col != 5 {
		t.Fatalf("cursor after undo: got (%d,%d) want (0,5)", row, col)
	}
	if ed.CanUndo() {
		t.Fatal("history should be empty after the only step was undone")
	}
}

func TestUndoOnEmptyHistoryReturnsFalse(t *testing.T) {
	ed := mkEditor("alpha")
	if ed.Undo() {
		t.Fatal("Undo returned true on an empty history")
	}
	if ed.UndoLen() != 0 {
		t.Fatalf("UndoLen: got %d want 0", ed.UndoLen())
	}
}

func TestUndoStepsStackInOrder(t *testing.T) {
	ed := mkEditor("a")
	ed.MoveEnd()
	ed.PushUndo()
	ed.InsertRune('b')
	ed.PushUndo()
	ed.InsertRune('c')

	if ed.UndoLen() != 2 {
		t.Fatalf("UndoLen: got %d want 2", ed.UndoLen())
	}
	ed.Undo()
	if got := ed.Text(); got != "ab" {
		t.Fatalf("first undo: got %q want ab", got)
	}
	ed.Undo()
	if got := ed.Text(); got != "a" {
		t.Fatalf("second undo: got %q want a", got)
	}
}

func TestPushUndoStepCapDropsOldest(t *testing.T) {
	ed := mkEditor("x")
	for i := 0; i < maxUndoSteps+10; i++ {
		ed.PushUndo()
	}
	if got := ed.UndoLen(); got != maxUndoSteps {
		t.Fatalf("UndoLen: got %d want the cap %d", got, maxUndoSteps)
	}
}

func TestPushUndoRuneBudgetDropsOldest(t *testing.T) {
	// One line of exactly half the rune budget: only a few snapshots fit.
	const lineLen = maxUndoRunes / 2
	ed := mkEditor(strings.Repeat("x", lineLen))
	for i := 0; i < 5; i++ {
		ed.PushUndo()
	}
	if got := ed.UndoLen(); got != 2 {
		t.Fatalf("UndoLen: got %d want 2 (rune budget should drop the older states)", got)
	}
}

func TestPushUndoKeepsAtLeastOneState(t *testing.T) {
	// A single snapshot larger than the whole budget must survive, so undo
	// stays possible for a huge file instead of silently doing nothing.
	ed := mkEditor(strings.Repeat("x", maxUndoRunes+100))
	ed.PushUndo()
	if ed.UndoLen() != 1 {
		t.Fatalf("UndoLen: got %d want 1", ed.UndoLen())
	}
}

func TestUndoDoesNotAliasTheLiveText(t *testing.T) {
	ed := mkEditor("alpha")
	ed.MoveEnd()
	ed.PushUndo()
	// Mutate heavily after the snapshot: the snapshot must stay untouched.
	ed.InsertString("12345")
	ed.InsertNewline()
	ed.InsertRune('z')
	ed.Backspace()

	if !ed.Undo() {
		t.Fatal("Undo returned false")
	}
	if got := ed.Text(); got != "alpha" {
		t.Fatalf("after undo: got %q want alpha", got)
	}
}

func TestSetLinesReplacesTextAndClampsCursor(t *testing.T) {
	ed := mkEditor("one", "two", "three")
	ed.SetLines([][]rune{[]rune("only")}, 5, 99)
	if got := ed.Text(); got != "only" {
		t.Fatalf("text: got %q want only", got)
	}
	row, col := ed.Cursor()
	if row != 0 || col != 4 {
		t.Fatalf("cursor: got (%d,%d) want (0,4), clamped", row, col)
	}
	if got := strings.Count(ed.Text(), "\n"); got != 0 {
		t.Fatalf("expected a single line, got %d newlines", got)
	}
}

func TestSetLinesEmptyBecomesOneEmptyLine(t *testing.T) {
	ed := mkEditor("one")
	ed.SetLines(nil, 0, 0)
	if got := len(ed.Lines()); got != 1 {
		t.Fatalf("lines: got %d want 1", got)
	}
	if got := ed.Text(); got != "" {
		t.Fatalf("text: got %q want empty", got)
	}
}

func TestSetLinesCopiesInput(t *testing.T) {
	ed := mkEditor("keep")
	src := [][]rune{[]rune("new")}
	ed.SetLines(src, 0, 0)
	src[0][0] = 'X'
	if got := ed.Text(); got != "new" {
		t.Fatalf("editor text changed through the caller's slice: got %q", got)
	}
}
