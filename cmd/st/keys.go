package main

import (
	"context"
	"strings"
	"time"

	"github.com/gurucoyote/suntoad/internal/viewer"
	"github.com/gurucoyote/suntoad/keymap"
	"github.com/gurucoyote/suntoad/nav"
)

// buildKeymap is the one table of the reading view (suntoad-5ah.2). It replaced
// a switch with two pending flags: gg and dd are sequences here, and a key that
// both acts and waits (the first d of dd, the first g of gg) is a single node
// with a command and a child.
//
// Counts are deliberately not switched on. 1 to 6 are the heading levels of the
// reading view and a digit cannot be both a level and a count; the conflict is
// written down in docs/design/ui-aus-vannevar.md and waits for a decision.
// noteHistoryTop says the page before was a notes page of this buffer, so b/q/
// Esc belong to getting back to it (a link opened from a note is one step down
// in the same view).
func (a *app) noteHistoryTop() bool {
	if len(a.bufs) == 0 || a.cur >= len(a.bufs) || a.bufs[a.cur] == nil {
		return false
	}
	nv := a.bufs[a.cur].note
	return nv != nil && len(a.hist) > 0 && a.hist[len(a.hist)-1].page == nv.page
}

// mailHistoryTop says the page before was the mail page of this buffer, so
// b/q/Esc belong to getting back to it (a link or attachment opened from
// mail is one step down in the same view).
func (a *app) mailHistoryTop() bool {
	if len(a.bufs) == 0 || a.cur >= len(a.bufs) || a.bufs[a.cur] == nil {
		return false
	}
	mv := a.bufs[a.cur].mail
	return mv != nil && len(a.hist) > 0 && a.hist[len(a.hist)-1].page == mv.page
}

// mailBackStep walks the mail view one level up when a mail page is in front,
// or returns from a page opened out of a mail page (a link or an attachment).
// It reports false outside mail. Notes use the same back habit.
func (a *app) mailBackStep(ctx context.Context) (bool, error) {
	if nv := a.noteHere(); nv != nil {
		return true, a.noteUp(ctx, nv)
	}
	if a.noteHistoryTop() {
		return true, a.back(ctx)
	}
	if mv := a.mailHere(); mv != nil {
		return true, a.mailUp(ctx, mv)
	}
	if a.mailHistoryTop() {
		return true, a.back(ctx)
	}
	return false, nil
}

// mailUp is one step up the mail view. b, B and q use it, so the browser's
// back habit works inside mail too.
func (a *app) mailUp(ctx context.Context, mv *mailView) error {
	switch mv.level {
	case mailMessage:
		return a.mailBackToEnvelopes(ctx, mv)
	case mailEnvelopes, mailMailboxes:
		return a.mailAccounts(ctx, mv)
	case mailAccounts:
		a.mailClose()
	}
	return nil
}

