package main

import "fmt"

// errNoConsole is the answer when st.exe has no console to draw on. It says what
// to do instead of waiting silently, because a screenreader user cannot tell a
// silent wait apart from a crash (suntoad-0qg).
func errNoConsole(which string) error {
	return fmt.Errorf("braucht ein Konsolenfenster: keine %s-Konsole gefunden - in cmd.exe, PowerShell oder Windows Terminal starten", which)
}
