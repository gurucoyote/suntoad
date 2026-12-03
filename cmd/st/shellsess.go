package main

// shellSession is one shell that stays open while the buffer lives: commands go
// in one after the other, so what a command changes - the folder, variables,
// the exported environment - is still there for the next one (suntoad-shell).
//
// It runs on a PTY, so a program that asks the terminal something finds one:
// less, git, an ssh prompt. Output that stays plain text is shown as text and
// keeps its scrollback; output carrying control sequences is drawn on a screen
// (cmd/st/term.go), because the picture is what the program means (suntoad-z3s).
//
// After every command a marker line comes back with the folder and the exit
// status, so st knows where the shell stands without asking twice. A program
// that does not return within a moment (vim, less) owns the line from then on:
// further input goes to the program, and the page shows the screen.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// shellTimeout is how long one command may run before the shell is given up: a
// command waiting for input must not hold the browser for ever.
const shellTimeout = 120 * time.Second

// shellSettle is how long Run waits for the marker before it decides the
// program is still running and shows the screen instead.
const shellSettle = 900 * time.Millisecond

var shellSeq atomic.Int64

// errNoPTY says this platform has no terminal for the shell buffer.
var errNoPTY = errors.New("der Shell-Puffer braucht ein Terminal (PTY); auf dieser Plattform ist es noch nicht gebaut (suntoad-z3s)")

var errNoShell = errors.New("die Shell ist beendet worden")

// shellMarkerPrefix marks the line the shell sends when a command is done.
const shellMarkerPrefix = "__ST_ENDE_"

type shellSession struct {
	mu      sync.Mutex
	cmd     *exec.Cmd
	master  *os.File
	in      *os.File
	raw     []byte
	carry   []byte
	screen  *termScreen
	dir     string
	dead    bool
	busy    bool
	pending string
	rows    int
	cols    int
}

// shellResult is what one command line produced.
type shellResult struct {
	Output string
	Dir    string
	Status int
	// Running says the program did not come back: Output is the screen.
	Running bool
}

// startShell opens a shell on a PTY in dir.
func startShell(dir string, rows, cols int) (*shellSession, error) {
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
	// Job control: a stopped program goes into the background of this shell
	// instead of stopping it, so :jobs and :fg have something to work with.
	_, _ = s.Run(context.Background(), "set -m 2>/dev/null || true")
	if res, err := s.Run(context.Background(), "pwd"); err == nil && res.Dir != "" {
		s.mu.Lock()
		s.dir = res.Dir
		s.mu.Unlock()
	}
	return s, nil
}

// pump reads what the shell and its programs write and keeps both the raw bytes
// and the screen up to date.
func (s *shellSession) pump() {
	for {
		chunk := make([]byte, 32*1024)
		n, err := s.master.Read(chunk)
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
			s.mu.Lock()
			s.dead = true
			s.mu.Unlock()
			return
		}
	}
}

// feedScreen draws what the program said, without the marker lines: those are
// for st, not for the screen.
func (s *shellSession) feedScreen(b []byte) {
	s.carry = append(s.carry, b...)
	for {
		i := bytes.IndexByte(s.carry, '\n')
		if i < 0 {
			return
		}
		line := s.carry[:i+1]
		s.carry = append([]byte(nil), s.carry[i+1:]...)
		if bytes.Contains(line, []byte("Stopped")) || bytes.Contains(line, []byte("Suspended")) {
			// The program went into the background: the line is the shell's again.
			s.busy, s.pending = false, ""
		}
		if bytes.Contains(line, []byte(shellMarkerPrefix)) {
			// The command that owned the line is done: the line is free again.
			if id := markerID(line); id != "" && id == s.pending {
				s.busy, s.pending = false, ""
			}
			continue
		}
		s.screen.Feed(line)
	}
}

// markerScript is the end of every command: the folder and the exit status.
func markerScript(marker string) string {
	return "\nprintf '\\n%s:%s:%d\\n' '" + marker + "' \"$PWD\" \"$?\"\n"
}

