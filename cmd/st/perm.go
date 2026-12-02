package main

import (
	"fmt"
	"strings"

	"suntoad/internal/acp"
	"suntoad/internal/browser"
	"suntoad/internal/perm"
)

// A permission request seen by the visitor: one page, numbered answers, Enter on
// a line decides. It is an ordinary page, so the keys and the screenreader work
// as everywhere else; only Enter is special, because the line is an answer
// (suntoad-drt).
type permDialog struct {
	title  string
	where  string
	detail string
	key    string
	// rows maps a display line to a choice; -1 for anything that is text.
	rows    []int
	choices []permChoice
}

type permChoice struct {
	label  string
	scope  perm.Scope
	answer string // the optionId sent to the agent
}

// newPermDialog turns a request into the list of answers we offer. The agent
// itself only knows "einmal erlauben" and "ablehnen"; the wider scopes are ours
// and are answered to the agent as allow_once.
func newPermDialog(p acp.Permission) *permDialog {
	title := p.Title
	if title == "" {
		title = "Werkzeug: " + p.Tool
	}
	d := &permDialog{title: title, where: p.Target, detail: p.Kind}
	d.key = perm.Key("hermes", p.Tool, p.Target)

	want := func(kind string) bool {
		for _, o := range p.Options {
			if o == kind {
				return true
			}
		}
		return false
	}
	if want("allow_once") {
		d.choices = append(d.choices, permChoice{"Einmal erlauben", perm.Once, "allow_once"})
		if p.Target != "" {
			d.choices = append(d.choices, permChoice{"In dieser Sitzung erlauben (nur für: " + p.Target + ")", perm.Session, "allow_once"})
			d.choices = append(d.choices, permChoice{"Immer erlauben (gespeichert, überlebt den Neustart)", perm.Always, "allow_once"})
		}
	}
	reject := "reject_once"
	for _, o := range p.Options {
		if o == "deny" || o == "reject_once" {
			reject = o
			break
		}
	}
	d.choices = append(d.choices, permChoice{"Ablehnen", perm.Once, reject})
	return d
}

// build draws the question and its numbered answers.
func (d *permDialog) build(cols int) *browser.Page {
	lines := make([]browser.Line, 0, 16)
	rows := make([]int, 0, 16)
	add := func(text string, heading, choice int) {
		for _, w := range wrap(text, cols) {
			lines = append(lines, browser.Line{Text: w, Heading: heading, Field: -1})
			rows = append(rows, choice)
		}
	}
	add("Freigabe nötig", 1, -1)
	add("", 0, -1)
	add(d.title, 2, -1)
	if d.where != "" {
		add("Ziel: "+d.where, 0, -1)
	}
	if d.detail != "" {
		add("Art: "+d.detail, 0, -1)
	}
	add("", 0, -1)
	add("Enter auf einer Zeile entscheidet:", 0, -1)
	for i, c := range d.choices {
		add(fmt.Sprintf("%d  %s", i+1, c.label), 3, i)
	}
	add("", 0, -1)
	add("Esc lehnt ab, ohne zu fragen.", 0, -1)
	d.rows = rows
	return browser.BuiltPage("Freigabe", lines)
}

// choiceAt is the answer on a display line, or -1.
func (d *permDialog) choiceAt(row int) int {
	if d == nil || row < 0 || row >= len(d.rows) {
		return -1
	}
	return d.rows[row]
}

// permChoose answers the request under the cursor.
func (a *app) permChoose() bool {
	if a.permDlg == nil {
		return false
	}
	i := a.permDlg.choiceAt(a.view.CursorRow)
	if i < 0 || i >= len(a.permDlg.choices) {
		a.msg = "Enter auf einer der nummerierten Zeilen"
		return true
	}
	a.answerPerm(i)
	return true
}

// answerPerm sends the decision to the agent and gives the conversation back.
func (a *app) answerPerm(i int) {
	if a.permDlg == nil {
		return
	}
	d := a.permDlg
	if i < 0 || i >= len(d.choices) {
		i = len(d.choices) - 1
	}
	c := d.choices[i]
	if c.scope != perm.Once {
		a.perms.Grant(d.key, c.scope)
	}
	a.permDlg = nil
	// The waiting goroutine picks this up; the agent continues.
	select {
	case a.live.answer <- c.answer:
	default:
	}
	a.msg = "entschieden: " + strings.TrimSpace(c.label)
	a.liveRedraw()
}

// describePerm is the line the conversation keeps after a decision: what was
// asked and what happened. A blind visitor cannot look back at a dialog.
func describePerm(p acp.Permission) string {
	title := p.Title
	if title == "" {
		title = p.Tool
	}
	return "Freigabe angefragt: " + title
}

// firstChoiceRow is the first numbered line, so Enter does something sensible
// without moving first.
func firstChoiceRow(d *permDialog) int {
	for i, c := range d.rows {
		if c >= 0 {
			return i
		}
	}
	return 0
}
