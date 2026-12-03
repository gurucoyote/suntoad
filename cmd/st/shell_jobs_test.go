package main

// The shell buffer must not assume that the shell behind it can do job control.
// A shell from another toolkit answers "set: invalid option: -m", and then
// Ctrl-Z would stop the shell along with the program. st asks at start and
// refuses the job keys when the answer is no.

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// plainShell is a shellTerm that cannot stop anything: it records what st sends
// and answers nothing.
type plainShell struct {
	wrote  [][]byte
	runs   []string
	noJobs bool
}

func (s *plainShell) Run(ctx context.Context, line string) (shellResult, error) {
	s.runs = append(s.runs, line)
	return shellResult{}, nil
}
func (s *plainShell) Keys(b []byte)         { s.wrote = append(s.wrote, b) }
func (s *plainShell) Screen() string        { return "" }
func (s *plainShell) Running() bool         { return true }
func (s *plainShell) JobControl() bool      { return !s.noJobs }
func (s *plainShell) Dir() string           { return "" }
func (s *plainShell) Pid() int              { return 0 }
func (s *plainShell) Resize(rows, cols int) {}
func (s *plainShell) Close()                {}

func TestJobControlAnswer(t *testing.T) {
	cases := []struct {
		out  string
		err  error
		want bool
	}{
		{"__ST_JOBCTL__=0", nil, true},
		{"\n__ST_JOBCTL__=0\n", nil, true},
		{"__ST_JOBCTL__=2", nil, false},
		{"set: invalid option: -m\n__ST_JOBCTL__=2", nil, false},
		{"", errors.New("die Shell ist beendet worden"), false},
		{"__ST_JOBCTL__=0", errors.New("kaputt"), false},
	}
	for _, c := range cases {
		if got := jobControlFromAnswer(c.out, c.err); got != c.want {
			t.Errorf("jobControlFromAnswer(%q, %v) = %v, want %v", c.out, c.err, got, c.want)
		}
	}
}

func shellBufferWith(term shellTerm) (*app, *buffer) {
	b := &buffer{page: shellWelcome("/tmp"), name: "shell", way: "shell", dir: "/tmp", term: term}
	b.shell = b.page.Lines
	return &app{bufs: []*buffer{b}}, b
}

// TestCtrlZWithoutJobControlSendsNothing: the key is answered, not forwarded.
func TestCtrlZWithoutJobControlSendsNothing(t *testing.T) {
	sh := &plainShell{noJobs: true}
	a, b := shellBufferWith(sh)
	b.liveCmd = "less cmd/st/shell.go"

	a.suspendShell(b)

	if len(sh.wrote) != 0 {
		t.Fatalf("st sent %q to a shell that has no job control", sh.wrote)
	}
	if a.msg != noJobControlMsg {
		t.Fatalf("message %q, want %q", a.msg, noJobControlMsg)
	}
}

// TestJobsWithoutJobControlRunsNothing: "jobs" is not handed to a shell that
// does not know it, and the reader is told why.
func TestJobsWithoutJobControlRunsNothing(t *testing.T) {
	sh := &plainShell{noJobs: true}
	a, b := shellBufferWith(sh)

	a.shellJobs(context.Background())

	if len(sh.runs) != 0 {
		t.Fatalf("st ran %q in a shell without job control", sh.runs)
	}
	if !strings.Contains(shellText(b.page), "keine Jobs") {
		t.Fatalf("the transcript does not say why: %q", shellText(b.page))
	}
	if a.msg != noJobControlMsg {
		t.Fatalf("message %q, want %q", a.msg, noJobControlMsg)
	}
}

// TestFgWithoutJobControlSaysSo: :fg must not type "fg" into the shell.
func TestFgWithoutJobControlSaysSo(t *testing.T) {
	sh := &plainShell{noJobs: true}
	a, b := shellBufferWith(sh)
	b.liveCmd = "less x"

	a.resumeShell(context.Background(), b, 0)

	if len(sh.runs) != 0 {
		t.Fatalf("st ran %q in a shell without job control", sh.runs)
	}
	if a.msg != noJobControlMsg {
		t.Fatalf("message %q, want %q", a.msg, noJobControlMsg)
	}
}

// TestCtrlZWithJobControlStillStops: the guard must not take the working case
// away. The shell gets the Ctrl-Z byte, as before.
func TestCtrlZWithJobControlStillStops(t *testing.T) {
	sh := &plainShell{}
	a, b := shellBufferWith(sh)
	b.liveCmd = "less x"

	a.suspendShell(b)

	if len(sh.wrote) != 1 || len(sh.wrote[0]) != 1 || sh.wrote[0][0] != 0x1a {
		t.Fatalf("sent %q, want one Ctrl-Z byte", sh.wrote)
	}
}
