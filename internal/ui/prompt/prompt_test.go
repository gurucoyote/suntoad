package prompt

import (
	"testing"

	"github.com/gurucoyote/suntoad/internal/ui/input"
)

func TestPromptHistoryNavigation(t *testing.T) {
	p := &State{}
	p.Start(PromptCommand, ":", []string{"one", "two", "three"})

	res := p.HandleEvent(input.KeyEvent(input.KeyUp))
	if res.Bell {
		t.Fatalf("unexpected bell on first history up")
	}
	if got := string(p.Buf); got != "three" {
		t.Fatalf("expected history three, got %q", got)
	}

	res = p.HandleEvent(input.KeyEvent(input.KeyUp))
	if res.Bell {
		t.Fatalf("unexpected bell on second history up")
	}
	if got := string(p.Buf); got != "two" {
		t.Fatalf("expected history two, got %q", got)
	}

	res = p.HandleEvent(input.KeyEvent(input.KeyUp))
	if res.Bell {
		t.Fatalf("unexpected bell on third history up")
	}
	if got := string(p.Buf); got != "one" {
		t.Fatalf("expected history one, got %q", got)
	}
}

func TestPromptHistoryDown(t *testing.T) {
	p := &State{}
	p.Start(PromptCommand, ":", []string{"one", "two", "three"})

	p.HandleEvent(input.KeyEvent(input.KeyUp))
	p.HandleEvent(input.KeyEvent(input.KeyUp))
	p.HandleEvent(input.KeyEvent(input.KeyUp))

	res := p.HandleEvent(input.KeyEvent(input.KeyDown))
	if res.Bell {
		t.Fatalf("unexpected bell on history down")
	}
	if got := string(p.Buf); got != "two" {
		t.Fatalf("expected history two, got %q", got)
	}

	res = p.HandleEvent(input.KeyEvent(input.KeyDown))
	if res.Bell {
		t.Fatalf("unexpected bell on history down")
	}
	if got := string(p.Buf); got != "three" {
		t.Fatalf("expected history three, got %q", got)
	}
}

// Down past the newest entry returns to what was typed before walking the
// history - not to an empty line.
func TestPromptHistoryDownRestoresScratch(t *testing.T) {
	p := &State{}
	p.Start(PromptCommand, ":", []string{"one", "two"})
	for _, r := range "hal" {
		p.HandleEvent(input.RuneEvent(r))
	}
	p.HandleEvent(input.KeyEvent(input.KeyUp))
	p.HandleEvent(input.KeyEvent(input.KeyDown))
	if got := string(p.Buf); got != "hal" {
		t.Fatalf("expected the scratch line hal, got %q", got)
	}
}

func TestPromptInsertionAndDelete(t *testing.T) {
	p := &State{}
	p.Start(PromptCommand, ":", nil)

	p.HandleEvent(input.RuneEvent('a'))
	p.HandleEvent(input.RuneEvent('b'))
	p.HandleEvent(input.RuneEvent('c'))

	p.HandleEvent(input.KeyEvent(input.KeyLeft))
	p.HandleEvent(input.KeyEvent(input.KeyBackspace))

	if got := string(p.Buf); got != "ac" {
		t.Fatalf("expected buffer ac, got %q", got)
	}
	if p.Cursor != 1 {
		t.Fatalf("expected cursor 1, got %d", p.Cursor)
	}

	p.HandleEvent(input.KeyEvent(input.KeyHome))
	p.HandleEvent(input.KeyEvent(input.KeyDelete))
	if got := string(p.Buf); got != "c" {
		t.Fatalf("expected buffer c, got %q", got)
	}

	p.HandleEvent(input.KeyEvent(input.KeyEnd))
	p.HandleEvent(input.RuneEvent('d'))
	if got := string(p.Buf); got != "cd" {
		t.Fatalf("expected buffer cd, got %q", got)
	}
}

func TestPromptSpaceAndCancel(t *testing.T) {
	p := &State{}
	p.Start(PromptCommand, ":", nil)
	p.Multi = true // the app turns this on for the command line

	p.HandleEvent(input.RuneEvent('o'))
	p.HandleEvent(input.RuneEvent(' '))
	p.HandleEvent(input.RuneEvent('k'))

	if got := string(p.Buf); got != "o k" {
		t.Fatalf("expected buffer 'o k', got %q", got)
	}

	p.HandleEvent(input.RuneEvent('x'))
	res := p.HandleEvent(input.KeyEvent(input.KeyEscape))
	if !res.Canceled {
		t.Fatalf("expected cancel result")
	}
}

func TestPromptAccept(t *testing.T) {
	p := &State{}
	p.Start(PromptCommand, ":", nil)
	p.Multi = true // the app turns this on for the command line

	p.HandleEvent(input.RuneEvent('o'))
	p.HandleEvent(input.RuneEvent('k'))

	// The command line is the multi-line editor: Enter starts a new line and
	// Ctrl+D sends (suntoad-ai-multiline). One line therefore accepts on Ctrl+D.
	res := p.HandleEvent(input.Event{Key: input.KeyRune, Rune: 'd', Mod: input.ModCtrl})
	if !res.Accepted {
		t.Fatalf("expected accepted result")
	}
	if res.Value != "ok" {
		t.Fatalf("expected value ok, got %q", res.Value)
	}
}

