package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestShellSessionKeepsState: what one command sets - a variable, a folder - is
// still there for the next one (suntoad-shell).
func TestShellSessionKeepsState(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "unter")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	s, err := startShell(dir, 24, 80)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()

	if _, err := s.Run(ctx, "MERKE=neu"); err != nil {
		t.Fatal(err)
	}
	res, err := s.Run(ctx, "echo $MERKE")
	if err != nil {
		t.Fatal(err)
	}
	if res.Output != "neu" {
		t.Fatalf("Ausgabe %q, want neu", res.Output)
	}

	if _, err := s.Run(ctx, "cd unter"); err != nil {
		t.Fatal(err)
	}
	res, err = s.Run(ctx, "pwd")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(res.Output) != sub {
		t.Fatalf("pwd %q, want %q", res.Output, sub)
	}
	if res.Dir != sub {
		t.Fatalf("der Sitzungsordner ist %q", res.Dir)
	}
}

// TestShellSessionReportsStatusAndErrors: the exit status comes back, and a
// failing command still shows what the program said.
func TestShellSessionReportsStatusAndErrors(t *testing.T) {
	s, err := startShell(t.TempDir(), 24, 80)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	res, err := s.Run(context.Background(), "ls /gibt/es/nicht")
	if err != nil {
		t.Fatal(err)
	}
	if res.Status == 0 {
		t.Fatal("Rückgabewert 0 für einen Fehler")
	}
	if !strings.Contains(strings.ToLower(res.Output), "no such file") {
		t.Fatalf("Ausgabe %q", res.Output)
	}
}

// TestShellSessionEmptyOutput: a command that says nothing yields no text, and
// the caller says so instead of showing an empty page.
func TestShellSessionEmptyOutput(t *testing.T) {
	s, err := startShell(t.TempDir(), 24, 80)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	res, err := s.Run(context.Background(), "true")
	if err != nil {
		t.Fatal(err)
	}
	if res.Output != "" {
		t.Fatalf("Ausgabe %q", res.Output)
	}
	if got := shellLines(res.Output); len(got) != 1 || got[0].Text != "(keine Ausgabe)" {
		t.Fatalf("Zeilen %+v", got)
	}
}

// TestShellSessionGivesARealTerminal: a program that asks the terminal which
// device it is finds a PTY, which is what less, git and ssh need.
func TestShellSessionGivesARealTerminal(t *testing.T) {
	s, err := startShell(t.TempDir(), 24, 80)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	res, err := s.Run(context.Background(), "tty")
	if err != nil {
		t.Fatal(err)
	}
	// "tty" answers /dev/tty because that is what each command leans on; either
	// name proves a terminal is there.
	if !strings.Contains(res.Output, "/dev/pts/") && !strings.Contains(res.Output, "/dev/tty") {
		t.Fatalf("tty sagt %q", res.Output)
	}
}

// TestShellSaysWhetherItHasJobControl: st asks the shell instead of assuming.
// Every real /bin/sh here (dash, bash, busybox ash) knows "set -m"; a shell that
// only claims to be one answers with an error, and then the answer must be no.
func TestShellSaysWhetherItHasJobControl(t *testing.T) {
	s, err := startShell(t.TempDir(), 24, 80)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if !s.JobControl() {
		t.Fatalf("the real /bin/sh reported no job control")
	}
}
