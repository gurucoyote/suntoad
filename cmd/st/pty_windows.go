//go:build windows

package main

// A terminal for the shell buffer on Windows: a pseudoconsole (ConPTY), so a
// program that asks for a terminal finds one (suntoad-59k). The shape follows
// pty_linux.go - one shell, commands go in, output comes back, a marker line
// carries folder and exit status - so the buffer code above does not know which
// of the two it drives.
//
// Three things cost a long search and are worth remembering:
//
//   - PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE takes the handle itself as its value,
//     not a pointer to it. With the pointer the child died at once with
//     STATUS_DLL_INIT_FAILED (0xC0000142), on the desktop too.
//   - CreateProcessW has to be called directly: Go's syscall.CreateProcess sets
//     cb to the size of STARTUPINFO, and then the attribute list is ignored.
//     cb must be sizeof(STARTUPINFOEX) (112 on amd64).
//   - The child must not take over the caller's standard handles. With plain
//     inheritance cmd.exe read an already closed pipe, saw EOF and ended after
//     13 ms with exit code 0 - the console only ever showed its own banner.
//     STARTF_USESTDHANDLES with INVALID_HANDLE_VALUE on all three makes Windows
//     give the child the console's own handles; bInheritHandles stays FALSE.
//
// Proven by a probe run through scripts/winrun.sh: cmd.exe keeps its prompt,
// "echo hallo" answers "hallo", cd changes the folder. The same file is tested
// by cmd/st/pty_windows_test.go.

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

const (
	shellExe       = "cmd.exe"
	ptySupported   = true
	devTTYRedirect = ""
)

var (
	kernel32                         = syscall.NewLazyDLL("kernel32.dll")
	procCreatePseudoConsole          = kernel32.NewProc("CreatePseudoConsole")
	procResizePseudoConsole          = kernel32.NewProc("ResizePseudoConsole")
	procClosePseudoConsole           = kernel32.NewProc("ClosePseudoConsole")
	procInitializeProcThreadAttrList = kernel32.NewProc("InitializeProcThreadAttributeList")
	procUpdateProcThreadAttribute    = kernel32.NewProc("UpdateProcThreadAttribute")
	procCreateProcessW               = kernel32.NewProc("CreateProcessW")
	procSetHandleInformation         = kernel32.NewProc("SetHandleInformation")
)

const (
	extendedStartupInfoPresent       = 0x00080000
	startfUseStdHandles              = 0x00000100
	handleFlagInherit                = 0x00000001
	procThreadAttributePseudoConsole = 0x00020016
	winStillActive                   = 259
)

type coord struct{ X, Y int16 }

// startInfoEx is STARTUPINFOEX: the plain structure plus the attribute list.
type startInfoEx struct {
	si   syscall.StartupInfo
	attr unsafe.Pointer
}

func packCoord(cols, rows int) uint32 {
	c := coord{X: int16(cols), Y: int16(rows)}
	return *(*uint32)(unsafe.Pointer(&c))
}

// winDebug appends to a report file, so a console that dies without a screen
// still leaves a trail. Set SUNTOAD_WIN_DEBUG to switch it on.
func winDebug(format string, args ...any) {
	if os.Getenv("SUNTOAD_WIN_DEBUG") == "" {
		return
	}
	f, err := os.OpenFile(filepath.Join(os.TempDir(), "st-conpty.log"),
		os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, format+"\n", args...)
}

type winSession struct {
	mu      sync.Mutex
	proc    syscall.ProcessInformation
	hpc     syscall.Handle
	in      syscall.Handle
	out     syscall.Handle
	raw     []byte
	carry   []byte
	screen  *termScreen
	dir     string
	busy    bool
	dead    bool
	pending string
	rows    int
	cols    int
}

var winSeq atomic.Int64

