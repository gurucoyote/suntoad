package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/gurucoyote/suntoad/internal/browser"
	"github.com/gurucoyote/suntoad/internal/viewer"
)

// editApp writes content to a temp file, loads it as a source page and returns
// the app with the editor open in insert mode.
func editApp(t *testing.T, name, content string) (*app, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newTestApp(t, textLines(2))
	a.page.Src = browser.SplitSource(path, []byte(content))
	a.page.URL = "file://" + path
	press(a, 'i')
	if !a.insertMode() {
		t.Fatalf("i did not open the editor (%q)", a.msg)
	}
	return a, path
}

// typeText sends runes the way the event loop does.
func typeText(a *app, s string) {
	for _, r := range s {
		a.dispatch(tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone))
	}
}

// key sends a named key.
func key(a *app, k tcell.Key) {
	a.dispatch(tcell.NewEventKey(k, 0, tcell.ModNone))
}

// ctrl sends a Ctrl combination.
func ctrl(a *app, r rune) {
	a.dispatch(tcell.NewEventKey(tcell.KeyRune, r, tcell.ModCtrl))
}

func lines(a *app) string {
	return strings.Join(a.sourceDoc().Src.Lines, "|")
}

// readingEditableApp writes content to a temp file and loads it as the
// reading view of an editable buffer, with no edit session open yet.
func readingEditableApp(t *testing.T, name, content string) *app {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newTestApp(t, textLines(2))
	a.page.Src = browser.SplitSource(path, []byte(content))
	a.page.URL = "file://" + path
	return a
}

// TestNormalOpenLineBelowInsertsText: o in the reading view of an editable
// buffer opens the editor, inserts a line below and enters insert; typing goes
// onto that new line, as in vim.
func TestNormalOpenLineBelowInsertsText(t *testing.T) {
	a := readingEditableApp(t, "notiz.txt", "eins\nzwei\n")
	a.view.CursorRow, a.view.CursorCol = 0, 0
	press(a, 'o')
	if a.edit == nil || !a.insertMode() {
		t.Fatalf("o did not open the editor in insert (edit=%v, msg=%q)", a.edit != nil, a.msg)
	}
	typeText(a, "neu ")
	if got := lines(a); got != "eins|neu |zwei" {
		t.Fatalf("o and typing left %q", got)
	}
}

// TestNormalOpenLineAboveInsertsText: O does the same above the cursor line.
func TestNormalOpenLineAboveInsertsText(t *testing.T) {
	a := readingEditableApp(t, "notiz.txt", "eins\nzwei\n")
	a.view.CursorRow, a.view.CursorCol = 1, 0
	press(a, 'O')
	if a.edit == nil || !a.insertMode() {
		t.Fatalf("O did not open the editor in insert (edit=%v, msg=%q)", a.edit != nil, a.msg)
	}
	typeText(a, "neu ")
	if got := lines(a); got != "eins|neu |zwei" {
		t.Fatalf("O and typing left %q", got)
	}
}

// TestNormalOpenLineReadOnly and T: on a read-only page o refuses to open a
// line (and no longer reads a picture); T is the picture text key.
func TestNormalOpenLineReadOnlyAndPictureKey(t *testing.T) {
	a := newTestApp(t, []browser.Line{{Text: "kein Bild", Field: -1}})
	press(a, 'o')
	if a.edit != nil || !strings.Contains(a.msg, "read only") {
		t.Fatalf("o on a read-only page: edit=%v msg=%q", a.edit != nil, a.msg)
	}
	press(a, 'T')
	if !strings.Contains(a.msg, "no picture here") {
		t.Fatalf("T on a line without picture said %q", a.msg)
	}
}

// TestEditHLDoNotMoveLeftRight: h and l are not left/right in the editor;
// arrows still move the cursor column.
func TestEditHLDoNotMoveLeftRight(t *testing.T) {
	a, _ := editApp(t, "notiz.txt", "hallo welt\n")
	a.setInsert(false)
	a.view.CursorRow, a.view.CursorCol = 0, 0
	press(a, 'l')
	if a.view.CursorCol != 0 {
		t.Fatalf("l moved the cursor column to %d", a.view.CursorCol)
	}
	key(a, tcell.KeyRight)
	if a.view.CursorCol != 1 {
		t.Fatalf("Right moved the cursor column to %d", a.view.CursorCol)
	}
	key(a, tcell.KeyLeft)
	if a.view.CursorCol != 0 {
		t.Fatalf("Left moved the cursor column to %d", a.view.CursorCol)
	}
}

