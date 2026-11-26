package editor

import (
	"strings"

	"suntoad/internal/ui/wordbreak"
)

// Undo history limits. A snapshot copies every line, so both the number of
// steps and the total runes held are capped; the oldest steps are dropped
// first. The values are deliberately generous for text buffers and small
// enough to stay bounded for very large files.
const (
	maxUndoSteps = 200
	maxUndoRunes = 2000000
)

// editorState is one undo snapshot: the whole text plus the cursor position.
type editorState struct {
	lines [][]rune
	row   int
	col   int
}

// Editor is a pure, UI-independent line editor.
// It operates on a slice of rune slices (lines) with a cursor (row, col).
// It also keeps an undo history (see PushUndo/Undo); the decision of when a
// snapshot is taken (a whole insert run counts as one step) belongs to the
// caller, not here.
type Editor struct {
	lines     [][]rune
	row       int
	col       int
	undo      []editorState
	undoRunes int
	redo      []editorState
	redoRunes int
}

// New creates an editor from the given lines.
// The input is deep-copied so the caller's slice is not mutated.
// If lines is empty, it is initialized to a single empty line.
func New(lines [][]rune) *Editor {
	if len(lines) == 0 {
		return &Editor{
			lines: [][]rune{[]rune("")},
			row:   0,
			col:   0,
		}
	}
	cp := make([][]rune, len(lines))
	for i, l := range lines {
		cp[i] = append([]rune(nil), l...)
	}
	return &Editor{
		lines: cp,
		row:   0,
		col:   0,
	}
}

// Lines returns a copy of the editor's lines so callers cannot mutate internal state.
func (e *Editor) Lines() [][]rune {
	cp := make([][]rune, len(e.lines))
	for i, l := range e.lines {
		cp[i] = append([]rune(nil), l...)
	}
	return cp
}

// SetLines replaces the text and the cursor. It is used by operations that
// rebuild the text outside the editing primitives (deleting a visual
// selection), so the editor stays the single source of truth. The input is
// deep-copied and the cursor is clamped; an empty slice becomes one empty line.
func (e *Editor) SetLines(lines [][]rune, row, col int) {
	cp := make([][]rune, len(lines))
	for i, l := range lines {
		cp[i] = append([]rune(nil), l...)
	}
	if len(cp) == 0 {
		cp = [][]rune{[]rune("")}
	}
	e.lines = cp
	e.row = row
	e.col = col
	e.clampCursor()
}

// Text joins all lines with "\n".
func (e *Editor) Text() string {
	parts := make([]string, len(e.lines))
	for i, l := range e.lines {
		parts[i] = string(l)
	}
	return strings.Join(parts, "\n")
}

// Cursor returns the current cursor position.
func (e *Editor) Cursor() (row, col int) {
	return e.row, e.col
}

// SetCursor moves the cursor, clamping it into the text. It is used when the
// caller moved the cursor elsewhere (the viewer in normal mode) and the editor
// has to follow before an operation runs.
func (e *Editor) SetCursor(row, col int) {
	e.row = row
	e.col = col
	e.clampCursor()
}

// lineLen returns the length of the given row, clamped to valid range.
func (e *Editor) lineLen(row int) int {
	if row < 0 || row >= len(e.lines) {
		return 0
	}
	return len(e.lines[row])
}

// clampCursor ensures row/col are within valid bounds.
func (e *Editor) clampCursor() {
	if e.row < 0 {
		e.row = 0
	}
	if e.row >= len(e.lines) {
		e.row = len(e.lines) - 1
		if e.row < 0 {
			e.row = 0
		}
	}
	ll := e.lineLen(e.row)
	if e.col > ll {
		e.col = ll
	}
	if e.col < 0 {
		e.col = 0
	}
}

// InsertRune inserts a rune at the cursor position and advances the cursor.
func (e *Editor) InsertRune(r rune) {
	e.clampCursor()
	line := e.lines[e.row]
	col := e.col
	e.lines[e.row] = append(line[:col], append([]rune{r}, line[col:]...)...)
	e.col++
}

// InsertString inserts a string at the current cursor position.
// Newline characters start a real new line (like typing Enter).
func (e *Editor) InsertString(s string) {
	for _, r := range s {
		if r == '\n' {
			e.InsertNewline()
		} else {
			e.InsertRune(r)
		}
	}
}