// startShell opens cmd.exe on a pseudoconsole in dir.
func startShell(dir string, rows, cols int) (shellTerm, error) {
	if rows < 6 {
		rows = 24
	}
	if cols < 20 {
		cols = 80
	}
	sa := syscall.SecurityAttributes{
		Length:        uint32(unsafe.Sizeof(syscall.SecurityAttributes{})),
		InheritHandle: 1,
	}
	var inR, inW, outR, outW syscall.Handle
	if err := syscall.CreatePipe(&inR, &inW, &sa, 0); err != nil {
		return nil, fmt.Errorf("Eingaberohr: %w", err)
	}
	if err := syscall.CreatePipe(&outR, &outW, &sa, 0); err != nil {
		return nil, fmt.Errorf("Ausgaberohr: %w", err)
	}
	// Only the ends the console needs are inheritable; ours are not, and the
	// child inherits nothing at all (see below).
	procSetHandleInformation.Call(uintptr(inR), handleFlagInherit, 1)
	procSetHandleInformation.Call(uintptr(outW), handleFlagInherit, 1)
	procSetHandleInformation.Call(uintptr(inW), handleFlagInherit, 0)
	procSetHandleInformation.Call(uintptr(outR), handleFlagInherit, 0)

	var hpc syscall.Handle
	hr, _, _ := procCreatePseudoConsole.Call(uintptr(packCoord(cols, rows)),
		uintptr(inR), uintptr(outW), 0, uintptr(unsafe.Pointer(&hpc)))
	if int32(hr) < 0 {
		syscall.CloseHandle(inR)
		syscall.CloseHandle(inW)
		syscall.CloseHandle(outR)
		syscall.CloseHandle(outW)
		return nil, fmt.Errorf("CreatePseudoConsole: 0x%x", uint32(hr))
	}
	// The pseudoconsole keeps its own references to these ends.
	syscall.CloseHandle(inR)
	syscall.CloseHandle(outW)

	var size uintptr
	_, _, _ = procInitializeProcThreadAttrList.Call(0, 1, 0, uintptr(unsafe.Pointer(&size)))
	list := make([]byte, size)
	if r, _, _ := procInitializeProcThreadAttrList.Call(
		uintptr(unsafe.Pointer(&list[0])), 1, 0, uintptr(unsafe.Pointer(&size))); r == 0 {
		procClosePseudoConsole.Call(uintptr(hpc))
		return nil, fmt.Errorf("AttributeList: %w", errNoPTY)
	}
	// The value is the handle itself: this is the line that made the child die.
	if r, _, _ := procUpdateProcThreadAttribute.Call(
		uintptr(unsafe.Pointer(&list[0])), 0, procThreadAttributePseudoConsole,
		uintptr(hpc), unsafe.Sizeof(hpc), 0, 0); r == 0 {
		procClosePseudoConsole.Call(uintptr(hpc))
		return nil, fmt.Errorf("PseudoConsole-Attribut: %w", errNoPTY)
	}

	si := startInfoEx{}
	si.si.Cb = uint32(unsafe.Sizeof(si))
	si.attr = unsafe.Pointer(&list[0])
	// No inherited standard handles: the console gives the child its own.
	// Without this, cmd.exe read the caller's closed input right away.
	si.si.Flags = startfUseStdHandles
	si.si.StdInput = ^syscall.Handle(0)
	si.si.StdOutput = ^syscall.Handle(0)
	si.si.StdErr = ^syscall.Handle(0)

	// /D keeps AutoRun out, /Q turns echo of commands off.
	cmdLine, _ := syscall.UTF16FromString(shellExe + " /D /Q /K")
	var dirPtr *uint16
	if dir != "" {
		if d, err := syscall.UTF16FromString(dir); err == nil {
			dirPtr = &d[0]
		}
	}
	var pi syscall.ProcessInformation
	ok, _, callErr := procCreateProcessW.Call(
		0, uintptr(unsafe.Pointer(&cmdLine[0])), 0, 0, 0,
		extendedStartupInfoPresent, 0,
		uintptr(unsafe.Pointer(dirPtr)),
		uintptr(unsafe.Pointer(&si)), uintptr(unsafe.Pointer(&pi)))
	if ok == 0 {
		procClosePseudoConsole.Call(uintptr(hpc))
		syscall.CloseHandle(inW)
		syscall.CloseHandle(outR)
		return nil, fmt.Errorf("CreateProcessW: %w", callErr)
	}

	s := &winSession{
		proc:   pi,
		hpc:    hpc,
		in:     inW,
		out:    outR,
		screen: newTermScreen(rows, cols),
		dir:    dir,
		rows:   rows,
		cols:   cols,
	}
	winDebug("start: pid=%d dir=%q", pi.ProcessId, dir)
	go s.pump()
	// Wait for the console to be awake before the first command goes in.
	wake := time.Now().Add(3 * time.Second)
	for time.Now().Before(wake) {
		s.mu.Lock()
		got := len(s.raw) > 0
		s.mu.Unlock()
		if got {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	// Two things go in before the first command, without a marker: the shell
	// variable the marker line is built from (so the echo of the typed line does
	// not carry the marker text), and a prompt of one space (cmd keeps its
	// default prompt when PROMPT is empty; the space is trimmed away).
	s.Keys([]byte("set STM=" + shellMarkerPrefix + "\r"))
	s.Keys([]byte("prompt $S\r"))
	time.Sleep(300 * time.Millisecond)
	if res, err := s.Run(context.Background(), "cd"); err == nil && strings.TrimSpace(res.Dir) != "" {
		s.mu.Lock()
		s.dir = strings.TrimSpace(res.Dir)
		s.mu.Unlock()
	}
	return s, nil
}

// pump reads what the console writes.
func (s *winSession) pump() {
	for {
		chunk := make([]byte, 32*1024)
		// syscall.Read and not os.File: Go's poller fails on this handle with
		// "invalid argument" after the first chunk.
		n, err := syscall.Read(s.out, chunk)
		if n > 0 {
			s.mu.Lock()
			s.raw = append(s.raw, chunk[:n]...)
			s.feedScreen(chunk[:n])
			if len(s.raw) > 1<<20 {
				s.raw = s.raw[len(s.raw)-(1<<19):]
			}
			s.mu.Unlock()
		}
		if err != nil {
			winDebug("pump ende: %v nach %d bytes", err, len(s.raw))
			s.mu.Lock()
			s.dead = true
			s.mu.Unlock()
			return
		}
	}
}

// feedScreen draws the program's output, without the marker lines: those are
// for st, not for the screen.
func (s *winSession) feedScreen(b []byte) {
	s.carry = append(s.carry, b...)
	for {
		i := bytes.IndexByte(s.carry, '\n')
		if i < 0 {
			return
		}
		line := s.carry[:i+1]
		s.carry = append([]byte(nil), s.carry[i+1:]...)
		if bytes.Contains(line, []byte(shellMarkerPrefix)) {
			if id := markerID(line); id != "" && id == s.pending {
				s.busy, s.pending = false, ""
			}
			continue
		}
		s.screen.Feed(line)
	}
}

// Run sends one command line and collects the answer up to the marker.
func (s *winSession) Run(ctx context.Context, line string) (shellResult, error) {
	s.mu.Lock()
	busy, dead := s.busy, s.dead
	s.mu.Unlock()
	if dead {
		return shellResult{}, errNoShell
	}
	line = strings.TrimSpace(line)
	if line == "" {
		return shellResult{Dir: s.Dir()}, nil
	}
	if busy {
		// A program owns the line: this goes to the program, as typed.
		s.Keys([]byte(line + "\r"))
		time.Sleep(700 * time.Millisecond)
		return s.snapshot(), nil
	}

	marker := fmt.Sprintf("%s%d_%d__", shellMarkerPrefix, os.Getpid(), winSeq.Add(1))
	s.mu.Lock()
	s.raw = nil
	s.mu.Unlock()
	// %STM%, %ERRORLEVEL% and %CD% are expanded when cmd.exe reads the line, so
	// they belong to the command before it. The status comes first: a folder
	// like C:\Windows carries a colon of its own.
	id := strings.TrimPrefix(marker, shellMarkerPrefix)
	s.Keys([]byte(line + "\r"))
	s.Keys([]byte("echo %STM%" + id + ":%ERRORLEVEL%:%CD%\r"))

	deadline := time.Now().Add(shellTimeout)
	settle := time.Now().Add(shellSettle)
	for {
		if res, ok := s.take(marker, line); ok {
			s.mu.Lock()
			s.busy = false
			s.mu.Unlock()
			return res, nil
		}
		if err := ctx.Err(); err != nil {
			s.Close()
			return shellResult{}, err
		}
		if time.Now().After(deadline) {
			s.Close()
			return shellResult{}, fmt.Errorf("der Befehl lief länger als %s, die Shell wurde beendet", shellTimeout)
		}
		if time.Now().After(settle) {
			s.mu.Lock()
			s.busy, s.pending = true, marker
			s.mu.Unlock()
			return s.snapshot(), nil
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// take cuts the answer out of the stream once the marker has arrived.
func (s *winSession) take(marker, line string) (shellResult, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := []byte(marker + ":")
	at := bytes.Index(s.raw, key)
	if at < 0 {
		return shellResult{}, false
	}
	rest := s.raw[at+len(key):]
	end := bytes.IndexByte(rest, '\n')
	meta := string(rest)
	if end >= 0 {
		meta = string(rest[:end])
	}
	// A console sets the window title from the command line, and that title
	// carries the marker text and a colon of its own; strip it before parsing.
	parts := strings.SplitN(strings.TrimSpace(stripANSI(stripCR(meta))), ":", 2)
	res := shellResult{}
	if len(parts) == 2 {
		res.Status, _ = strconv.Atoi(strings.TrimSpace(parts[0]))
		res.Dir = strings.TrimSpace(parts[1])
	}
	if res.Dir != "" {
		s.dir = res.Dir
	}
	text := string(s.raw[:at])
	cut := len(s.raw)
	if end >= 0 {
		cut = at + len(key) + end + 1
	}
	s.raw = append([]byte(nil), s.raw[cut:]...)
	// A console repositions the cursor on almost every byte, so the rule of the
	// Linux path (any cursor move means a picture) would turn every command into
	// the whole screen. What really means "this is a program's screen" is the
	// alternative screen buffer, and that is what vim, less and top use.
	if takesAltScreen(text) {
		res.Output = strings.Join(s.screen.Rows(), "\n")
	} else {
		res.Output = stripEcho(text, line)
	}
	return res, true
}

// takesAltScreen says the program switched to the alternative screen buffer.
func takesAltScreen(text string) bool {
	for _, seq := range []string{"\x1b[?1049h", "\x1b[?1047h", "\x1b[?47h"} {
		if strings.Contains(text, seq) {
			return true
		}
	}
	return false
}

// stripEcho removes the copy of the command the console echoed back, and the
// marker line as it was typed.
func stripEcho(text, line string) string {
	out := make([]string, 0, 16)
	want := strings.TrimSpace(line)
	for _, row := range strings.Split(stripCR(text), "\n") {
		// The console wraps lines in cursor moves; the text is compared without
		// them, so the echoed command matches the command.
		clean := stripANSI(row)
		// The console does not always put the marker on a line of its own: it
		// moves the cursor and writes it right after the last output. Cut the
		// marker away instead of dropping the line, or the answer is lost with
		// it.
		for _, cut := range []string{"echo %STM%", shellMarkerPrefix, "%STM%"} {
			if at := strings.Index(clean, cut); at >= 0 {
				clean = clean[:at]
			}
		}
		trimmed := strings.TrimSpace(clean)
		if trimmed == "" || trimmed == want {
			continue
		}
		out = append(out, strings.TrimRight(clean, " \t"))
	}
	return strings.TrimRight(strings.Join(out, "\n"), "\r\n")
}

func (s *winSession) snapshot() shellResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	return shellResult{
		Output:  strings.Join(s.screen.Rows(), "\n"),
		Dir:     s.dir,
		Running: s.busy,
	}
}

// Keys sends key presses to the program that owns the console.
func (s *winSession) Keys(b []byte) {
	s.mu.Lock()
	f := s.in
	s.mu.Unlock()
	if f != 0 {
		_, _ = syscall.Write(f, b)
	}
}

func (s *winSession) Screen() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.Join(s.screen.Rows(), "\n")
}

func (s *winSession) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.busy
}

// JobControl is false here: cmd.exe has no job control of this kind, and
// stopping a program with Ctrl-Z would stop the console with it.
func (s *winSession) JobControl() bool { return false }

func (s *winSession) Dir() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.dir
}

func (s *winSession) Pid() int { return int(s.proc.ProcessId) }

func (s *winSession) Resize(rows, cols int) {
	s.mu.Lock()
	s.rows, s.cols = rows, cols
	s.screen = newTermScreen(rows, cols)
	hpc := s.hpc
	s.mu.Unlock()
	procResizePseudoConsole.Call(uintptr(hpc), uintptr(packCoord(cols, rows)))
}

// Close ends the console and the process.
func (s *winSession) Close() {
	s.mu.Lock()
	hpc, in, out := s.hpc, s.in, s.out
	proc := s.proc
	dead := s.dead
	s.dead = true
	s.hpc, s.in, s.out = 0, 0, 0
	s.mu.Unlock()
	if dead {
		return
	}
	if hpc != 0 {
		procClosePseudoConsole.Call(uintptr(hpc))
	}
	if in != 0 {
		syscall.CloseHandle(in)
	}
	if out != 0 {
		syscall.CloseHandle(out)
	}
	if proc.Process != 0 {
		// The console is gone; a child that still runs is terminated.
		_, _ = syscall.WaitForSingleObject(proc.Process, 2000)
		var code uint32
		_ = syscall.GetExitCodeProcess(proc.Process, &code)
		if code == winStillActive {
			_ = syscall.TerminateProcess(proc.Process, 1)
			_, _ = syscall.WaitForSingleObject(proc.Process, 1000)
		}
		_ = syscall.CloseHandle(proc.Process)
	}
	if proc.Thread != 0 {
		_ = syscall.CloseHandle(proc.Thread)
	}
}

// wrapCommand is the line as cmd.exe gets it: a carriage return as Enter.
func wrapCommand(line string) string { return strings.TrimSpace(line) + "\r\n" }

func setWindow(f *os.File, rows, cols int) {}

// signalGroup has no equivalent here: Windows has no job control of this kind,
// so a stopped program cannot be taken back with :fg.
func signalGroup(pid int, stop bool) error {
	return fmt.Errorf("Anhalten gibt es unter Windows noch nicht (suntoad-59k)")
}