func TestPromptCompletion(t *testing.T) {
	p := &State{}
	p.Start(PromptCommand, ":", nil)
	p.SetCompletion(func(prefix string) []string {
		return []string{"help", "hello"}
	})

	p.HandleEvent(input.RuneEvent('h'))
	p.HandleEvent(input.RuneEvent('e'))

	res := p.HandleEvent(input.KeyEvent(input.KeyTab))
	if res.Bell {
		t.Fatalf("unexpected bell on completion")
	}
	if got := string(p.Buf); got != "help" {
		t.Fatalf("expected help, got %q", got)
	}

	res = p.HandleEvent(input.KeyEvent(input.KeyTab))
	if res.Bell {
		t.Fatalf("unexpected bell on completion")
	}
	if got := string(p.Buf); got != "hello" {
		t.Fatalf("expected hello, got %q", got)
	}
}

func TestPromptCompletionBell(t *testing.T) {
	p := &State{}
	p.Start(PromptCommand, ":", nil)
	p.HandleEvent(input.RuneEvent('o'))
	res := p.HandleEvent(input.KeyEvent(input.KeyTab))
	if !res.Bell {
		t.Fatalf("expected bell when nothing matches")
	}
}

// SetValue is what a form field needs: the line opens with the value it holds,
// cursor at the end, ready to be edited.
func TestSetValuePrefillsAndPutsCursorAtEnd(t *testing.T) {
	p := &State{}
	p.Start(PromptCommand, "Suche: ", nil)
	p.SetValue("alter Wert")

	if got := string(p.Buf); got != "alter Wert" {
		t.Fatalf("got %q want %q", got, "alter Wert")
	}
	if p.Cursor != len("alter Wert") {
		t.Fatalf("cursor %d, want %d", p.Cursor, len("alter Wert"))
	}
	p.HandleEvent(input.RuneEvent('!'))
	if got := string(p.Buf); got != "alter Wert!" {
		t.Fatalf("typing after SetValue gave %q", got)
	}
	// A closed line forgets the value: the next prompt starts empty.
	p.Reset()
	p.Start(PromptCommand, ":", nil)
	if got := string(p.Buf); got != "" {
		t.Fatalf("a new prompt must start empty, got %q", got)
	}
}

// Ctrl+Backspace reaches the line editor as Ctrl+W and deletes the word left
// of the cursor, the way Windows programs do it.
func TestPromptCtrlWDeletesLastWord(t *testing.T) {
	p := &State{}
	p.Start(PromptCommand, ":", nil)
	for _, r := range "eins zwei drei" {
		p.HandleEvent(input.RuneEvent(r))
	}

	p.HandleEvent(input.Event{Key: input.KeyRune, Rune: 'w', Mod: input.ModCtrl})

	if got := string(p.Buf); got != "eins zwei " {
		t.Fatalf("got %q want %q", got, "eins zwei ")
	}
	if p.Cursor != len("eins zwei ") {
		t.Fatalf("got cursor %d want %d", p.Cursor, len("eins zwei "))
	}
}

// Word boundaries as in Windows: anything but a letter or digit separates.
func TestPromptCtrlWBreaksAtPunctuation(t *testing.T) {
	p := &State{}
	p.Start(PromptCommand, ":", nil)
	for _, r := range "seek 12:30" {
		p.HandleEvent(input.RuneEvent(r))
	}

	p.HandleEvent(input.Event{Key: input.KeyRune, Rune: 'w', Mod: input.ModCtrl})

	if got := string(p.Buf); got != "seek 12:" {
		t.Fatalf("got %q want %q", got, "seek 12:")
	}
}

func TestPromptCtrlWOnEmptyLineDoesNothing(t *testing.T) {
	p := &State{}
	p.Start(PromptCommand, ":", nil)

	res := p.HandleEvent(input.Event{Key: input.KeyRune, Rune: 'w', Mod: input.ModCtrl})

	if res.Accepted || res.Canceled || res.Bell {
		t.Fatalf("unexpected result on empty line: %+v", res)
	}
	if got := string(p.Buf); got != "" {
		t.Fatalf("got %q want an empty line", got)
	}
}

// TestCtrlJSubmitsLikeCtrlD: in WSL and the Windows Terminal Ctrl+Enter is a
// line feed, so the prompt must read Ctrl+J as "send" (Martin, 03.12.).
func TestCtrlJSubmitsLikeCtrlD(t *testing.T) {
	s := &State{Active: true, Multi: true}
	for _, r := range "eins" {
		s.HandleEvent(input.Event{Key: input.KeyRune, Rune: r})
	}
	s.HandleEvent(input.Event{Key: input.KeyEnter})
	for _, r := range "zwei" {
		s.HandleEvent(input.Event{Key: input.KeyRune, Rune: r})
	}
	res := s.HandleEvent(input.Event{Key: input.KeyRune, Rune: 'j', Mod: input.ModCtrl})
	if !res.Accepted {
		t.Fatalf("Strg+J schickt nicht ab: %+v", res)
	}
	if res.Value != "eins\nzwei" {
		t.Errorf("Text %q", res.Value)
	}
}
