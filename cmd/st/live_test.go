package main

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// TestRefusedToolsNotesNameCauseAndWayOut: when the agent refuses the tool
// list of an adopted session, the reader must not be left with a bare error.
// Three lines - what happened, why, and what to do instead - each short enough
// to be read in one go, and the way out must work for any harness, because the
// same list will carry whatever suntoad adds later (Martin, 08.12.).
func TestRefusedToolsNotesNameCauseAndWayOut(t *testing.T) {
	notes := refusedToolsNotes("hermes")
	if len(notes) != 3 {
		t.Fatalf("%d lines, want 3", len(notes))
	}
	for _, line := range notes {
		if n := utf8.RuneCountInString(line); n > 96 {
			t.Errorf("%d characters is too long: %q", n, line)
		}
	}
	if !strings.Contains(notes[0], "did not start in st") {
		t.Errorf("first line does not name the cause: %q", notes[0])
	}
	if !strings.Contains(notes[1], "only to a session it opened itself") {
		t.Errorf("second line does not say why: %q", notes[1])
	}
	if !strings.Contains(notes[2], ":live hermes") || !strings.Contains(notes[2], "history") {
		t.Errorf("third line does not offer the way out: %q", notes[2])
	}
	if got := refusedToolsNotes("claude@linux")[2]; !strings.Contains(got, ":live claude@linux") {
		t.Errorf("the way out names another harness: %q", got)
	}
}

// TestACPCommandNamesTheProgram: a harness name becomes a command, and an ssh
// destination wraps it - ACP is stdio, so ssh is only a pipe.
func TestACPCommandNamesTheProgram(t *testing.T) {
	t.Setenv("SUNTOAD_ACP_CMD", "")
	cases := []struct {
		target string
		want   []string
	}{
		{"hermes", []string{"hermes", "acp"}},
		{"claude", []string{"claude-agent-acp"}},
		{"hermes@linux", []string{"ssh", "-T", "-o", "BatchMode=yes", "linux", "bash -lc 'exec hermes acp'"}},
		{"hermes@martin@linux", []string{"ssh", "-T", "-o", "BatchMode=yes", "martin@linux", "bash -lc 'exec hermes acp'"}},
		{"claude@linux", []string{"ssh", "-T", "-o", "BatchMode=yes", "linux", "bash -lc 'exec claude-agent-acp'"}},
	}
	for _, c := range cases {
		got, err := acpCommand(c.target)
		if err != nil {
			t.Fatalf("%s: %v", c.target, err)
		}
		if strings.Join(got, " ") != strings.Join(c.want, " ") {
			t.Errorf("%s -> %v, want %v", c.target, got, c.want)
		}
	}
}

// TestACPCommandEnvWins: an unusual setup can be described without code.
func TestACPCommandEnvWins(t *testing.T) {
	t.Setenv("SUNTOAD_ACP_CMD", "ssh -T linux hermes acp")
	got, _ := acpCommand("hermes")
	if strings.Join(got, " ") != "ssh -T linux hermes acp" {
		t.Fatalf("got %v", got)
	}
}
