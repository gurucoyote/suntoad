package main

import (
	"strings"
	"testing"
)

// TestNoConsoleSaysWhatToDo: the message names the missing console and the way
// out; a silent wait is what suntoad-0qg was about.
func TestNoConsoleSaysWhatToDo(t *testing.T) {
	err := errNoConsole("Eingabe")
	if err == nil {
		t.Fatal("no error")
	}
	msg := err.Error()
	for _, want := range []string{"Konsolenfenster", "Eingabe", "cmd.exe", "Windows Terminal"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("the message %q lacks %q", msg, want)
		}
	}
	if !strings.HasPrefix(msg, "braucht ein Konsolenfenster") {
		t.Fatalf("the message is %q", msg)
	}
}
