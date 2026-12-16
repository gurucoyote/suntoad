package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/gurucoyote/suntoad/internal/browser"
	"github.com/gurucoyote/suntoad/internal/editor"
	"github.com/gurucoyote/suntoad/internal/viewer"
	"github.com/gurucoyote/suntoad/keymap"
)

// editSession is the edit mode of the buffer in front: the line editor over the
// file's own lines, and whether they differ from what is on disk
// (suntoad-5ah.8).
type editSession struct {
	ed *editor.Editor
	// saved is the text as of the last read or write; dirty means the editor no
	// longer matches it.
	saved string
	dirty bool
	// insert is insert mode (typing goes in); group keeps a whole typing run as
	// one undo step.
	insert bool
	group  bool
	// eol and final describe the file's line ends, so writing keeps the file's
	// style (a Windows file stays CRLF, a file without a last line end keeps
	// none).
	eol   string
	final bool
	// escCount counts Esc presses that would leave a changed buffer.
	escCount int
	// comp is the Tab completion cycle on a recipient line; nil after typing.
	comp *addrCompletion
}

// editActive is true while the editor owns the buffer in front.
func (a *app) editActive() bool {
	return a.edit != nil
}

// insertMode is true while typing goes into the text.
func (a *app) insertMode() bool {
	return a.edit != nil && a.edit.insert
}

// editableBuffer reports whether the buffer in front has source lines the
// editor may change. A fetched page, a PDF or a built list has none.
func (a *app) editableBuffer() bool {
	doc := a.sourceDoc()
	return doc != nil && doc.Src != nil
}

// normalOpenLine is o/O in the reading view of an editable buffer: open the
// editor if needed, insert a line below or above the cursor and enter insert.
// On a read-only page it says why it cannot. On a conversation block o keeps
// its comment-below meaning (there is no source line to open).
func (a *app) normalOpenLine(below bool) {
	if a.ai != nil {
		a.startCommentEdit(below)
		return
	}
	if !a.editableBuffer() {
		key := "o"
		if !below {
			key = "O"
		}
		a.msg = fmt.Sprintf("read only: %s opens a line only in editable buffers", key)
		return
	}
	if a.edit == nil {
		a.startEdit()
		if a.edit == nil {
			return
		}
	}
	a.editOp(1, func(int) {
		if below {
			a.edit.ed.InsertLineBelow()
		} else {
			a.edit.ed.InsertLineAbove()
		}
	})
	a.setInsert(true)
}

// beginNormalSelection is v/V in normal mode on an editable buffer: open the
// source view and an edit session in edit-normal mode (not insert), then start
// the visual selection, so s can delete exactly the selected source text.
// Without editable source it answers false and v keeps its history meaning.
func (a *app) beginNormalSelection(mode viewer.SelMode) bool {
	if !a.editableBuffer() {
		return false
	}
	if a.edit == nil {
		a.startEdit()
		if a.edit == nil {
			return true
		}
		a.setInsert(false)
	}
	if mode == viewer.SelChar {
		a.startCharSelection()
		a.msg = "char selection - s deletes, Esc ends it"
	} else {
		a.startLineSelection()
		a.msg = "line selection - s deletes, Esc ends it"
	}
	return true
}

// startEdit is i: edit the file's own lines. A page without source lines - a
// fetched page, a PDF, a DOCX - is read only.
func (a *app) startEdit() {
	if a.edit != nil {
		a.setInsert(true)
		return
	}
	// On a conversation, i comments on the block under the cursor (suntoad-15k).
	if a.ai != nil {
		a.startCommentEdit(false)
		return
	}
	// In a shell buffer i is the command line, as in a terminal (suntoad-shell):
	// one line, Enter runs it.
	if a.wayOf() == "shell" {
		a.shellPrompt()
		return
	}
	doc := a.sourceDoc()
	if doc.Src == nil {
		a.msg = "read only: only text and Markdown files can be edited"
		return
	}
	eol, final := "\n", true
	if len(doc.Src.Ends) > 0 {
		last := doc.Src.Ends[len(doc.Src.Ends)-1]
		if last == "" {
			final = false
		} else {
			eol = last
		}
	}
	lines := make([][]rune, len(doc.Src.Lines))
	for i, line := range doc.Src.Lines {
		lines[i] = []rune(line)
	}
	ed := editor.New(lines)
	ed.SetCursor(min(a.view.CursorRow, len(lines)-1), 0)
	a.edit = &editSession{ed: ed, saved: ed.Text(), eol: eol, final: final}
	// Counts belong to the editor: 3dd, d2w. In the reading view a digit is a
	// heading level, so they are off there (decision of 2026-11-25 20:46).
	a.enableCounts(true)
	if !a.srcActive() {
		a.toggleSource()
	}
	a.drawEditView()
	a.setInsert(true)
	a.msg = "Editing: i or typing writes, Esc ends the insert, :w writes the file"
}

