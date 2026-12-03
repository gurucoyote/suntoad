//go:build linux

package main

// A terminal for the shell buffer on Linux: /dev/ptmx opened with plain system
// calls, so no dependency comes in (suntoad-z3s). The same four helpers exist
// for other platforms (pty_other.go), which is how the browser keeps building
// everywhere and says plainly what is missing there.

import (
	"os"
	"strconv"
	"syscall"
	"unsafe"
)

// shellExe is the shell the buffer runs, and ptySupported says whether this
// platform has the terminal the buffer needs.
const (
	shellExe       = "/bin/sh"
	ptySupported   = true
	devTTYRedirect = " </dev/tty >/dev/tty 2>&1"
)

// openPTY returns the master side and the path of the slave.
func openPTY() (*os.File, string, error) {
	fd, err := syscall.Open("/dev/ptmx", syscall.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, "", err
	}
	var unlock int32
	if err := ioctl(fd, syscall.TIOCSPTLCK, uintptr(unsafe.Pointer(&unlock))); err != nil {
		syscall.Close(fd)
		return nil, "", err
	}
	var n uint32
	if err := ioctl(fd, syscall.TIOCGPTN, uintptr(unsafe.Pointer(&n))); err != nil {
		syscall.Close(fd)
		return nil, "", err
	}
	return os.NewFile(uintptr(fd), "ptmx"), "/dev/pts/" + strconv.Itoa(int(n)), nil
}

func ioctl(fd int, req uintptr, arg uintptr) error {
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), req, arg); errno != 0 {
		return errno
	}
	return nil
}

// setWindow tells the terminal how big it is, which is what a full-screen
// program asks for.
func setWindow(f *os.File, rows, cols int) {
	ws := struct{ Row, Col, X, Y uint16 }{uint16(rows), uint16(cols), 0, 0}
	_ = ioctl(int(f.Fd()), syscall.TIOCSWINSZ, uintptr(unsafe.Pointer(&ws)))
}

// quietSlave turns the echo off: st writes the command itself and shows it as
// the heading of the run, so the terminal must not send it back a second time.
func quietSlave(f *os.File) {
	var t syscall.Termios
	fd := int(f.Fd())
	if err := ioctl(fd, syscall.TCGETS, uintptr(unsafe.Pointer(&t))); err != nil {
		return
	}
	t.Lflag &^= syscall.ECHO | syscall.ECHONL
	_ = ioctl(fd, syscall.TCSETS, uintptr(unsafe.Pointer(&t)))
}

// shellSysProcAttr makes the child a session leader whose controlling terminal
// is the given fd of its own table, which is what a PTY needs.
func shellSysProcAttr(ctty int) *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: ctty}
}

// signalGroup sends a signal to the whole process group of the shell: that is
// how a running program is stopped and started again.
func signalGroup(pid int, stop bool) error {
	if pid == 0 {
		return errNoShell
	}
	sig := syscall.SIGCONT
	if stop {
		sig = syscall.SIGTSTP
	}
	return syscall.Kill(-pid, sig)
}