// InsertNewline splits the current line at the cursor.
// The left part stays as the current line; the right part merges with the next line
// (replacing the existing newline). If there is no next line, the right part becomes
// a new empty-following line (standard newline).
// Cursor moves to (row+1, 0).
func (e *Editor) InsertNewline() {
	e.clampCursor()
	line := e.lines[e.row]
	col := e.col
	left := append([]rune(nil), line[:col]...)
	right := append([]rune(nil), line[col:]...)
	e.lines[e.row] = left

	if e.row+1 < len(e.lines) {
		// Merge right part with the next line, replacing the existing newline.
		merged := append(right, e.lines[e.row+1]...)
		e.lines[e.row+1] = merged
		e.row++
		e.col = 0
		return
	}

	// No next line — just add a new line with the right part.
	newLines := make([][]rune, 0, len(e.lines)+1)
	newLines = append(newLines, e.lines...)
	newLines = append(newLines, right)
	e.lines = newLines
	e.row++
	e.col = 0
}

// Backspace deletes the character before the cursor.
// If cursor is at col 0 and not on the first line, it merges the current line
// onto the previous line (removes the newline).
func (e *Editor) Backspace() {
	e.clampCursor()
	if e.col > 0 {
		// Delete rune before cursor on the same line.
		line := e.lines[e.row]
		col := e.col
		e.lines[e.row] = append(line[:col-1], line[col:]...)
		e.col--
		return
	}
	// col == 0: merge with previous line if possible.
	if e.row == 0 {
		return // already at top-left, no-op
	}
	prevLen := len(e.lines[e.row-1])
	merged := append(e.lines[e.row-1], e.lines[e.row]...)
	e.lines = append(e.lines[:e.row], e.lines[e.row+1:]...)
	e.lines[e.row-1] = merged
	e.row--
	e.col = prevLen
}

// DeleteWord deletes the word left of the cursor together with the separators
// before it. At the start of a line it does nothing; it never joins lines.
func (e *Editor) DeleteWord() {
	e.clampCursor()
	if e.col == 0 {
		return
	}
	line := e.lines[e.row]
	i := e.col
	for i > 0 && !wordbreak.IsWordRune(line[i-1]) {
		i--
	}
	for i > 0 && wordbreak.IsWordRune(line[i-1]) {
		i--
	}
	if i == e.col {
		return
	}
	e.lines[e.row] = append(line[:i], line[e.col:]...)
	e.col = i
}

// Delete deletes the character at the cursor.
// If cursor is past the end of the current line and there is a next line,
// it merges the next line onto the current line (removes the newline).
func (e *Editor) Delete() {
	e.clampCursor()
	ll := e.lineLen(e.row)
	if e.col < ll {
		// Delete rune at cursor on the same line.
		line := e.lines[e.row]
		col := e.col
		e.lines[e.row] = append(line[:col], line[col+1:]...)
		return
	}
	// col == ll: merge with next line if possible.
	if e.row >= len(e.lines)-1 {
		return // last line, no-op
	}
	merged := append(e.lines[e.row], e.lines[e.row+1]...)
	e.lines = append(e.lines[:e.row+1], e.lines[e.row+2:]...)
	e.lines[e.row] = merged
	// col stays the same (it's the join point)
}

// InsertLineBelow inserts a new empty line below the cursor line (vim 'o'),
// placing the cursor at its start.
func (e *Editor) InsertLineBelow() {
	e.clampCursor()
	insertAt := e.row + 1
	blank := []rune{}
	newLines := make([][]rune, 0, len(e.lines)+1)
	newLines = append(newLines, e.lines[:insertAt]...)
	newLines = append(newLines, blank)
	newLines = append(newLines, e.lines[insertAt:]...)
	e.lines = newLines
	e.row = insertAt
	e.col = 0
}

// InsertLineAbove inserts a new empty line above the cursor line (vim 'O'),
// placing the cursor at its start.
func (e *Editor) InsertLineAbove() {
	e.clampCursor()
	insertAt := e.row
	blank := []rune{}
	newLines := make([][]rune, 0, len(e.lines)+1)
	newLines = append(newLines, e.lines[:insertAt]...)
	newLines = append(newLines, blank)
	newLines = append(newLines, e.lines[insertAt:]...)
	e.lines = newLines
	// Cursor stays on the newly inserted (now) current line.
	e.col = 0
}

