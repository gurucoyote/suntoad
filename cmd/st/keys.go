package main

import (
	"suntoad/keymap"
	"suntoad/nav"
)

// buildKeymap is the one table of the reading view (suntoad-5ah.2). It replaced
// a switch with two pending flags: gg and dd are sequences here, and a key that
// both acts and waits (the first d of dd, the first g of gg) is a single node
// with a command and a child.
//
// Counts are deliberately not switched on. 1 to 6 are the heading levels of the
// reading view and a digit cannot be both a level and a count; the conflict is
// written down in docs/design/ui-aus-vannevar.md and waits for a decision.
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

	down := func() { a.view.MoveDown() }
	up := func() { a.view.MoveUp() }
	pageDown := func() {
		a.view.CursorRow += a.height()
		a.view.EnsureBounds()
	}
	pageUp := func() {
		a.view.CursorRow -= a.height()
		a.view.EnsureBounds()
	}

	bind(keymap.Rune('j'), down)
	bind(keymap.KeyOf(keymap.KeyDown), down)
	bind(keymap.Key{Code: keymap.KeyRune, Rune: 'n', Mod: keymap.ModCtrl}, down)
	bind(keymap.Rune('k'), up)
	bind(keymap.KeyOf(keymap.KeyUp), up)
	bind(keymap.Key{Code: keymap.KeyRune, Rune: 'p', Mod: keymap.ModCtrl}, up)
	bind(keymap.Rune(' '), pageDown)
	bind(keymap.KeyOf(keymap.KeyPgDn), pageDown)
	bind(keymap.Rune('b'), pageUp)
	bind(keymap.KeyOf(keymap.KeyPgUp), pageUp)

	// g waits for a second g. Any other key drops the state and is looked up
	// again at the root, so "g" then "j" still moves one line.
	km.Bind(keymap.ModeNormal, keymap.Rune('g'), func(int) (bool, error) {
		a.msg = "g: noch einmal g springt an den Anfang"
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
		a.msg = "hier ist kein Feld"
		return nil
	})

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

	bind(keymap.Rune('v'), a.showHistory)
	// R shows the file's own lines (source) and back again.
	bind(keymap.Rune('R'), a.toggleSource)
	// Ctrl-Z hands the terminal back and stops the process; fg brings it back.
	bindErr(keymap.Key{Code: keymap.KeyRune, Rune: 'z', Mod: keymap.ModCtrl}, a.suspend)
	bindErr(keymap.Rune('B'), func() error { return a.back(a.curCtx) })
	bindErr(keymap.Rune('F'), func() error { return a.forward(a.curCtx) })
	bindErr(keymap.Rune('o'), a.readImage)
	bindErr(keymap.Rune('r'), a.morePages)

	// d asks once and deletes on the second press, only on a page the browser
	// built itself (the history, the help). On a fetched page it says where it
	// works instead of doing nothing.
	km.Bind(keymap.ModeNormal, keymap.Rune('d'), func(int) (bool, error) {
		if !a.page.Built {
			a.msg = "dd löscht nur im Verlauf (v)"
			return false, nil
		}
		a.msg = "d noch einmal drücken löscht diese Zeile"
		return true, nil
	})
	km.Add(keymap.ModeNormal, []keymap.Key{keymap.Rune('d'), keymap.Rune('d')}, func(int) (bool, error) {
		return false, a.dropVisit()
	})

	quit := func() { a.quit = true }
	bind(keymap.Rune('q'), quit)
	bind(keymap.Rune('Q'), quit)
	bind(keymap.Key{Code: keymap.KeyRune, Rune: 'c', Mod: keymap.ModCtrl}, quit)

	return km
}
