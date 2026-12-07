package main

import (
	"fmt"

	"github.com/gurucoyote/suntoad/keymap"
)

// findCharInLine is f and t: move to the next r in the line, or one column
// before it with t. It looks right only; a miss says so instead of moving.
func (a *app) findCharInLine(r rune, till bool) {
	row := a.view.CursorRow
	if row < 0 || row >= len(a.view.Lines) {
		return
	}
	line := a.view.Lines[row]
	for i := a.view.CursorCol + 1; i < len(line); i++ {
		if line[i] != r {
			continue
		}
		if till {
			i--
		}
		a.view.CursorCol = max(i, 0)
		a.view.EnsureBounds()
		return
	}
	a.msg = fmt.Sprintf("%q steht rechts nicht mehr", string(r))
}

// firstNonBlank is ^ in the editor: the first column that is not a space or a
// tab.
func (a *app) firstNonBlank() {
	row := a.view.CursorRow
	if row < 0 || row >= len(a.view.Lines) {
		return
	}
	line := a.view.Lines[row]
	col := 0
	for i, r := range line {
		if r != ' ' && r != '\t' {
			col = i
			break
		}
	}
	a.view.CursorCol = col
	a.view.EnsureBounds()
}

// bindCharJump puts f and t into a mode. They take the next key as their
// argument, which is what keymap.BindArg is for.
func (a *app) bindCharJump(km *keymap.Keymap, mode keymap.Mode) {
	jump := func(till bool) keymap.ArgCommand {
		return func(k keymap.Key) (keymap.Result, error) {
			if k.Code != keymap.KeyRune {
				return keymap.ResultCancelled, nil
			}
			a.findCharInLine(k.Rune, till)
			return keymap.ResultHandled, nil
		}
	}
	km.BindArg(mode, keymap.Rune('f'), jump(false))
	km.BindArg(mode, keymap.Rune('t'), jump(true))
}
