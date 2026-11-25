package input

import "github.com/gdamore/tcell/v2"

// FromTcell maps a tcell key event into a normalized Event. Ctrl-Z keeps its
// own key so a caller can suspend; every other Ctrl+letter arrives as a rune
// with ModCtrl, because tcell reports it that way.
//
// Note: tcell aliases ctrl-h/i/m/[ to Backspace/Tab/Enter/Escape. They cannot
// be told apart from the plain keys here, so they count as the plain key.
func FromTcell(ev *tcell.EventKey) Event {
	if ev == nil {
		return Event{Key: KeyNone}
	}

	key := KeyNone
	runeVal := rune(0)
	forceCtrl := false
	keyVal := ev.Key()
	switch keyVal {
	case tcell.KeyRune:
		key = KeyRune
		runeVal = ev.Rune()
	case tcell.KeyEscape:
		key = KeyEscape
	case tcell.KeyEnter:
		key = KeyEnter
	case tcell.KeyTab:
		key = KeyTab
	case tcell.KeyBacktab:
		key = KeyBacktab
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		key = KeyBackspace
	case tcell.KeyDelete:
		key = KeyDelete
	case tcell.KeyUp:
		key = KeyUp
	case tcell.KeyDown:
		key = KeyDown
	case tcell.KeyLeft:
		key = KeyLeft
	case tcell.KeyRight:
		key = KeyRight
	case tcell.KeyHome:
		key = KeyHome
	case tcell.KeyEnd:
		key = KeyEnd
	case tcell.KeyPgUp:
		key = KeyPageUp
	case tcell.KeyPgDn:
		key = KeyPageDown
	case tcell.KeyCtrlZ:
		key = KeyCtrlZ
		forceCtrl = true
	default:
		if keyVal >= tcell.KeyCtrlA && keyVal <= tcell.KeyCtrlZ {
			key = KeyRune
			runeVal = rune('a' + (keyVal - tcell.KeyCtrlA))
			forceCtrl = true
		}
	}

	mod := ModNone
	if ev.Modifiers()&tcell.ModShift != 0 {
		mod |= ModShift
	}
	if ev.Modifiers()&tcell.ModCtrl != 0 {
		mod |= ModCtrl
	}
	if ev.Modifiers()&tcell.ModAlt != 0 {
		mod |= ModAlt
	}
	if ev.Modifiers()&tcell.ModMeta != 0 {
		mod |= ModMeta
	}
	if forceCtrl {
		mod |= ModCtrl
	}

	return Event{Key: key, Rune: runeVal, Mod: mod}
}