// leaveEdit is Esc in edit mode without insert: back to reading. A changed
// buffer asks first, because Esc should not throw work away by accident.
func (a *app) leaveEdit() {
	if a.edit == nil {
		return
	}
	if a.edit.dirty && a.edit.escCount < 1 {
		a.edit.escCount++
		a.msg = "unsaved changes - :w writes, Esc again discards them"
		return
	}
	a.edit = nil
	a.enableCounts(false)
	a.disp.SetMode(keymap.ModeNormal)
	a.msg = "editing finished"
}

// setInsert switches typing on or off.
func (a *app) setInsert(on bool) {
	if a.edit == nil {
		return
	}
	a.edit.insert = on
	a.edit.group = false
	if on {
		// Typing starts where the cursor is on screen, not where the last
		// operation left the editor (found in tmux, suntoad-5ah.9).
		a.syncEditorCursor()
	}
	if on {
		a.disp.SetMode(keymap.ModeInsert)
	} else {
		a.disp.SetMode(keymap.ModeEdit)
	}
}

// enableCounts turns the repeat-count digits on (in the editor) or off (in the
// reading view, where 1 to 6 jump to heading levels).
func (a *app) enableCounts(on bool) {
	digits := make([]keymap.Key, 0, 10)
	for r := '1'; r <= '9'; r++ {
		digits = append(digits, keymap.Rune(r))
	}
	digits = append(digits, keymap.Rune('0'))
	if on {
		a.keys.SetCountDigits(digits...)
		return
	}
	a.keys.SetCountDigits()
}

// insertKey handles one key while typing. It answers true when the key went into
// the text, so the dispatcher does not look it up in the key table.
func (a *app) insertKey(k keymap.Key) bool {
	s := a.edit
	if s == nil {
		return false
	}
	switch k.Code {
	case keymap.KeyEsc:
		a.setInsert(false)
		return true
	}
	if k.Mod != keymap.ModNone && k.Mod != keymap.ModShift {
		// Ctrl and Alt combinations stay with the key table (Ctrl-Z suspends).
		return false
	}
	switch k.Code {
	case keymap.KeyEnter:
		s.comp = nil
		a.editChange(func() { s.ed.InsertNewline() })
		return true
	case keymap.KeyBackspace:
		s.comp = nil
		a.editChange(func() { s.ed.Backspace() })
		return true
	case keymap.KeyTab:
		if a.tryCompleteRecipient() {
			return true
		}
		s.comp = nil
		a.editChange(func() { s.ed.InsertRune('	') })
		return true
	case keymap.KeyLeft:
		a.insertMove(s.ed.MoveLeft)
		return true
	case keymap.KeyRight:
		a.insertMove(s.ed.MoveRight)
		return true
	case keymap.KeyUp:
		a.insertMove(s.ed.MoveUp)
		return true
	case keymap.KeyDown:
		a.insertMove(s.ed.MoveDown)
		return true
	case keymap.KeyHome:
		a.insertMove(s.ed.MoveHome)
		return true
	case keymap.KeyEnd:
		a.insertMove(s.ed.MoveEnd)
		return true
	case keymap.KeyPgUp:
		a.insertMove(func() { s.ed.MovePageUp(a.height()) })
		return true
	case keymap.KeyPgDn:
		a.insertMove(func() { s.ed.MovePageDown(a.height()) })
		return true
	case keymap.KeyRune:
		if k.Mod == keymap.ModCtrl {
			return false
		}
		s.comp = nil
		r := k.Rune
		a.editChange(func() { s.ed.InsertRune(r) })
		return true
	}
	return false
}

// insertMove moves the cursor inside insert mode, where the keymap has no
// motion bindings: arrows, Home and End would otherwise do nothing.
func (a *app) insertMove(f func()) {
	s := a.edit
	if s == nil {
		return
	}
	a.syncEditorCursor()
	s.group = false
	f()
	a.drawEditView()
}

// editChange runs one change inside the current undo group and redraws. A whole
// typing run is one undo step.
func (a *app) editChange(f func()) {
	s := a.edit
	if s == nil {
		return
	}
	if !s.group {
		s.group = true
		s.ed.PushUndo()
	}
	f()
	a.afterEdit()
}

// editOp runs one normal-mode operation as its own undo step, repeated count
// times.
func (a *app) editOp(count int, f func(n int)) {
	s := a.edit
	if s == nil {
		return
	}
	if count < 1 {
		count = 1
	}
	a.syncEditorCursor()
	s.group = false
	s.ed.PushUndo()
	f(count)
	a.afterEdit()
}