// DeleteLine removes the current line (vim 'dd') and returns its content.
// The cursor moves to the following line, or the previous one when the last
// line was deleted. If there is only one line, it is emptied rather than
// removed (a buffer keeps at least one line).
func (e *Editor) DeleteLine() string {
	e.clampCursor()
	line := e.lines[e.row]
	deleted := string(line)
	if len(e.lines) == 1 {
		e.lines[0] = []rune{}
		e.row = 0
		e.col = 0
		return deleted
	}
	if e.row == len(e.lines)-1 {
		// Deleting the last line: move cursor to the new last line.
		e.lines = e.lines[:len(e.lines)-1]
		e.row = len(e.lines) - 1
	} else {
		e.lines = append(e.lines[:e.row], e.lines[e.row+1:]...)
		// Cursor stays on the following line that shifted into this position.
	}
	e.col = 0
	if e.row < 0 {
		e.row = 0
	}
	return deleted
}

// MoveLeft moves the cursor one position left, clamped.
func (e *Editor) MoveLeft() {
	e.col--
	e.clampCursor()
}

// MoveRight moves the cursor one position right, clamped.
func (e *Editor) MoveRight() {
	e.col++
	e.clampCursor()
}

// MoveUp moves the cursor one row up, clamping col to new line length.
func (e *Editor) MoveUp() {
	e.row--
	e.clampCursor()
}

// MoveDown moves the cursor one row down, clamping col to new line length.
func (e *Editor) MoveDown() {
	e.row++
	e.clampCursor()
}

// MoveHome moves the cursor to column 0 of the current row.
func (e *Editor) MoveHome() {
	e.col = 0
}

// MoveEnd moves the cursor to the end of the current row.
func (e *Editor) MoveEnd() {
	e.clampCursor()
	e.col = len(e.lines[e.row])
}

// MovePageDown moves the cursor down by pg rows, clamping.
func (e *Editor) MovePageDown(pg int) {
	e.row += pg
	e.clampCursor()
}

// MovePageUp moves the cursor up by pg rows, clamping.
func (e *Editor) MovePageUp(pg int) {
	e.row -= pg
	e.clampCursor()
}

// PushUndo records the current text and cursor as one undo step. The caller
// decides when: once per normal-mode operation, and once per contiguous insert
// run (not per keystroke). States beyond the limits are dropped, oldest first.
// A new change also discards the redo history: what was undone is no longer
// reachable.
func (e *Editor) PushUndo() {
	cp := e.snapshotLines()
	e.undo = append(e.undo, editorState{lines: cp, row: e.row, col: e.col})
	e.undoRunes += runesInLines(cp)
	e.trimUndo()
	e.redo = nil
	e.redoRunes = 0
}

// snapshotLines deep-copies the current text.
func (e *Editor) snapshotLines() [][]rune {
	cp := make([][]rune, len(e.lines))
	for i, l := range e.lines {
		cp[i] = append([]rune(nil), l...)
	}
	return cp
}

// trimUndo enforces the step and rune limits by dropping the oldest states.
// At least one state is always kept, so a single huge snapshot cannot empty
// the history.
func (e *Editor) trimUndo() {
	for len(e.undo) > 1 && (len(e.undo) > maxUndoSteps || e.undoRunes > maxUndoRunes) {
		e.undoRunes -= runesInLines(e.undo[0].lines)
		e.undo = e.undo[1:]
	}
}

// Undo restores the most recent snapshot and reports whether one existed. The
// state it replaces is kept on the redo stack.
func (e *Editor) Undo() bool {
	if len(e.undo) == 0 {
		return false
	}
	current := editorState{lines: e.snapshotLines(), row: e.row, col: e.col}
	e.pushRedo(current)

	prev := e.undo[len(e.undo)-1]
	e.undo = e.undo[:len(e.undo)-1]
	e.undoRunes -= runesInLines(prev.lines)
	e.lines = prev.lines
	e.row = prev.row
	e.col = prev.col
	e.clampCursor()
	return true
}

// Redo restores a state that Undo put aside and reports whether one existed.
// The state it replaces goes back onto the undo stack, so undo and redo can be
// alternated.
func (e *Editor) Redo() bool {
	if len(e.redo) == 0 {
		return false
	}
	next := e.redo[len(e.redo)-1]
	e.redo = e.redo[:len(e.redo)-1]
	e.redoRunes -= runesInLines(next.lines)

	current := editorState{lines: e.snapshotLines(), row: e.row, col: e.col}
	e.undo = append(e.undo, current)
	e.undoRunes += runesInLines(current.lines)
	e.trimUndo()

	e.lines = next.lines
	e.row = next.row
	e.col = next.col
	e.clampCursor()
	return true
}