// TestNormalModeVDeletesCharSelection: in the reading view of an editable
// buffer v starts a character selection in the source view (not history), and
// s removes the selected characters and enters insert.
func TestNormalModeVDeletesCharSelection(t *testing.T) {
	a := readingEditableApp(t, "notiz.txt", "hallo welt\nzeile zwei\n")
	if a.edit != nil {
		t.Fatal("editor opened before v")
	}
	a.view.CursorRow, a.view.CursorCol = 0, 0
	press(a, 'v')
	if a.edit == nil {
		t.Fatal("v did not open the edit session on an editable buffer")
	}
	if a.view.SelectMode != viewer.SelChar {
		t.Fatalf("v selected mode %v, want char", a.view.SelectMode)
	}
	for i := 0; i < 5; i++ {
		key(a, tcell.KeyRight)
	}
	press(a, 's')
	if got := lines(a); got != " welt|zeile zwei" {
		t.Fatalf("v then s left %q", got)
	}
	if !a.insertMode() {
		t.Fatal("s did not enter insert mode")
	}
}

// TestNormalModeVLineDeletesLines: V in the reading view of an editable buffer
// also opens the source view and selects the whole line; s deletes it.
func TestNormalModeVLineDeletesLines(t *testing.T) {
	a := readingEditableApp(t, "notiz.txt", "eins\nzwei\ndrei\n")
	a.view.CursorRow, a.view.CursorCol = 1, 0
	press(a, 'V')
	if a.edit == nil || a.view.SelectMode != viewer.SelLine {
		t.Fatalf("V did not start a line selection in the editor (edit=%v mode=%v)", a.edit != nil, a.view.SelectMode)
	}
	press(a, 's')
	if got := lines(a); got != "eins|drei" {
		t.Fatalf("V then s left %q", got)
	}
	if !a.insertMode() {
		t.Fatal("s did not enter insert mode")
	}
}

// TestNormalModeVSelectionOnReadOnlyPage: v and V select globally, also on a
// page without editable source; arrow keys move the character cursor, y copies,
// and s says that deletion needs an editable buffer.
func TestNormalModeVSelectionOnReadOnlyPage(t *testing.T) {
	a := newTestApp(t, []browser.Line{{Text: "hallo welt", Field: -1}})
	press(a, 'v')
	if a.edit != nil {
		t.Fatal("v opened an editor on a read-only page")
	}
	if a.view.SelectMode != viewer.SelChar {
		t.Fatalf("v did not start a char selection (%v, %q)", a.view.SelectMode, a.msg)
	}
	for i := 0; i < 5; i++ {
		key(a, tcell.KeyRight)
	}
	press(a, 's')
	if a.view.SelectMode != viewer.SelChar || !strings.Contains(a.msg, "read only") {
		t.Fatalf("s on a read-only selection said %q (mode %v)", a.msg, a.view.SelectMode)
	}
	press(a, 'y')
	if got, ok := a.getReg(""); !ok || got != "hallo" {
		t.Fatalf("y copied %q (ok=%v), want %q", got, ok, "hallo")
	}
}