func (a *app) buildKeymap() *keymap.Keymap {
	km := keymap.New()
	km.AddMode(keymap.ModeNormal)

	// bind maps a key to an action that cannot fail.
	bind := func(k keymap.Key, f func()) {
		km.Bind(keymap.ModeNormal, k, func(int) (bool, error) {
			f()
			return false, nil
		})
	}
	// bindErr is the same for an action that reports an error: fetching, a form
	// submit, reading a picture. The message lands on the status line.
	bindErr := func(k keymap.Key, f func() error) {
		km.Bind(keymap.ModeNormal, k, func(int) (bool, error) {
			return false, f()
		})
	}

	down := func() { a.moveDown() }
	up := func() { a.view.MoveUp() }
	pageDown := func() { a.pageDown() }
	pageUp := func() {
		a.view.CursorRow -= a.height()
		a.view.EnsureBounds()
	}

	bind(keymap.Rune('j'), down)
	bind(keymap.KeyOf(keymap.KeyDown), down)
	bind(keymap.Key{Code: keymap.KeyRune, Rune: 'n', Mod: keymap.ModCtrl}, down)
	bind(keymap.Rune('k'), up)
	// Left and right move the cursor through the line so a character selection
	// works on read-only pages too, not only in the editor.
	bind(keymap.KeyOf(keymap.KeyUp), up)
	bind(keymap.KeyOf(keymap.KeyLeft), func() { a.view.MoveLeft() })
	bind(keymap.KeyOf(keymap.KeyRight), func() { a.view.MoveRight() })
	bind(keymap.Key{Code: keymap.KeyRune, Rune: 'p', Mod: keymap.ModCtrl}, up)
	bind(keymap.Rune(' '), pageDown)
	bind(keymap.KeyOf(keymap.KeyPgDn), pageDown)
	// In a mail page b steps up the mail view; elsewhere it stays page up.
	km.Bind(keymap.ModeNormal, keymap.Rune('b'), func(int) (bool, error) {
		if ok, err := a.mailBackStep(a.curCtx); ok {
			return true, err
		}
		pageUp()
		return false, nil
	})
	bind(keymap.KeyOf(keymap.KeyPgUp), pageUp)

	// g waits for a second g. Any other key drops the state and is looked up
	// again at the root, so "g" then "j" still moves one line.
	km.Bind(keymap.ModeNormal, keymap.Rune('g'), func(int) (bool, error) {
		a.msg = "g: g again jumps to the start"
		return true, nil
	})
	bindSequence := func(keys []keymap.Key, f func()) {
		km.Add(keymap.ModeNormal, keys, func(int) (bool, error) {
			f()
			return false, nil
		})
	}
	bindSequence([]keymap.Key{keymap.Rune('g'), keymap.Rune('g')}, func() {
		a.view.MoveTop()
	})

	// The reading keys: a heading, a list, a field, forward and back. The
	// shifted characters are those a German keyboard gives for 1 to 6, matched
	// by character and not by key code.
	bind(keymap.Rune('h'), func() { a.jump(nav.Heading, 0, 1) })
	bind(keymap.Rune('H'), func() { a.jump(nav.Heading, 0, -1) })
	bind(keymap.Rune('l'), func() { a.jump(nav.List, 0, 1) })
	bind(keymap.Rune('L'), func() { a.jump(nav.List, 0, -1) })
	bind(keymap.Rune('e'), func() { a.jump(nav.Field, 0, 1) })
	bind(keymap.Rune('E'), func() { a.jump(nav.Field, 0, -1) })
	for level, r := range []rune{'1', '2', '3', '4', '5', '6'} {
		bind(keymap.Rune(r), func() { a.jump(nav.Heading, level+1, 1) })
	}
	for level, r := range []rune("!\"§$%&") {
		bind(keymap.Rune(r), func() { a.jump(nav.Heading, level+1, -1) })
	}
	bind(keymap.Rune('G'), func() { a.view.MoveBottom() })

	bind(keymap.KeyOf(keymap.KeyTab), func() { a.nextLink(1) })
	bind(keymap.Key{Code: keymap.KeyTab, Mod: keymap.ModShift}, func() { a.nextLink(-1) })

	// Enter depends on what the cursor is on: a field opens and sends, a link
	// follows, anything else does nothing.
	// Shift-Enter opens the link in a new buffer. A terminal that does not
	// report the modifier sends plain Enter; :onew does the same by name.
	bindErr(keymap.Key{Code: keymap.KeyEnter, Mod: keymap.ModShift}, func() error {
		return a.followNew(a.curCtx)
	})
	bindErr(keymap.KeyOf(keymap.KeyEnter), func() error {
		// On a permission question Enter picks the answer under the cursor.
		if a.permChoose() {
			return nil
		}
		// On the session list Enter opens the session under the cursor.
		if a.aiOpenPicked(a.pageWidth()) {
			return nil
		}
		// Enter on a folded block opens or closes it: on a conversation the
		// work is what you want to look at, and the cursor is already there.
		if a.aiTogglesAtCursor() {
			return nil
		}
		if f := a.page.FieldAt(a.view.CursorRow); f != nil {
			return a.activateField(a.curCtx, f)
		}
		return a.follow(a.curCtx)
	})
	bindErr(keymap.Rune('S'), func() error {
		// S sends without editing: a checkbox just toggled, or a search box
		// whose value the visitor already typed.
		if f := a.fieldHere(); f != nil {
			return a.submit(a.curCtx, f)
		}
		a.msg = "no field here"
		return nil
	})

	// Ctrl+Enter sends the noted inline comments as one message, without the
	// input line (suntoad-15k). Nothing noted means nothing sent.
	// A terminal that reports Ctrl+Enter as a line feed (WSL and the Windows
	// Terminal do) reaches st as Ctrl+J; the reader means the same key, so
	// both spellings send (measured 2026-12-03, reported again by Martin
	// 2026-12-07: the comment was noted, Ctrl+Enter did nothing).
	sendNotes := func() {
		if len(a.commentEdited) == 0 {
			a.msg = "no comments to send"
			return
		}
		a.sendComments()
	}
	bind(keymap.Key{Code: keymap.KeyEnter, Mod: keymap.ModCtrl}, sendNotes)
	bind(keymap.Key{Code: keymap.KeyRune, Rune: 'j', Mod: keymap.ModCtrl}, sendNotes)

	bind(keymap.Rune(':'), a.commandPrompt)
	// / and ? search the word literally, \ and | as a regular expression.
	bind(keymap.Rune('/'), func() { a.searchPrompt(1, searchLiteral) })
	bind(keymap.Rune('?'), func() { a.searchPrompt(-1, searchLiteral) })
	bind(keymap.Rune('\\'), func() { a.searchPrompt(1, searchRegex) })
	bind(keymap.Rune('|'), func() { a.searchPrompt(-1, searchRegex) })
	bind(keymap.Rune('n'), func() { a.repeatSearch(1) })
	bind(keymap.Rune('N'), func() { a.repeatSearch(-1) })
	// + and - widen or narrow the context of the filter view.
	bind(keymap.Rune('+'), func() { a.changeFilterContext(1) })
	bind(keymap.Rune('-'), func() { a.changeFilterContext(-1) })

	// v and V select globally, like vim: v character-wise, V line-wise. In an
	// editable buffer they open the source view and an edit session so s can
	// delete the selection; on a read-only page they select the displayed text
	// for y and Esc. The history is a command now (:history).
	km.Bind(keymap.ModeNormal, keymap.Rune('v'), func(int) (bool, error) {
		if !a.beginNormalSelection(viewer.SelChar) {
			a.startCharSelection()
			a.msg = "char selection - y copies, Esc ends it"
		}
		return false, nil
	})
	// R shows the file's own lines (source) and back again.
	bind(keymap.Rune('R'), a.toggleSource)
	// Ctrl-Z hands the terminal back and stops the process; fg brings it back.
	bindErr(keymap.Key{Code: keymap.KeyRune, Rune: 'z', Mod: keymap.ModCtrl}, a.suspend)
	bindErr(keymap.Rune('B'), func() error {
		if ok, err := a.mailBackStep(a.curCtx); ok {
			return err
		}
		return a.back(a.curCtx)
	})
	bindErr(keymap.Rune('F'), func() error { return a.forward(a.curCtx) })
	// o and O open a line below or above and enter insert, globally, as in
	// vim; in a conversation o comments below the block, which is the same
	// "below" in a buffer where no source line can be opened.
	km.Bind(keymap.ModeNormal, keymap.Rune('o'), func(int) (bool, error) {
		a.normalOpenLine(true)
		return false, nil
	})
	km.Bind(keymap.ModeNormal, keymap.Rune('O'), func(int) (bool, error) {
		a.normalOpenLine(false)
		return false, nil
	})
	// T reads the text in the picture on the line. The letter is free and
	// mnemonic for text; the old o moved to opening a line.
	bindErr(keymap.Rune('T'), a.readImageText)
	bindErr(keymap.Rune('r'), func() error { return a.morePages() })
	// q walks the mail view one level up: message to envelopes, envelopes or
	// folders to the account list, and the account list closes the mail buffer.
	// Outside the mail view q is not ours.
	km.Bind(keymap.ModeNormal, keymap.Rune('q'), func(int) (bool, error) {
		return a.mailBackStep(a.curCtx)
	})

	// dd deletes the line under the cursor at once, as in vim and in the
	// editor. On a page that is not the history list it says where it works.
	km.Add(keymap.ModeNormal, []keymap.Key{keymap.Rune('d'), keymap.Rune('d')}, func(int) (bool, error) {
		return false, a.dropVisit()
	})

	// Esc does NOT stop a running turn. In a program of vim's family Esc is the
	// key that ends an insert mode, and a reader presses it without meaning
	// "stop the agent" (Martin, 2026-12-03; suntoad-ai-abbruch). Stopping is
	// Ctrl-C, and only when a turn is running.
	km.Bind(keymap.ModeNormal, keymap.KeyOf(keymap.KeyEsc), func(int) (bool, error) {
		if a.permDlg != nil {
			// Esc on a permission question means no, now.
			a.answerPerm(-1)
			return true, nil
		}
		return false, nil
	})

	// a on the session list shows every directory instead of the current one.
	km.Bind(keymap.ModeNormal, keymap.Rune('a'), func(int) (bool, error) {
		if a.pick == nil {
			return false, nil
		}
		// The picker's name already carries the destination (claude@host).
		h, dest := a.pick.harness, ""
		if i := strings.IndexByte(h, '@'); i > 0 {
			h, dest = h[:i], h[i+1:]
		}
		a.aiPicker(h, dest, a.pageWidth(), true)
		return true, nil
	})

	// z folds, like vim: za toggles the block under the cursor, zo opens it,
	// zc closes it, zR opens everything, zM closes everything. Folding works
	// on the blocks of a stored conversation; anywhere else it says so.
	km.Bind(keymap.ModeNormal, keymap.Rune('z'), func(int) (bool, error) {
		if a.ai == nil {
			a.msg = "folding exists in sessions (st <file>.jsonl)"
			return false, nil
		}
		a.msg = "za toggles, zo opens, zc closes, zR opens all, zM closes all"
		return true, nil
	})
	for key, mode := range map[rune]string{
		'a': "toggle", 'o': "open", 'c': "close", 'R': "allOpen", 'M': "allClose",
	} {
		km.Add(keymap.ModeNormal, []keymap.Key{keymap.Rune('z'), keymap.Rune(key)}, func(int) (bool, error) {
			a.aiToggle(mode)
			return false, nil
		})
	}

	// Quitting an agent conversation is not the same as closing a pager: a
	// running turn and unsent work go with it. Q therefore asks, QQ leaves at
	// once (Martin, 2026-12-03).
	bind(keymap.Rune('Q'), a.quitAsk)
	// Ctrl-C stops a running turn; with no turn behind it, it ends st as it
	// always did. One key, and it never does both.
	bind(keymap.Key{Code: keymap.KeyRune, Rune: 'c', Mod: keymap.ModCtrl}, func() {
		if a.turnRunning() {
			a.liveCancel()
			return
		}
		a.quit = true
	})

	// i enters the editor on a text or Markdown file (suntoad-5ah.8).
	bind(keymap.Rune('i'), a.startEdit)
	// V selects whole lines, y puts them into the register, p sets it down.
	// In an editable buffer V also opens the source view and edit session so
	// s can delete the selected lines; on a read-only page it selects the
	// displayed lines for y, as before.
	km.Bind(keymap.ModeNormal, keymap.Rune('V'), func(int) (bool, error) {
		if !a.beginNormalSelection(viewer.SelLine) {
			a.startLineSelection()
		}
		return false, nil
	})
	// s removes an active selection in editable buffers and enters insert;
	// a read-only selection can only be copied with y.
	km.Bind(keymap.ModeNormal, keymap.Rune('s'), func(int) (bool, error) {
		if a.view.SelectMode == viewer.SelNone {
			a.msg = "select with v or V first, then s deletes the selection"
			return false, nil
		}
		if !a.editableBuffer() {
			a.msg = "read only: y copies the selection, s deletes only in editable buffers"
			return false, nil
		}
		if a.edit == nil {
			a.beginNormalSelection(a.view.SelectMode)
		}
		if !a.deleteEditorSelection() {
			a.msg = "selection could not be deleted"
		}
		return false, nil
	})
	bind(keymap.Rune('y'), func() { a.yankSelection("") })
	bind(keymap.Rune('p'), func() { a.pasteRegister("") })

	a.bindCharJump(km, keymap.ModeNormal)
	a.buildEditKeymap(km)
	return km
}

