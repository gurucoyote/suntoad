//go:build !windows

package main

// checkTerminal has nothing to check off Windows: tcell reports a missing
// terminal itself ("st: open /dev/tty: no such device or address", exit 1).
func checkTerminal() error { return nil }
