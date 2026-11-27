//go:build windows

package main

import "golang.org/x/sys/windows"

// checkTerminal reports, before the screen is built, whether there is a console
// to draw on.
//
// Why: tcell's Windows branch blocks in NewScreen when the process has no
// console handle - started through a WSL pipe, st.exe sat there for 300 s with
// nothing on stdout and nothing on stderr (suntoad-0qg, seen 2026-11-25). A
// screenreader user cannot tell that apart from a crash. So the answer is said
// in words and the exit is non-zero.
func checkTerminal() error {
	for _, h := range []struct {
		name string
		kind uint32
	}{
		{"Eingabe", windows.STD_INPUT_HANDLE},
		{"Ausgabe", windows.STD_OUTPUT_HANDLE},
	} {
		handle, err := windows.GetStdHandle(h.kind)
		if err != nil || handle == 0 || handle == windows.InvalidHandle {
			return noConsole(h.name)
		}
		var mode uint32
		if err := windows.GetConsoleMode(handle, &mode); err != nil {
			return noConsole(h.name)
		}
	}
	return nil
}

func noConsole(which string) error { return errNoConsole(which) }
