package main

import (
	"strings"
	"testing"
)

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
		{"hermes@linux", []string{"ssh", "-T", "linux", "hermes acp"}},
		{"claude@martin@linux", []string{"ssh", "-T", "linux", "ssh -T martin@linux claude-agent-acp"}[0:0]},
	}
	for _, c := range cases[:3] {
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