// buildEditKeymap is the table of edit mode: motions and line operations on the
// file's own lines, with the repeat counts the reading view cannot have
// (1 to 6 are heading levels there).
func (a *app) buildEditKeymap(km *keymap.Keymap) {
	em := keymap.ModeEdit
	km.AddMode(em)
	// ebind binds an action that takes the repeat count.
	ebind := func(keys []keymap.Key, f func(n int)) {
		km.Add(em, keys, func(n int) (bool, error) {
			f(n)
			return false, nil
		})
	}
	moveN := func(n int, f func()) {
		if n < 1 {
			n = 1
		}
		for i := 0; i < n; i++ {
			f()
		}
	}
	down := func(n int) { moveN(n, a.view.MoveDown) }
	up := func(n int) { moveN(n, a.view.MoveUp) }
	left := func(n int) { moveN(n, a.view.MoveLeft) }
	right := func(n int) { moveN(n, a.view.MoveRight) }

	ebind([]keymap.Key{keymap.Rune('j')}, down)
	ebind([]keymap.Key{keymap.KeyOf(keymap.KeyDown)}, down)
	ebind([]keymap.Key{keymap.Key{Code: keymap.KeyRune, Rune: 'n', Mod: keymap.ModCtrl}}, down)
	ebind([]keymap.Key{keymap.Rune('k')}, up)
	ebind([]keymap.Key{keymap.KeyOf(keymap.KeyUp)}, up)
	ebind([]keymap.Key{keymap.Key{Code: keymap.KeyRune, Rune: 'p', Mod: keymap.ModCtrl}}, up)
	// h/l are heading and list keys where the view has them, not vim's
	// left/right (Martin does not use j/k/h/l for movement); in the source
	// view they are not applicable. Arrow Left/Right move the cursor here.
	ebind([]keymap.Key{keymap.KeyOf(keymap.KeyLeft)}, left)
	ebind([]keymap.Key{keymap.KeyOf(keymap.KeyRight)}, right)
	ebind([]keymap.Key{keymap.Rune('0')}, func(int) { a.view.MoveLineStart() })
	ebind([]keymap.Key{keymap.KeyOf(keymap.KeyHome)}, func(int) { a.view.MoveLineStart() })
	ebind([]keymap.Key{keymap.Rune('$')}, func(int) { a.view.MoveLineEnd() })
	ebind([]keymap.Key{keymap.KeyOf(keymap.KeyEnd)}, func(int) { a.view.MoveLineEnd() })
	ebind([]keymap.Key{keymap.Rune(' ')}, func(n int) {
		ah := a.height()
		moveN(n, func() {
			a.view.CursorRow += ah
			a.view.EnsureBounds()
		})
	})
	ebind([]keymap.Key{keymap.KeyOf(keymap.KeyPgDn)}, func(n int) {
		ah := a.height()
		moveN(n, func() {
			a.view.CursorRow += ah
			a.view.EnsureBounds()
		})
	})
	ebind([]keymap.Key{keymap.Rune('b')}, func(n int) {
		ah := a.height()
		moveN(n, func() {
			a.view.CursorRow -= ah
			a.view.EnsureBounds()
		})
	})
	ebind([]keymap.Key{keymap.KeyOf(keymap.KeyPgUp)}, func(n int) {
		ah := a.height()
		moveN(n, func() {
			a.view.CursorRow -= ah
			a.view.EnsureBounds()
		})
	})

	// G is the last line, or line n with a count; gg the first.
	ebind([]keymap.Key{keymap.Rune('G')}, func(n int) {
		if n > 1 {
			a.view.CursorRow = min(n-1, len(a.view.Lines)-1)
		} else {
			a.view.CursorRow = len(a.view.Lines) - 1
		}
		a.view.EnsureBounds()
	})
	km.Add(em, []keymap.Key{keymap.Rune('g'), keymap.Rune('g')}, func(int) (bool, error) {
		a.view.CursorRow = 0
		a.view.EnsureBounds()
		return false, nil
	})

	// Entering the text.
	ebind([]keymap.Key{keymap.Rune('i')}, func(int) { a.setInsert(true) })
	ebind([]keymap.Key{keymap.Rune('a')}, func(int) {
		a.view.MoveRight()
		a.setInsert(true)
	})
	ebind([]keymap.Key{keymap.Rune('A')}, func(int) {
		a.view.MoveLineEnd()
		a.setInsert(true)
	})
	ebind([]keymap.Key{keymap.Rune('I')}, func(int) {
		a.view.MoveLineStart()
		a.setInsert(true)
	})
	ebind([]keymap.Key{keymap.Rune('o')}, func(n int) {
		a.editOp(n, func(k int) {
			for i := 0; i < k; i++ {
				a.edit.ed.InsertLineBelow()
			}
		})
		a.setInsert(true)
	})
	ebind([]keymap.Key{keymap.Rune('O')}, func(n int) {
		a.editOp(n, func(k int) {
			for i := 0; i < k; i++ {
				a.edit.ed.InsertLineAbove()
			}
		})
		a.setInsert(true)
	})

	// Changing text.
	ebind([]keymap.Key{keymap.Rune('x')}, func(n int) {
		a.editOp(n, func(k int) {
			for i := 0; i < k; i++ {
				a.edit.ed.Delete()
			}
		})
	})
	ebind([]keymap.Key{keymap.KeyOf(keymap.KeyDelete)}, func(n int) {
		a.editOp(n, func(k int) {
			for i := 0; i < k; i++ {
				a.edit.ed.Delete()
			}
		})
	})
	ebind([]keymap.Key{keymap.Rune('X')}, func(n int) {
		a.editOp(n, func(k int) {
			for i := 0; i < k; i++ {
				a.edit.ed.Backspace()
			}
		})
	})
	km.Add(em, []keymap.Key{keymap.Rune('d'), keymap.Rune('d')}, func(n int) (bool, error) {
		a.editDeleteLine(n)
		return false, nil
	})
	// dw, diw and daw all delete the word left of the cursor, as in vannevar.
	wordDelete := func(n int) {
		a.editOp(n, func(k int) {
			for i := 0; i < k; i++ {
				a.edit.ed.DeleteWord()
			}
		})
	}
	km.Add(em, []keymap.Key{keymap.Rune('d'), keymap.Rune('w')}, func(n int) (bool, error) {
		wordDelete(n)
		return false, nil
	})
	km.Add(em, []keymap.Key{keymap.Rune('d'), keymap.Rune('i'), keymap.Rune('w')}, func(n int) (bool, error) {
		wordDelete(n)
		return false, nil
	})
	km.Add(em, []keymap.Key{keymap.Rune('d'), keymap.Rune('a'), keymap.Rune('w')}, func(n int) (bool, error) {
		wordDelete(n)
		return false, nil
	})

	// Undo and redo.
	ebind([]keymap.Key{keymap.Rune('u')}, func(n int) {
		for i := 0; i < max(n, 1); i++ {
			if !a.edit.ed.Undo() {
				a.msg = "nothing left to undo"
				break
			}
		}
		a.afterEdit()
	})
	ebind([]keymap.Key{keymap.Key{Code: keymap.KeyRune, Rune: 'r', Mod: keymap.ModCtrl}}, func(n int) {
		for i := 0; i < max(n, 1); i++ {
			if !a.edit.ed.Redo() {
				a.msg = "nothing left to repeat"
				break
			}
		}
		a.afterEdit()
	})

	// ^ is the first non-blank column here; 0 and $ are bound above.
	ebind([]keymap.Key{keymap.Rune('^')}, func(int) { a.firstNonBlank() })
	a.bindCharJump(km, em)

	// Selection and the register inside the editor.
	ebind([]keymap.Key{keymap.Rune('v')}, func(int) { a.startCharSelection() })
	ebind([]keymap.Key{keymap.Rune('V')}, func(int) { a.startLineSelection() })
	ebind([]keymap.Key{keymap.Rune('y')}, func(int) { a.yankSelection("") })
	ebind([]keymap.Key{keymap.Rune('p')}, func(int) { a.pasteRegister("") })
	ebind([]keymap.Key{keymap.Rune('s')}, func(int) {
		if !a.deleteEditorSelection() {
			a.msg = "select with v or V first, then s deletes the selection"
		}
	})

	// Leaving and the rest of the browser keys.
	ebind([]keymap.Key{keymap.KeyOf(keymap.KeyEsc)}, func(int) { a.leaveEdit() })
	ebind([]keymap.Key{keymap.Rune(':')}, func(int) { a.commandPrompt() })
	ebind([]keymap.Key{keymap.Rune('R')}, func(int) { a.msg = "in edit mode R shows nothing new" })
	km.Bind(em, keymap.Key{Code: keymap.KeyRune, Rune: 'z', Mod: keymap.ModCtrl}, func(int) (bool, error) {
		return false, a.suspend()
	})
}

// quitAsk leaves on the second Q within a short while and only announces that
// on the first: one key must not end a conversation with an agent inside it.
func (a *app) quitAsk() {
	// TWO seconds, not one: a finger on a screenreader setup is slower than a
	// keystroke, and the question must not expire under it (2026-12-03).
	if !a.quitArmedAt.IsZero() && time.Since(a.quitArmedAt) < 2*time.Second {
		a.quit = true
		return
	}
	a.quitArmedAt = time.Now()
	if a.live != nil {
		a.msg = "Q again quits st - the running conversation ends with"
	} else {
		a.msg = "Q again quits st"
	}
}