// TestHistoryCommand: history is :history now, not v.
func TestHistoryCommand(t *testing.T) {
	a := newTestApp(t, textLines(2))
	if _, err := a.command(a.curCtx, "history"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(a.msg, "profile") && !strings.Contains(a.msg, "history") {
		t.Fatalf(":history said %q", a.msg)
	}
	if a.view.SelectMode != viewer.SelNone {
		t.Fatal(":history started a selection")
	}
}

// TestEditTypesAndWrites: typing goes into the file's lines and :w writes them,
// byte for byte, line ends included.
func TestEditTypesAndWrites(t *testing.T) {
	a, path := editApp(t, "notiz.txt", "erste\nzweite\n")
	typeText(a, "NEU ")
	key(a, tcell.KeyEscape)
	if got := lines(a); !strings.HasPrefix(got, "NEU erste") {
		t.Fatalf("typing did not land: %q", got)
	}
	if err := a.writeFile(""); err != nil {
		t.Fatal(err)
	}
	onDisk, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := "NEU erste\nzweite\n"; string(onDisk) != want {
		t.Fatalf("the file is %q, want %q", onDisk, want)
	}
	if a.edit.dirty {
		t.Fatal("the buffer is still marked changed after :w")
	}
}

// TestEditUndoRedo: u takes the change back, Ctrl-R brings it again.
func TestEditUndoRedo(t *testing.T) {
	a, _ := editApp(t, "notiz.txt", "zeile\n")
	typeText(a, "abc")
	key(a, tcell.KeyEscape)
	if !strings.HasPrefix(lines(a), "abc") {
		t.Fatalf("typing did not land: %q", lines(a))
	}
	press(a, 'u')
	if got := lines(a); got != "zeile" {
		t.Fatalf("after u the line is %q", got)
	}
	ctrl(a, 'r')
	if got := lines(a); got != "abczeile" {
		t.Fatalf("after Ctrl-R the line is %q", got)
	}
}

// TestEditWritesACopy: :w <datei> writes a copy and leaves the original alone.
func TestEditWritesACopy(t *testing.T) {
	a, path := editApp(t, "notiz.txt", "inhalt\n")
	copyPath := filepath.Join(t.TempDir(), "kopie.txt")
	typeText(a, "X")
	key(a, tcell.KeyEscape)
	if err := a.writeFile(copyPath); err != nil {
		t.Fatal(err)
	}
	original, _ := os.ReadFile(path)
	copied, err := os.ReadFile(copyPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(original) != "inhalt\n" {
		t.Fatalf("the original changed: %q", original)
	}
	if string(copied) != "Xinhalt\n" {
		t.Fatalf("the copy is %q", copied)
	}
}

// TestEditAppends: :w >>datei appends to another file.
func TestEditAppends(t *testing.T) {
	a, _ := editApp(t, "notiz.txt", "neu\n")
	target := filepath.Join(t.TempDir(), "anhang.txt")
	if err := os.WriteFile(target, []byte("alt\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.writeFile(">>" + target); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "alt\nneu\n" {
		t.Fatalf("the append gave %q", got)
	}
}

// TestEditDDDeletesAtOnce: dd deletes the line immediately, as in vim, and
// 3dd deletes three lines without a question.
func TestEditDDDeletesAtOnce(t *testing.T) {
	a, _ := editApp(t, "notiz.txt", "eins\nzwei\ndrei\n")
	key(a, tcell.KeyEscape)
	press(a, 'd')
	press(a, 'd')
	if a.confirm != nil {
		t.Fatal("dd asked for confirmation")
	}
	if got := lines(a); got != "zwei|drei" {
		t.Fatalf("dd deleted wrongly: %q", got)
	}
}

// TestEditCountsRepeat: 3dd deletes three lines immediately.
func TestEditCountsRepeat(t *testing.T) {
	a, _ := editApp(t, "notiz.txt", "eins\nzwei\ndrei\nvier\n")
	key(a, tcell.KeyEscape)
	press(a, '3')
	press(a, 'd')
	press(a, 'd')
	if got := lines(a); got != "vier" {
		t.Fatalf("3dd left %q", got)
	}
}

// TestEditSelectionSDeletesChar: v selects characters, s removes them and
// enters insert so a replacement can be typed.
func TestEditSelectionSDeletesChar(t *testing.T) {
	a, _ := editApp(t, "notiz.txt", "hallo welt\nzeile zwei\n")
	key(a, tcell.KeyEscape)
	a.view.CursorRow, a.view.CursorCol = 0, 0
	press(a, 'v')
	for i := 0; i < 5; i++ {
		key(a, tcell.KeyRight)
	}
	press(a, 's')
	if got := lines(a); got != " welt|zeile zwei" {
		t.Fatalf("s left %q", got)
	}
	if a.view.SelectMode != viewer.SelNone {
		t.Fatal("s left the selection active")
	}
	if a.edit == nil || !a.edit.insert {
		t.Fatal("s did not enter insert mode")
	}
	typeText(a, "HI ")
	if got := lines(a); got != "HI  welt|zeile zwei" {
		t.Fatalf("replacement gave %q", got)
	}
}

// TestEditSelectionSDeletesLines: V selects whole lines, s removes them at
// once and enters insert.
func TestEditSelectionSDeletesLines(t *testing.T) {
	a, _ := editApp(t, "notiz.txt", "eins\nzwei\ndrei\n")
	key(a, tcell.KeyEscape)
	a.view.CursorRow, a.view.CursorCol = 1, 0
	press(a, 'V')
	press(a, 's')
	if got := lines(a); got != "eins|drei" {
		t.Fatalf("V then s left %q", got)
	}
	if a.view.SelectMode != viewer.SelNone {
		t.Fatal("s left the line selection active")
	}
	if a.edit == nil || !a.edit.insert {
		t.Fatal("s did not enter insert mode")
	}
}

// TestEditIsReadOnlyWithoutSource: a page without source lines says read only
// instead of opening an editor.
func TestEditIsReadOnlyWithoutSource(t *testing.T) {
	a := newTestApp(t, textLines(3))
	press(a, 'i')
	if a.edit != nil {
		t.Fatal("the editor opened on a page without source")
	}
	if !strings.Contains(a.msg, "read only") {
		t.Fatalf("the message is %q", a.msg)
	}
}

// TestEditKeepsLineEnds: a Windows file stays a Windows file, and a file without
// a last line end keeps that too.
func TestEditKeepsLineEnds(t *testing.T) {
	a, path := editApp(t, "win.txt", "eins\r\nzwei")
	typeText(a, "X")
	key(a, tcell.KeyEscape)
	if err := a.writeFile(""); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := "Xeins\r\nzwei"; string(got) != want {
		t.Fatalf("the file is %q, want %q", got, want)
	}
}

// TestEditLeavesWithEscTwice: Esc ends typing, a second Esc on a changed buffer
// warns, a third leaves and keeps the file as it is.
func TestEditLeavesWithEscTwice(t *testing.T) {
	a, path := editApp(t, "notiz.txt", "alt\n")
	typeText(a, "X")
	key(a, tcell.KeyEscape)
	if a.insertMode() {
		t.Fatal("Esc did not end typing")
	}
	key(a, tcell.KeyEscape)
	if a.edit == nil {
		t.Fatal("the first Esc on a changed buffer left the editor")
	}
	if !strings.Contains(a.msg, "unsaved") {
		t.Fatalf("the warning is %q", a.msg)
	}
	key(a, tcell.KeyEscape)
	if a.edit != nil {
		t.Fatal("the second Esc did not leave the editor")
	}
	got, _ := os.ReadFile(path)
	if string(got) != "alt\n" {
		t.Fatalf("leaving wrote to the file: %q", got)
	}
}

// TestNewFileCreatesABuffer: :new gives an empty buffer that can be written.
func TestNewFileCreatesABuffer(t *testing.T) {
	a := newTestApp(t, textLines(2))
	a.newFile("")
	if len(a.bufs) != 1 || a.cur != 0 {
		t.Fatalf("%d buffers, current %d", len(a.bufs), a.cur)
	}
	target := filepath.Join(t.TempDir(), "neu.txt")
	press(a, 'i')
	typeText(a, "hallo")
	key(a, tcell.KeyEscape)
	if err := a.writeFile(target); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	// A new file is written with a closing line end, the way editors do.
	if string(got) != "hallo\n" {
		t.Fatalf("the new file is %q", got)
	}
}

// TestDirtyBufferBlocksNavigation: a buffer with unwritten changes does not
// vanish on a buffer switch, and :q ends the editing instead.
func TestDirtyBufferBlocksNavigation(t *testing.T) {
	a, _ := editApp(t, "notiz.txt", "alt\n")
	typeText(a, "X")
	key(a, tcell.KeyEscape)
	page := a.page
	a.switchTo(0)
	if a.page != page {
		t.Fatal("a buffer switch left the page although the buffer had changes")
	}
	if !strings.Contains(a.msg, "unsaved") {
		t.Fatalf("the message is %q", a.msg)
	}
	a.edit.dirty = false
	a.switchTo(0)
	if a.edit != nil {
		t.Fatal("the editor survived a clean buffer switch")
	}
}

// TestEditEnterMidLineKeepsTheNextLine: Enter in the middle of a line adds a
// line and keeps the following one. vannevar merged them, which deleted a break.
func TestEditEnterMidLineKeepsTheNextLine(t *testing.T) {
	a, path := editApp(t, "notiz.txt", "abcdef\nzweite\n")
	key(a, tcell.KeyEscape)
	press(a, 'g')
	press(a, 'g')
	key(a, tcell.KeyRight)
	key(a, tcell.KeyRight)
	key(a, tcell.KeyRight)
	press(a, 'i')
	key(a, tcell.KeyEnter)
	key(a, tcell.KeyEscape)
	if err := a.writeFile(""); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := "abc\ndef\nzweite\n"; string(got) != want {
		t.Fatalf("the file is %q, want %q", got, want)
	}
}

// TestEditTypesWhereTheCursorIs: the editor takes the cursor from the screen
// when typing starts, so i after a motion writes at the visible place.
func TestEditTypesWhereTheCursorIs(t *testing.T) {
	a, _ := editApp(t, "notiz.txt", "eins\nzwei\n")
	key(a, tcell.KeyEscape)
	press(a, 'j')
	press(a, 'i')
	typeText(a, "X")
	key(a, tcell.KeyEscape)
	if got := lines(a); got != "eins|Xzwei" {
		t.Fatalf("the text is %q", got)
	}
}
