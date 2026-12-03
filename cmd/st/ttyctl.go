package main

import "os"

// askModifyOtherKeys asks the terminal to report keys that have no control
// character of their own - Ctrl+Enter is one - as an escape sequence, and takes
// the request back when st leaves.
//
// Level 1 leaves every key with an existing code alone, so Ctrl+W, Ctrl+N and
// the rest keep arriving as they did; only the ambiguous ones (Ctrl+Enter,
// Ctrl+Tab) get a sequence. tcell has no way to ask for this, so it goes to the
// terminal directly, on its own handle: writing through tcell's buffer would
// mix the request into a frame.
//
// On Windows and anywhere without /dev/tty this does nothing; the terminal there
// either reports the key already or it does not.
func askModifyOtherKeys() func() {
	f, err := os.OpenFile("/dev/tty", os.O_WRONLY, 0)
	if err != nil {
		return func() {}
	}
	if _, err := f.WriteString("\x1b[>4;1m"); err != nil {
		f.Close()
		return func() {}
	}
	return func() {
		_, _ = f.WriteString("\x1b[>4m")
		f.Close()
	}
}
