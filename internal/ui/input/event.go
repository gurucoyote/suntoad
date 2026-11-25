// Package input is a normalized key event, independent of the terminal
// backend. It came from /root/vannevar (internal/ui/input) so the prompt and
// the keymap can be tested without a terminal.
package input

// Key is a normalized key code.
type Key int

const (
	KeyNone Key = iota
	KeyRune
	KeyEscape
	KeyEnter
	KeyTab
	KeyBacktab
	KeyBackspace
	KeyDelete
	KeyUp
	KeyDown
	KeyLeft
	KeyRight
	KeyHome
	KeyEnd
	KeyPageUp
	KeyPageDown
	KeyCtrlZ
)

// ModMask indicates active modifier keys.
type ModMask int

const (
	ModNone  ModMask = 0
	ModShift ModMask = 1 << iota
	ModCtrl
	ModAlt
	ModMeta
)

// Event is one key press, in our words.
type Event struct {
	Key  Key
	Rune rune
	Mod  ModMask
}

// RuneEvent is a printable character.
func RuneEvent(r rune) Event {
	return Event{Key: KeyRune, Rune: r}
}

// KeyEvent is a named key without a character.
func KeyEvent(key Key) Event {
	return Event{Key: key}
}