// afterEdit writes the editor's lines back into the source, lays the view out
// again at the same place, and updates the changed marker.
func (a *app) afterEdit() {
	s := a.edit
	if s == nil {
		return
	}
	doc := a.sourceDoc()
	if doc.Src == nil {
		return
	}
	lines := s.ed.Lines()
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = string(l)
	}
	doc.Src.Lines = out
	ends := make([]string, len(out))
	for i := range out {
		if i < len(doc.Src.Ends) && doc.Src.Ends[i] != "" {
			ends[i] = doc.Src.Ends[i]
			continue
		}
		ends[i] = s.eol
	}
	if len(ends) > 0 && !s.final {
		ends[len(ends)-1] = ""
	}
	doc.Src.Ends = ends
	s.dirty = s.ed.Text() != s.saved
	a.drawEditView()
}

// drawEditView lays the source out for the current width and puts the cursor on
// the editor's position.
func (a *app) drawEditView() {
	s := a.edit
	if s == nil {
		return
	}
	doc := a.sourceDoc()
	row, col := s.ed.Cursor()
	a.rebuildSource(a.pageWidth())
	line := ""
	if row >= 0 && row < len(doc.Src.Lines) {
		line = doc.Src.Lines[row]
	}
	offsets := browser.WrapOffsets(line, a.src.cols)
	piece := 0
	for p := 1; p < len(offsets); p++ {
		if offsets[p] <= col {
			piece = p
		}
	}
	a.view.CursorRow = min(a.rowOfSource(row)+piece, len(a.view.Lines)-1)
	a.view.CursorCol = col - offsets[piece]
	a.view.EnsureBounds()
}

// rowOfSource is the first screen row of a source line.
func (a *app) rowOfSource(srcLine int) int {
	if a.src == nil {
		return 0
	}
	for i, r := range a.src.rows {
		if r == srcLine {
			return i
		}
	}
	return 0
}

// syncEditorCursor hands the viewer's cursor to the editor, so an operation runs
// where the visitor sees the cursor.
func (a *app) syncEditorCursor() {
	s := a.edit
	if s == nil {
		return
	}
	row := a.sourceLine()
	if row < 0 {
		return
	}
	col := a.view.CursorCol
	if a.src != nil && row < len(a.sourceDoc().Src.Lines) {
		offsets := browser.WrapOffsets(a.sourceDoc().Src.Lines[row], a.src.cols)
		piece := a.view.CursorRow - a.rowOfSource(row)
		if piece >= 0 && piece < len(offsets) {
			col += offsets[piece]
		}
	}
	s.ed.SetCursor(row, col)
}

// editCommand is :w, :new and the rest while editing.
func (a *app) writeFile(args string) error {
	s := a.edit
	if s == nil {
		return fmt.Errorf("kein Editor offen")
	}
	doc := a.sourceDoc()
	if doc.Src == nil {
		return fmt.Errorf("keine Datei zum Schreiben")
	}
	content := string(doc.Src.Bytes())
	switch {
	case args == "":
		if doc.Src.Path == "" {
			return fmt.Errorf("wohin? :w <datei>")
		}
		if err := os.WriteFile(doc.Src.Path, []byte(content), 0o644); err != nil {
			return err
		}
		s.saved = s.ed.Text()
		s.dirty = false
		a.msg = fmt.Sprintf("%d Bytes nach %s geschrieben", len(content), doc.Src.Path)
		return nil
	case strings.HasPrefix(args, ">>"):
		target := strings.TrimSpace(strings.TrimPrefix(args, ">>"))
		if target == "" {
			return fmt.Errorf("wohin anhaengen? :w >>datei")
		}
		f, err := os.OpenFile(target, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		defer f.Close()
		n, err := f.WriteString(content)
		if err != nil {
			return err
		}
		a.msg = fmt.Sprintf("%d Bytes an %s angehaengt", n, target)
		return nil
	case strings.HasPrefix(args, "!"):
		// Deliberate, and said in the help: this runs a command with the
		// buffer as its input.
		cmdline := strings.TrimSpace(strings.TrimPrefix(args, "!"))
		if cmdline == "" {
			return fmt.Errorf("welcher Befehl? :w !befehl")
		}
		cmd := exec.Command("sh", "-c", cmdline)
		cmd.Stdin = strings.NewReader(content)
		out, err := cmd.CombinedOutput()
		if err != nil {
			msg := strings.TrimSpace(string(out))
			if msg == "" {
				msg = err.Error()
			}
			return fmt.Errorf("Befehl scheiterte: %s", msg)
		}
		a.msg = fmt.Sprintf("%d Bytes an %s uebergeben", len(content), cmdline)
		return nil
	}
	target := args
	if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
		return err
	}
	// The buffer is bound to the new file from now on.
	doc.Src.Path = target
	if len(a.bufs) > 0 && a.cur < len(a.bufs) && a.bufs[a.cur].page == doc {
		a.bufs[a.cur].name = filepath.Base(target)
	}
	s.saved = s.ed.Text()
	s.dirty = false
	a.msg = fmt.Sprintf("%d Bytes nach %s geschrieben", len(content), target)
	return nil
}