// pushRedo records a state on the redo stack, honouring the same limits as the
// undo stack (a redo step is never dropped: it is the only copy of that state).
func (e *Editor) pushRedo(st editorState) {
	e.redo = append(e.redo, st)
	e.redoRunes += runesInLines(st.lines)
	for len(e.redo) > 1 && (len(e.redo) > maxUndoSteps || e.redoRunes > maxUndoRunes) {
		e.redoRunes -= runesInLines(e.redo[0].lines)
		e.redo = e.redo[1:]
	}
}

// CanUndo reports whether there is a step to undo.
func (e *Editor) CanUndo() bool {
	return len(e.undo) > 0
}

// CanRedo reports whether there is a step to redo.
func (e *Editor) CanRedo() bool {
	return len(e.redo) > 0
}

// UndoLen reports how many undo steps are available (used by tests and status).
func (e *Editor) UndoLen() int {
	return len(e.undo)
}

// RedoLen reports how many redo steps are available.
func (e *Editor) RedoLen() int {
	return len(e.redo)
}

// runesInLines counts the runes held by a line slice.
func runesInLines(lines [][]rune) int {
	n := 0
	for _, l := range lines {
		n += len(l)
	}
	return n
}

// DeleteRange removes the character range from (sr, sc) inclusive to
// (er, ec) exclusive. It returns the deleted text as a string and moves
// the cursor to (sr, sc). sr and er are row indices; sc and ec are column
// indices within those rows.
//
// The range is exclusive at the end, like a Go slice bound:
// DeleteRange(0, 2, 0, 5) deletes columns 2, 3, 4.
//
// If sr == er, the range is on one line and sc must be <= ec.
// If sr < er, the range spans multiple lines: deletes from sc on sr to
// ec on er, including the newlines between the rows.
//
// An empty range (sr==er && sc>=ec) produces "" and does nothing.
func (e *Editor) DeleteRange(sr, sc, er, ec int) string {
	if e == nil || len(e.lines) == 0 {
		return ""
	}

	// Clamp rows to valid range.
	if sr < 0 {
		sr = 0
	}
	if sr >= len(e.lines) {
		sr = len(e.lines) - 1
	}
	if er < 0 {
		er = 0
	}
	if er >= len(e.lines) {
		er = len(e.lines) - 1
	}

	// Clamp columns to actual line lengths.
	lineSR := e.lines[sr]
	if sc > len(lineSR) {
		sc = len(lineSR)
	}
	if sc < 0 {
		sc = 0
	}
	lineER := e.lines[er]
	if ec > len(lineER) {
		ec = len(lineER)
	}
	if ec < 0 {
		ec = 0
	}

	if sr == er && sc >= ec {
		return ""
	}

	if sr == er {
		// Single-line range.
		deleted := string(lineSR[sc:ec])
		newLine := append([]rune(nil), lineSR[:sc]...)
		newLine = append(newLine, lineSR[ec:]...)
		e.lines[sr] = newLine
		e.row = sr
		e.col = sc
		return deleted
	}

	// Multi-line range.
	// Collect deleted parts: first line from sc, middle lines, last line up to ec.
	var parts []string
	parts = append(parts, string(lineSR[sc:]))
	for i := sr + 1; i < er; i++ {
		parts = append(parts, string(e.lines[i]))
	}
	parts = append(parts, string(lineER[:ec]))
	deleted := ""
	for i, p := range parts {
		if i > 0 {
			deleted += "\n"
		}
		deleted += p
	}

	// Build the remaining lines: keep sr's prefix, merge er's suffix if any,
	// drop lines between.
	prefix := append([]rune(nil), lineSR[:sc]...)
	suffix := append([]rune(nil), lineER[ec:]...)
	merged := append(prefix, suffix...)

	newLines := make([][]rune, 0, len(e.lines)-(er-sr))
	newLines = append(newLines, e.lines[:sr]...)
	newLines = append(newLines, merged) // this replaces sr with merged content
	newLines = append(newLines, e.lines[er+1:]...)
	e.lines = newLines

	e.row = sr
	e.col = sc
	return deleted
}
