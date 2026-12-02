package main

import (
	"fmt"
	"strings"

	"suntoad/internal/acp"
	"suntoad/internal/browser"
	"suntoad/internal/perm"
)

// The permission question: one page, the agent's own answers as numbered lines,
// Enter on a line decides (suntoad-drt).
//
// The list is the agent's list. Whatever it offers - allow_once, allow_session,
// allow_always, deny, deny_always - is shown in its order and sent back under
// its own optionId, so the agent's own memory does the remembering. st adds lines
// of its own only when the agent offers nothing that lasts, and says so in the
// label ("st merkt es sich").
type permDialog struct {
	title  string
	where  string
	detail string
	key    string
	// rows maps a display line to a choice; -1 for text lines.
	rows    []int
	choices []permChoice
}

type permChoice struct {
	label string
	// answer is the optionId sent to the agent.
	answer string
	// scope is what st remembers itself; perm.Once means "nothing".
	scope perm.Scope
}

// knownOption names an option in German. An unknown kind keeps the agent's own
// name: a wrong translation would be worse than an English word.
func knownOption(o acp.Option) string {
	switch o.ID {
	case "allow_once":
		return "Einmal erlauben"
	case "allow_session":
		return "Für diese Sitzung erlauben"
	case "allow_always":
		return "Immer erlauben"
	case "deny", "reject_once":
		return "Ablehnen"
	case "deny_always", "reject_always":
		return "Immer ablehnen"
	}
	// The kind says less than the id: hermes sends allow_session with the kind
	// allow_always, because ACP has no session kind.
	switch o.Kind {
	case "allow_once":
		return "Einmal erlauben"
	case "allow_session":
		return "Für diese Sitzung erlauben"
	case "allow_always":
		return "Immer erlauben"
	case "reject_once":
		return "Ablehnen"
	case "reject_always":
		return "Immer ablehnen"
	}
	switch o.ID {
	case "allow_once":
		return "Einmal erlauben"
	case "allow_session":
		return "Für diese Sitzung erlauben"
	case "allow_always":
		return "Immer erlauben"
	case "deny", "reject_once":
		return "Ablehnen"
	case "deny_always", "reject_always":
		return "Immer ablehnen"
	}
	if o.Name != "" {
		return o.Name
	}
	return o.ID
}

// newPermDialog builds the answer list from the request as it arrived.
func newPermDialog(p acp.Permission) *permDialog {
	title := p.Title
	if title == "" {
		title = "Werkzeug: " + p.Tool
	}
	d := &permDialog{title: title, where: p.Target, detail: p.Kind}
	d.key = perm.Key("hermes", p.Tool, p.Target)

	var head, tail []permChoice
	var lasts, denies bool
	for _, o := range p.Options {
		label := knownOption(o)
		if p.Target != "" && (o.Kind == "allow_session" || o.Kind == "allow_always" || o.ID == "allow_session" || o.ID == "allow_always") {
			label += " (nur für " + p.Target + ")"
		}
		c := permChoice{label: label, answer: o.ID}
		switch o.Kind {
		case "allow_session", "allow_always":
			lasts = true
		case "reject_once", "reject_always":
			denies = true
			tail = append(tail, c)
			continue
		}
		if o.Kind == "reject_once" || o.Kind == "reject_always" {
			continue
		}
		head = append(head, c)
	}

	// The agent offered nothing that lasts, and st can remember for it - said
	// plainly, because the words would otherwise promise more than they can.
	if !lasts && p.Target != "" && len(p.Options) > 0 {
		head = append(head,
			permChoice{
				label:  "In dieser Sitzung erlauben (st merkt es sich, " + p.Target + ")",
				answer: "allow_once", scope: perm.Session,
			},
			permChoice{
				label:  "Immer erlauben (st merkt es sich, " + p.Target + ")",
				answer: "allow_once", scope: perm.Always,
			})
	}
	if !denies {
		tail = append(tail, permChoice{label: "Ablehnen", answer: "reject_once"})
	}
	d.choices = append(head, tail...)
	return d
}

// denyAnswer is what to send when the visitor refuses, whatever the agent calls
// its refusal.
func (d *permDialog) denyAnswer() string {
	for _, c := range d.choices {
		if c.scope == perm.Once && (c.answer == "reject_once" || c.answer == "deny") {
			return c.answer
		}
	}
	for i := len(d.choices) - 1; i >= 0; i-- {
		if c := d.choices[i]; c.answer == "reject_once" || c.answer == "deny" {
			return c.answer
		}
	}
	return "reject_once"
}

// build draws the question and its numbered answers.
func (d *permDialog) build(cols int) *browser.Page {
	lines := make([]browser.Line, 0, 20)
	rows := make([]int, 0, 20)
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

// answerPerm sends the chosen option to the agent and gives the conversation
// back.
func (a *app) answerPerm(i int) {
	if a.permDlg == nil {
		return
	}
	d := a.permDlg
	answer := d.denyAnswer()
	msg := "abgelehnt"
	if i >= 0 && i < len(d.choices) {
		c := d.choices[i]
		answer = c.answer
		if c.scope != perm.Once {
			a.perms.Grant(d.key, c.scope)
		}
		msg = "entschieden: " + strings.TrimSpace(c.label)
	}
	a.permDlg = nil
	// The waiting goroutine picks this up; the agent continues.
	select {
	case a.live.answer <- answer:
	default:
	}
	a.msg = msg
	a.liveRedraw()
}

// describePerm is the line the conversation keeps after a decision: a blind
// visitor cannot look back at a dialog.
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