// blockedByDirtyEdit stops a navigation while the editor holds changes: losing
// text without a word would be the worst thing an editor can do. It answers true
// when it stopped the caller.
func (a *app) blockedByDirtyEdit() bool {
	if a.edit == nil {
		return false
	}
	if !a.edit.dirty {
		a.endEditSilently()
		return false
	}
	a.msg = "unsaved changes - :w writes, :q ends editing"
	return true
}

// endEditSilently drops the editor when the buffer is left, without asking:
// switching buffers or opening a page is a deliberate step away.
func (a *app) endEditSilently() {
	if a.edit == nil {
		return
	}
	a.edit = nil
	a.enableCounts(false)
	a.disp.SetMode(keymap.ModeNormal)
}

// newFile is :new: an empty text buffer with no file behind it yet.
func (a *app) newFile(name string) {
	src := &browser.Source{Path: name}
	if name != "" {
		src.Lines = []string{""}
		src.Ends = []string{"\n"}
	}
	page := &browser.Page{Title: "new", Lines: []browser.Line{{Text: "", Field: -1}}, Src: src}
	if name != "" {
		page.URL = "file://" + filepath.Clean(name)
	}
	a.saveBuffer()
	a.bufs = append(a.bufs, &buffer{page: page, name: "new"})
	a.cur = len(a.bufs) - 1
	a.hist, a.fwd = nil, nil
	a.setPage(page)
	a.msg = "new buffer - i writes, :w <file> saves"
}

// editDeleteLine deletes dd lines at once, as in vim; the history's dd keeps
// its own question, because it drops a visited page rather than text.
func (a *app) editDeleteLine(count int) {
	s := a.edit
	if s == nil {
		return
	}
	a.editOp(count, func(n int) {
		for i := 0; i < n; i++ {
			s.ed.DeleteLine()
		}
	})
}

// viewToSource maps a view row and column (wrapped source display) back to the
// source line and rune column of the editor.
func (a *app) viewToSource(row, col int) (int, int) {
	doc := a.sourceDoc()
	if a.src == nil || len(a.src.rows) == 0 || doc == nil || doc.Src == nil {
		return row, col
	}
	if row < 0 {
		row = 0
	}
	if row >= len(a.src.rows) {
		row = len(a.src.rows) - 1
	}
	srow := a.src.rows[row]
	if srow < 0 {
		srow = 0
	}
	if srow >= len(doc.Src.Lines) {
		return srow, col
	}
	line := doc.Src.Lines[srow]
	offsets := browser.WrapOffsets(line, a.src.cols)
	piece := row - a.rowOfSource(srow)
	off := 0
	if piece >= 0 && piece < len(offsets) {
		off = offsets[piece]
	}
	col += off
	if n := len([]rune(line)); col > n {
		col = n
	}
	if col < 0 {
		col = 0
	}
	return srow, col
}

// deleteEditorSelection is s with an active v/V selection: remove exactly the
// selected text (or whole lines for V), end the selection and enter insert so
// the visitor can type a replacement, as visual s in vim does.
func (a *app) deleteEditorSelection() bool {
	s := a.edit
	if s == nil || a.view.SelectMode == viewer.SelNone {
		return false
	}
	sr, sc, er, ec, ok := a.view.SelectionRange()
	if !ok {
		return false
	}
	mode := a.view.SelectMode
	srow, scol := a.viewToSource(sr, sc)
	erow, ecol := a.viewToSource(er, ec)
	if mode == viewer.SelChar {
		if srow > erow || (srow == erow && scol > ecol) {
			srow, scol, erow, ecol = erow, ecol, srow, scol
		}
	}
	a.view.ClearSelection()
	a.editOp(1, func(int) {
		if mode == viewer.SelLine {
			n := erow - srow + 1
			if n < 1 {
				n = 1
			}
			for i := 0; i < n; i++ {
				s.ed.SetCursor(srow, 0)
				s.ed.DeleteLine()
			}
			return
		}
		s.ed.DeleteRange(srow, scol, erow, ecol)
	})
	a.setInsert(true)
	return true
}