// Run sends one command line and collects its output.
func (s *shellSession) Run(ctx context.Context, line string) (shellResult, error) {
	s.mu.Lock()
	busy, dead := s.busy, s.dead
	s.mu.Unlock()
	if dead {
		return shellResult{}, errors.New("die Shell ist beendet worden")
	}
	if busy && strings.TrimSpace(line) != "" {
		// A program owns the line: this goes to the program, as typed. A single
		// character goes alone, because that is how less and vim are left ("q"),
		// and anything longer is a line, so it ends with Enter (":wq").
		if len([]rune(line)) == 1 {
			s.write(line)
		} else {
			s.write(line + "\r")
		}
		time.Sleep(600 * time.Millisecond)
		res := s.snapshot()
		if !s.Running() {
			// The program is gone: the line belongs to the shell again, and the
			// page shows the screen it left behind.
			res.Running = false
		}
		return res, nil
	}

	marker := fmt.Sprintf("%s%d_%d__", shellMarkerPrefix, os.Getpid(), shellSeq.Add(1))
	// Start from an empty stream: whatever a program said between two commands
	// belongs to the command before, and a half-seen marker must not show up as
	// text.
	s.mu.Lock()
	s.raw = nil
	s.mu.Unlock()
	const from = 0
	s.command(s.script(line) + markerScript(marker))

	deadline := time.Now().Add(shellTimeout)
	settle := time.Now().Add(shellSettle)
	for {
		if res, ok := s.take(marker, from); ok {
			s.mu.Lock()
			s.busy = false
			s.mu.Unlock()
			return res, nil
		}
		if err := ctx.Err(); err != nil {
			s.kill()
			return shellResult{}, err
		}
		if time.Now().After(deadline) {
			s.kill()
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

// script is the line as the shell gets it. A builtin of the shell ("fg", "jobs")
// must not run in a subshell: it has to be the shell itself that takes a job
// back, so builtins go in plain (suntoad-z3s).
func (s *shellSession) script(line string) string {
	line = strings.TrimSpace(line)
	if builtinLine(line) {
		return line + "\n"
	}
	return "{ " + line + "\n}" + devTTYRedirect + "\n"
}

// builtinLine says the line has to be run by the shell itself.
func builtinLine(line string) bool {
	first := line
	if i := strings.IndexAny(first, " \t;|&"); i >= 0 {
		first = first[:i]
	}
	switch first {
	case "fg", "bg", "jobs", "set", "cd", "export", "unset", "alias", "wait":
		return true
	}
	return false
}

// take cuts the answer out of the raw stream if the marker has arrived.
func (s *shellSession) take(marker string, from int) (shellResult, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if from > len(s.raw) {
		from = 0
	}
	body := s.raw[from:]
	key := []byte(marker + ":")
	at := bytes.Index(body, key)
	if at < 0 {
		return shellResult{}, false
	}
	rest := body[at+len(key):]
	end := bytes.IndexByte(rest, '\n')
	var meta string
	if end < 0 {
		meta = string(rest)
	} else {
		meta = string(rest[:end])
	}
	parts := strings.SplitN(strings.TrimSpace(meta), ":", 2)
	res := shellResult{}
	if len(parts) == 2 {
		res.Dir = parts[0]
		res.Status, _ = strconv.Atoi(parts[1])
	}
	if res.Dir != "" {
		s.dir = res.Dir
	}
	text := string(body[:at])
	logDbg("TAKE marker=%s from=%d len=%d at=%d end=%d text=%q", marker, from, len(s.raw), at, end, text)
	if end >= 0 {
		cut := from + at + len(key) + end + 1
		if cut <= len(s.raw) {
			rest := append([]byte(nil), s.raw[cut:]...)
			s.raw = append(s.raw[:from:from], rest...)
		}
	}
	res.Output = strings.TrimRight(stripCR(text), "\n")
	if drawsScreen(text) {
		// The program drew a screen: that picture is the answer, not the bytes.
		res.Output = strings.Join(s.screen.Rows(), "\n")
	} else {
		res.Output = stripANSI(res.Output)
	}
	return res, true
}

func logDbg(format string, args ...any) {
	f, err := os.OpenFile("/tmp/dbg-shell.log", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, format+"\n", args...)
}

// snapshot answers a running program with the screen as it stands.
func (s *shellSession) snapshot() shellResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	return shellResult{
		Output:  strings.Join(s.screen.Rows(), "\n"),
		Dir:     s.dir,
		Running: true,
	}
}

// markerID cuts the identifier out of a marker line.
func markerID(line []byte) string {
	at := bytes.Index(line, []byte(shellMarkerPrefix))
	if at < 0 {
		return ""
	}
	rest := line[at:]
	end := bytes.IndexByte(rest, ':')
	if end < 0 {
		return ""
	}
	return string(bytes.TrimSpace(rest[:end]))
}

// drawsScreen says the program took the screen over - cleared it, put the
// cursor somewhere - as vim and less do. Colours alone do not count.
func drawsScreen(text string) bool {
	for _, seq := range []string{"\x1b[2J", "\x1b[H", "\x1b[?1049", "\x1b[?47", "\x1b[1;1H", "\x1b[K", "\x1b[1K", "\x1b[2K"} {
		if strings.Contains(text, seq) {
			return true
		}
	}
	return false
}

// stripANSI takes the escape sequences out and keeps the text: a screenreader
// has nothing from colours, but everything from the lines (suntoad-z3s).
func stripANSI(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != 0x1b {
			b.WriteByte(s[i])
			continue
		}
		if i+1 >= len(s) {
			break
		}
		switch s[i+1] {
		case '[':
			j := i + 2
			for j < len(s) && !(s[j] >= 0x40 && s[j] <= 0x7e) {
				j++
			}
			i = j
		case ']':
			j := i + 2
			for j < len(s) {
				if s[j] == 0x07 {
					break
				}
				j++
			}
			i = j
		default:
			i++
		}
	}
	return b.String()
}

// stripCR turns carriage returns into line ends, as a terminal shows them.
func stripCR(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "")
}

