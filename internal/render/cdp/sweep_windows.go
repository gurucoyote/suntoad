//go:build windows

package cdp

// On Windows there is nothing to sweep: the records are written by the same code
// as on Unix, but a process cannot be looked up in /proc and a process group
// cannot be signalled from the standard library. Since the headless browser is a
// Unix service here (obscura lives at /usr/local/bin), the sweep is a no-op that
// only forgets old records.

var ppidOf = readPPID

func readPPID(int) int { return 0 }

func alive(int) bool { return false }

func killGroup(int) {}
