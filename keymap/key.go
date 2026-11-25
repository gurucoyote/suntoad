package keymap

// Code identifies the kind of a key press, independent of any terminal.
type Code int

const (
	KeyNone Code = iota
	KeyRune
	KeyEsc
	KeyEnter
	KeyTab
	KeyBackspace
	KeyDelete
	KeyUp
	KeyDown
	KeyLeft
	KeyRight
	KeyHome
	KeyEnd
	KeyPgUp
	KeyPgDn
)

// Mod is a bit set of modifier keys held while a key was pressed. Flags are
// independent bits and may be combined with |.
type Mod int

const (
	ModNone  Mod = 0
	ModShift Mod = 1 << iota
	ModCtrl
	ModAlt
)

// Key is a single, comparable key press. The zero value is the unnamed key
// KeyNone. Key is usable as a map key.
type Key struct {
	Code Code
	Rune rune
	Mod  Mod
}

// Rune returns a Key for a printable character.
func Rune(r rune) Key {
	return Key{Code: KeyRune, Rune: r}
}

// KeyOf returns a Key for a named key code; the rune is left unset.
func KeyOf(c Code) Key {
	return Key{Code: c}
}
