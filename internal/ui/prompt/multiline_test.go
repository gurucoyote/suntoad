package prompt

import (
	"testing"

	"github.com/gurucoyote/suntoad/internal/ui/input"
)

// TestMultiEnterMakesALineAndCtrlDSends: in the multi-line prompt Enter is a
// newline and Ctrl+D sends. Ctrl+D is the reliable key - Ctrl+Enter needs a
// terminal that reports modifiers.
func TestMultiEnterMakesALineAndCtrlDSends(t *testing.T) {
	var s State
	s.Start(PromptCommand, ":", nil)
	s.Multi = true

	for _, r := range "erste Zeile" {
		s.HandleEvent(input.Event{Key: input.KeyRune, Rune: r})
	}
	if res := s.HandleEvent(input.Event{Key: input.KeyEnter}); res.Accepted {
		t.Fatal("Enter sent the line instead of starting a new one")
	}
	for _, r := range "zweite" {
		s.HandleEvent(input.Event{Key: input.KeyRune, Rune: r})
	}
	if got := string(s.Buf); got != "erste Zeile\nzweite" {
		t.Fatalf("buffer = %q", got)
	}

	res := s.HandleEvent(input.Event{Key: input.KeyRune, Rune: 'd', Mod: input.ModCtrl})
	if !res.Accepted || res.Value != "erste Zeile\nzweite" {
		t.Fatalf("Ctrl+D gave %+v", res)
	}
}

// TestMultiCtrlEnterAlsoSends: where the terminal reports the modifier, Enter
// with Ctrl sends as well.
func TestMultiCtrlEnterAlsoSends(t *testing.T) {
	var s State
	s.Start(PromptCommand, ":", nil)
	s.Multi = true
	for _, r := range "abc" {
		s.HandleEvent(input.Event{Key: input.KeyRune, Rune: r})
	}
	res := s.HandleEvent(input.Event{Key: input.KeyEnter, Mod: input.ModCtrl})
	if !res.Accepted {
		t.Fatal("Ctrl+Enter did not send")
	}
}

// TestSingleLineEnterStillSends: the search prompt keeps the old behaviour.
func TestSingleLineEnterStillSends(t *testing.T) {
	var s State
	s.Start(PromptSearchForward, "/", nil)
	for _, r := range "Absatz" {
		s.HandleEvent(input.Event{Key: input.KeyRune, Rune: r})
	}
	res := s.HandleEvent(input.Event{Key: input.KeyEnter})
	if !res.Accepted || res.Value != "Absatz" {
		t.Fatalf("Enter in a single-line prompt gave %+v", res)
	}
}

// TestMultiLayoutWrapsAndPlacesTheCursor: two lines at a narrow width stay two
// display lines, and the cursor follows the buffer.
func TestMultiLayoutWrapsAndPlacesTheCursor(t *testing.T) {
	var s State
	s.Start(PromptCommand, ":", nil)
	s.Multi = true
	s.Buf = []rune("eins\nzwei")
	s.Cursor = len(s.Buf)

	lines, crow, ccol := s.multiLayout(20)
	if len(lines) != 2 {
		t.Fatalf("lines = %v", lines)
	}
	if lines[0] != ": eins" {
		t.Errorf("first line = %q", lines[0])
	}
	if crow != 1 || ccol != 6 {
		t.Errorf("cursor at %d/%d, want 1/6", crow, ccol)
	}
}
