package prompt

import (
	"testing"

	"github.com/gurucoyote/suntoad/internal/ui/input"
)

// TestOnlyTheCommandLineIsMultiLine: after a command line the flag used to stay
// on, so search, field and shell prompts inserted a newline instead of sending -
// the screen filled with the prefix, and Enter did nothing (suntoad-u9k).
func TestOnlyTheCommandLineIsMultiLine(t *testing.T) {
	var s State
	s.Start(PromptCommand, ":", nil)
	s.Multi = true // the app turns this on for the command line
	if !s.Multi {
		t.Fatal("die Befehlszeile muss mehrzeilig sein koennen")
	}
	s.Reset()

	s.Start(PromptShell, "$ ", nil)
	if s.Multi {
		t.Fatal("Start muss die Mehrzeiligkeit zuruecksetzen, sonst haengt jeder Prompt danach")
	}
	res := s.HandleEvent(input.Event{Key: input.KeyEnter})
	if !res.Accepted || res.Value != "" {
		t.Fatalf("Enter gab %+v", res)
	}
	s.Reset()

	s.Start(PromptSearchForward, "/", nil)
	if s.Multi {
		t.Fatal("die Suchzeile ist einzeilig")
	}
	s.Buf = []rune("html")
	s.Cursor = 4
	if res := s.HandleEvent(input.Event{Key: input.KeyEnter}); !res.Accepted || res.Value != "html" {
		t.Fatalf("Enter gab %+v", res)
	}
}

// TestCtrlDSendsOnlyInTheCommandLine: the multi-line editor keeps Ctrl+D as its
// send, because Enter there starts a new line.
func TestCtrlDSendsOnlyInTheCommandLine(t *testing.T) {
	var s State
	s.Start(PromptCommand, ":", nil)
	s.Multi = true // the app turns this on for the command line
	s.Buf = []rune("ls")
	s.Cursor = 2
	if res := s.HandleEvent(input.Event{Key: input.KeyRune, Rune: 'd', Mod: input.ModCtrl}); !res.Accepted || res.Value != "ls" {
		t.Fatalf("Ctrl-D gab %+v", res)
	}
}
