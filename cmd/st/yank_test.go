package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/gurucoyote/suntoad/internal/browser"
	"github.com/gurucoyote/suntoad/internal/viewer"
)

// TestLineSelectionYankAndFile: V selects lines, y puts them in the register,
// :y <datei> writes exactly those lines.
func TestLineSelectionYankAndFile(t *testing.T) {
	sel := []browser.Line{{Text: "eins", Field: -1}, {Text: "zwei", Field: -1}, {Text: "drei", Field: -1}, {Text: "vier", Field: -1}}
	a := newTestApp(t, sel)
	a.view.CursorRow = 1
	press(a, 'V')
	if a.view.SelectMode != viewer.SelLine {
		t.Fatalf("V did not start a line selection (%q)", a.msg)
	}
	a.view.CursorRow = 3
	if got := a.view.SelectionStatus(); !strings.Contains(got, "2-4") {
		t.Fatalf("the status says %q", got)
	}
	press(a, 'y')
	if a.view.SelectMode != viewer.SelNone {
		t.Fatal("y did not end the selection")
	}
	target := filepath.Join(t.TempDir(), "aus.txt")
	if err := a.yankToFile(target); err == nil {
		t.Fatal(":y without a selection should fail")
	}
	// Yank again and write it.
	a.view.CursorRow = 1
	press(a, 'V')
	a.view.CursorRow = 3
	if err := a.yankToFile(target); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "zwei\ndrei\nvier" {
		t.Fatalf("the file is %q", got)
	}
}

// TestYankWithoutSelectionSaysSo: y without a selection is a message, not
// silence.
func TestYankWithoutSelectionSaysSo(t *testing.T) {
	a := newTestApp(t, textLines(3))
	press(a, 'y')
	if !strings.Contains(a.msg, "no selection") {
		t.Fatalf("the message is %q", a.msg)
	}
}

// TestPasteInEditor: y in the editor, then p puts the text in at the cursor.
func TestPasteInEditor(t *testing.T) {
	a, _ := editApp(t, "notiz.txt", "eins\nzwei\n")
	// Select both lines and yank.
	a.setInsert(false)
	press(a, 'V')
	a.view.CursorRow = 1
	press(a, 'y')
	if _, ok := a.getReg(""); !ok {
		t.Fatal("y did not fill the register")
	}
	// Put the cursor at the start of the first line and paste.
	a.view.CursorRow = 0
	a.view.CursorCol = 0
	press(a, 'p')
	// Pasting two lines at the start of the first one inserts them there and
	// moves the rest down, the way an editor does.
	if got := lines(a); got != "eins|zweieins|zwei" {
		t.Fatalf("the paste gave %q", got)
	}
}

// TestPasteOutsideTheEditorSaysWhereItGoes: p on a reading page explains
// itself.
func TestPasteOutsideTheEditorSaysWhereItGoes(t *testing.T) {
	a := newTestApp(t, textLines(3))
	a.setReg("", "etwas")
	press(a, 'p')
	if a.edit != nil {
		t.Fatal("p opened an editor")
	}
	if !strings.Contains(a.msg, "Editor") {
		t.Fatalf("the message is %q", a.msg)
	}
}

// TestPasteToFileAppends: :pa appends the register to a file.
func TestPasteToFileAppends(t *testing.T) {
	a := newTestApp(t, textLines(2))
	a.setReg("", "neu\n")
	target := filepath.Join(t.TempDir(), "ziel.txt")
	if err := os.WriteFile(target, []byte("alt\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.pasteToFile(target); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "alt\nneu\n" {
		t.Fatalf("the file is %q", got)
	}
}

// TestCharSelectionInTheEditor: v starts a character-wise selection there, and
// Esc drops it.
func TestCharSelectionInTheEditor(t *testing.T) {
	a, _ := editApp(t, "notiz.txt", "hallo\n")
	a.setInsert(false)
	press(a, 'v')
	if a.view.SelectMode != viewer.SelChar {
		t.Fatalf("v did not start a char selection (%q)", a.msg)
	}
	a.dispatch(tcell.NewEventKey(tcell.KeyEscape, 0, tcell.ModNone))
	if a.view.SelectMode != viewer.SelNone {
		t.Fatal("Esc did not drop the selection")
	}
	if a.edit == nil {
		t.Fatal("Esc dropped the editor instead of the selection")
	}
}

// TestSplitRegister: a lone letter is not a register, a letter with a space is.
func TestSplitRegister(t *testing.T) {
	if name, rest := splitRegister("a datei.txt"); name != "a" || strings.TrimSpace(rest) != "datei.txt" {
		t.Fatalf("splitRegister gave %q %q", name, rest)
	}
	if name, rest := splitRegister("datei.txt"); name != "" || rest != "datei.txt" {
		t.Fatalf("splitRegister gave %q %q", name, rest)
	}
}