// command hands a line to the shell on its own input, so the terminal stays
// free for the program that is started.
func (s *shellSession) command(text string) {
	s.mu.Lock()
	f := s.in
	s.mu.Unlock()
	if f != nil {
		_, _ = io.WriteString(f, text)
	}
}

// write sends keys to the terminal: that is what a running program reads.
func (s *shellSession) write(text string) {
	s.mu.Lock()
	m := s.master
	s.mu.Unlock()
	if m != nil {
		_, _ = io.WriteString(m, text)
	}
}

// Pid is the shell's process group: a session leader with its own group, so a
// signal to -Pid reaches the program it started.
func (s *shellSession) Pid() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cmd == nil || s.cmd.Process == nil {
		return 0
	}
	return s.cmd.Process.Pid
}

// Keys sends key presses to the program that owns the terminal.
func (s *shellSession) Keys(b []byte) {
	s.write(string(b))
}

// Screen is the picture as it stands now.
func (s *shellSession) Screen() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.Join(s.screen.Rows(), "\n")
}

// Running says a program owns the line right now.
func (s *shellSession) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.busy
}

// Dir is the folder the shell stands in now.
func (s *shellSession) Dir() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.dir
}

// Resize follows the window.
func (s *shellSession) Resize(rows, cols int) {
	s.mu.Lock()
	s.rows, s.cols = rows, cols
	s.screen = newTermScreen(rows, cols)
	m := s.master
	s.mu.Unlock()
	if m != nil {
		setWindow(m, rows, cols)
	}
}

// kill ends the shell; a later command starts a fresh one.
func (s *shellSession) kill() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dead = true
	if s.cmd != nil && s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
	}
}

// Close ends the shell, quietly.
func (s *shellSession) Close() {
	s.kill()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cmd != nil && s.cmd.Process != nil {
		_, _ = s.cmd.Process.Wait()
	}
	if s.master != nil {
		s.master.Close()
	}
	if s.in != nil {
		s.in.Close()
	}
}
