package main

// shellSession is one shell that stays open while the buffer lives: commands
// go in one after the other, so what a command changes - the folder, variables,
// exported environment - is still there for the next one (suntoad-shell).
//
// There is no PTY. Line by line goes into /bin/sh, and after every command a
// marker line comes back with the folder and the exit status, so st knows where
// the shell stands without asking twice.

import (
	"bufio"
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

// shellTimeout is how long one command may run before the shell is given up:
// a command waiting for input must not block the browser for ever.
const shellTimeout = 120 * time.Second

var shellSeq atomic.Int64

type shellSession struct {
	mu   sync.Mutex
	cmd  *exec.Cmd
	in   io.WriteCloser
	out  *bufio.Reader
	dir  string
	dead bool
}

// shellResult is what one command line produced.
type shellResult struct {
	Output string
	Dir    string
	Status int
}

// startShell opens a shell in dir.
func startShell(dir string) (*shellSession, error) {
	c := exec.Command("/bin/sh")
	if dir != "" {
		c.Dir = dir
	}
	c.Env = append(os.Environ(), "PAGER=cat", "GIT_PAGER=cat", "TERM=dumb")
	in, err := c.StdinPipe()
	if err != nil {
		return nil, err
	}
	outPipe, err := c.StdoutPipe()
	if err != nil {
		return nil, err
	}
	c.Stderr = c.Stdout
	if err := c.Start(); err != nil {
		return nil, err
	}
	s := &shellSession{cmd: c, in: in, out: bufio.NewReaderSize(outPipe, 64*1024), dir: dir}
	// Where the shell stands now, in case dir was empty.
	if res, err := s.Run(context.Background(), "pwd"); err == nil {
		s.dir = res.Dir
	}
	return s, nil
}

// Run sends one command line and collects its output up to the marker.
func (s *shellSession) Run(ctx context.Context, line string) (shellResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dead || s.cmd == nil {
		return shellResult{}, errors.New("die Shell ist beendet worden")
	}
	marker := fmt.Sprintf("__ST_ENDE_%d_%d__", os.Getpid(), shellSeq.Add(1))
	script := "{ " + line + "\n} 2>&1\nprintf '\\n%s:%s:%d\\n' '" + marker + "' \"$PWD\" \"$?\"\n"
	if _, err := io.WriteString(s.in, script); err != nil {
		s.dead = true
		return shellResult{}, err
	}

	type read struct {
		text string
		dir  string
		st   int
		err  error
	}
	done := make(chan read, 1)
	go func() {
		var b strings.Builder
		for {
			row, err := s.out.ReadString('\n')
			if err != nil {
				done <- read{text: b.String(), err: err}
				return
			}
			if strings.HasPrefix(row, marker+":") {
				rest := strings.TrimPrefix(row, marker+":")
				parts := strings.SplitN(strings.TrimSpace(rest), ":", 2)
				r := read{text: b.String()}
				if len(parts) == 2 {
					r.dir = parts[0]
					r.st, _ = strconv.Atoi(parts[1])
				}
				done <- r
				return
			}
			b.WriteString(row)
		}
	}()

	timer := time.NewTimer(shellTimeout)
	defer timer.Stop()
	select {
	case r := <-done:
		if r.err != nil {
			s.dead = true
			return shellResult{Output: r.text}, r.err
		}
		if r.dir != "" {
			s.dir = r.dir
		}
		return shellResult{Output: strings.TrimRight(r.text, "\n"), Dir: s.dir, Status: r.st}, nil
	case <-timer.C:
		s.kill()
		return shellResult{}, fmt.Errorf("der Befehl lief länger als %s, die Shell wurde beendet", shellTimeout)
	case <-ctx.Done():
		s.kill()
		return shellResult{}, ctx.Err()
	}
}

// Dir is the folder the shell stands in now.
func (s *shellSession) Dir() string { return s.dir }

// kill ends the shell; a later command starts a fresh one.
func (s *shellSession) kill() {
	s.dead = true
	if s.cmd != nil && s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
	}
}

// Close ends the shell, quietly.
func (s *shellSession) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cmd != nil && s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
		_, _ = s.cmd.Process.Wait()
	}
	s.dead = true
}
