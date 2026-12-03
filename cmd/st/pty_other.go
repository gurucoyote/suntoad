//go:build !linux && !windows

package main

// The shell buffer needs a terminal. On Linux it opens one itself
// (pty_linux.go); here it says so instead of pretending. Building the browser
// for Windows stays possible, and a shell buffer answers with this message
// rather than a broken window (suntoad-z3s).

import (
	"os"
	"syscall"
)

const (
	shellExe       = ""
	ptySupported   = false
	devTTYRedirect = ""
)

func openPTY() (*os.File, string, error) { return nil, "", errNoPTY }

func ioctl(fd int, req uintptr, arg uintptr) error { return errNoPTY }

func setWindow(f *os.File, rows, cols int) {}

func quietSlave(f *os.File) {}

func shellSysProcAttr(ctty int) *syscall.SysProcAttr { return nil }

func signalGroup(pid int, stop bool) error { return errNoPTY }

func wrapCommand(line string) string { return line + "\n" }

// startShell has no terminal to offer here.
func startShell(dir string, rows, cols int) (shellTerm, error) { return nil, errNoPTY }
