package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/gurucoyote/suntoad/internal/viewer"
)

// register is the one place a yanked text waits for a paste (suntoad-5ah.9).
// The names are single lowercase letters like vim's, "" is the unnamed one.
type register map[string]string

// setReg stores content under name, always also under the unnamed register.
func (a *app) setReg(name, content string) {
	if a.regs == nil {
		a.regs = register{}
	}
	a.regs[""] = content
	if name != "" {
		a.regs[name] = content
	}
}

// getReg reads a register; the unnamed one when name is empty.
func (a *app) getReg(name string) (string, bool) {
	if a.regs == nil {
		return "", false
	}
	content, ok := a.regs[name]
	return content, ok && content != ""
}

// yankSelection is y: the selected text goes into the register, and the
// selection ends. Without a selection it says so instead of doing nothing.
func (a *app) yankSelection(name string) {
	if a.view.SelectMode == viewer.SelNone {
		a.msg = "no selection - V selects lines, v in the editor character by character"
		return
	}
	text := a.view.SelectionText()
	a.setReg(name, text)
	which := "unnamed"
	if name != "" {
		which = name
	}
	a.view.ClearSelection()
	a.msg = fmt.Sprintf("%d bytes in register %s (p inserts them, :y file writes them)", len([]byte(text)), which)
}

// pasteRegister is p: the register's text goes in at the cursor. Only the editor
// has a place for it; the reading view has none.
func (a *app) pasteRegister(name string) {
	content, ok := a.getReg(name)
	if !ok {
		a.msg = "Register ist leer - y kopiert erst"
		return
	}
	if a.edit == nil {
		a.msg = "p setzt im Editor ein - i beginnt zu bearbeiten"
		return
	}
	a.syncEditorCursor()
	a.editChange(func() {
		a.edit.ed.InsertString(content)
	})
	a.msg = fmt.Sprintf("%d Bytes eingesetzt", len([]byte(content)))
}

// yankToFile is :y [a-z] <datei>: write the selection to a file, so a
// screenreader user can hand it to another program.
func (a *app) yankToFile(args string) error {
	name, rest := splitRegister(args)
	if a.view.SelectMode == viewer.SelNone {
		return fmt.Errorf("no selection - V selects lines")
	}
	target := strings.TrimSpace(rest)
	if target == "" {
		return fmt.Errorf("wohin? :y <datei>")
	}
	text := a.view.SelectionText()
	a.setReg(name, text)
	if err := os.WriteFile(target, []byte(text), 0o644); err != nil {
		return err
	}
	a.view.ClearSelection()
	a.msg = fmt.Sprintf("%d bytes written to %s", len([]byte(text)), target)
	return nil
}

// pasteToFile is :p [a-z] <datei>: append a register's text to a file.
func (a *app) pasteToFile(args string) error {
	name, rest := splitRegister(args)
	content, ok := a.getReg(name)
	if !ok {
		return fmt.Errorf("Register ist leer - y kopiert erst")
	}
	target := strings.TrimSpace(rest)
	if target == "" {
		return fmt.Errorf("wohin anhaengen? :p <datei>")
	}
	f, err := os.OpenFile(target, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	n, err := f.WriteString(content)
	if err != nil {
		return err
	}
	a.msg = fmt.Sprintf("%d Bytes an %s angehaengt", n, target)
	return nil
}

// splitRegister takes an optional register letter from the front of args.
func splitRegister(args string) (string, string) {
	args = strings.TrimSpace(args)
	if len(args) >= 1 && args[0] >= 'a' && args[0] <= 'z' {
		// A letter only counts as a register when something follows it.
		if len(args) > 1 && (args[1] == ' ' || args[1] == '\t') {
			return string(args[0]), args[1:]
		}
	}
	return "", args
}

// startLineSelection is V in both modes: a whole line selection begins, and V
// again ends it.
func (a *app) startLineSelection() {
	if a.view.SelectMode == viewer.SelLine {
		a.view.ClearSelection()
		a.msg = "Auswahl aufgehoben"
		return
	}
	a.view.BeginSelection(viewer.SelLine)
	a.msg = ""
}

// startCharSelection is v in the editor: a character-wise selection.
func (a *app) startCharSelection() {
	if a.view.SelectMode == viewer.SelChar {
		a.view.ClearSelection()
		a.msg = "Auswahl aufgehoben"
		return
	}
	a.view.BeginSelection(viewer.SelChar)
	a.msg = ""
}
