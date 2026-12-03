//go:build linux

package main

// A terminal for the shell buffer on Linux: /dev/ptmx opened with plain system
// calls, so no dependency comes in (suntoad-z3s). The same four helpers exist
// for other platforms (pty_other.go), which is how the browser keeps building
// everywhere and says plainly what is missing there.

import (
	"context"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

// shellExe is the shell the buffer runs, and ptySupported says whether this
// platform has the terminal the buffer needs.
const (
	ptySupported   = true
	devTTYRedirect = " </dev/tty >/dev/tty 2>&1"
)

// shellExe is the shell the buffer runs. It is a variable so a test can put a
// shell without job control in its place; the browser never changes it.
var shellExe = "/bin/sh"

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

func startShell(dir string, rows, cols int) (shellTerm, error) {
	if !ptySupported {
		return nil, errNoPTY
	}
	if rows < 6 {
		rows = 24
	}
	if cols < 20 {
		cols = 80
	}
	master, slavePath, err := openPTY()
	if err != nil {
		return nil, err
	}
	setWindow(master, rows, cols)
	slave, err := os.OpenFile(slavePath, os.O_RDWR, 0)
	if err != nil {
		master.Close()
		return nil, err
	}
	// The shell reads its commands from a pipe, not from the terminal: only so
	// can a program that wants input read the terminal itself. Every command
	// leans on the terminal for its input and output (devTTYRedirect).
	inR, inW, err := os.Pipe()
	if err != nil {
		slave.Close()
		master.Close()
		return nil, err
	}
	c := exec.Command(shellExe)
	if dir != "" {
		c.Dir = dir
	}
	c.Env = append(os.Environ(), "TERM=xterm", "PS1=", "PS2=")
	quietSlave(slave)
	c.Stdin, c.Stdout, c.Stderr = inR, slave, slave
	// Ctty counts in the child's own fds: stdin is the pipe, so the terminal
	// is stdout (fd 1).
	c.SysProcAttr = shellSysProcAttr(1)
	if err := c.Start(); err != nil {
		inR.Close()
		inW.Close()
		slave.Close()
		master.Close()
		return nil, err
	}
	inR.Close()
	slave.Close()
	s := &shellSession{
		cmd: c, master: master, in: inW,
		screen: newTermScreen(rows, cols), dir: dir, rows: rows, cols: cols,
	}
	go s.pump()
	// Job control is the shell's, not st's: only a shell that knows "set -m"
	// can stop a program and take it back. Ask it instead of assuming it - with
	// a shell that has no job control, Ctrl-Z would stop the shell as well.
	res, err := s.Run(context.Background(), jobControlProbe)
	s.mu.Lock()
	s.jobControl = jobControlFromAnswer(res.Output, err)
	s.mu.Unlock()
	if res, err := s.Run(context.Background(), "pwd"); err == nil && res.Dir != "" {
		s.mu.Lock()
		s.dir = res.Dir
		s.mu.Unlock()
	}
	return s, nil
}

// wrapCommand is the line as /bin/sh gets it. A builtin of the shell ("fg",
// "jobs") must not run in a subshell: it has to be the shell itself that takes a
// job back, so builtins go in plain (suntoad-z3s).
func wrapCommand(line string) string {
	line = strings.TrimSpace(line)
	if builtinLine(line) {
		return line + "\n"
	}
	return "{ " + line + "\n}" + devTTYRedirect + "\n"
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
