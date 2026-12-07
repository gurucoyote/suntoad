package main

import (
	"testing"

	"github.com/gurucoyote/suntoad/internal/acp"
	"github.com/gurucoyote/suntoad/internal/perm"
)

// hermeticRequest is the option set hermes sends for a dangerous command
// (acp_adapter/permissions.py builds exactly these ids).
func hermeticRequest() acp.Permission {
	return acp.Permission{
		Title:  "rm -rf /tmp/x",
		Tool:   "bash",
		Kind:   "execute",
		Target: "rm -rf /tmp/x",
		Options: []acp.Option{
			{ID: "allow_once", Name: "Allow once", Kind: "allow_once"},
			{ID: "allow_session", Name: "Allow for session", Kind: "allow_always"},
			{ID: "allow_always", Name: "Allow always", Kind: "allow_always"},
			{ID: "deny", Name: "Deny", Kind: "reject_once"},
			{ID: "deny_always", Name: "Deny always", Kind: "reject_always"},
		},
	}
}

// TestDialogShowsTheAgentsOwnOptions: nothing is invented, nothing is lost, and
// the answers go back under the agent's own ids.
func TestDialogShowsTheAgentsOwnOptions(t *testing.T) {
	p := hermeticRequest()
	d := newPermDialog(p)
	if len(d.choices) != len(p.Options) {
		t.Fatalf("%d Zeilen fuer %d Optionen", len(d.choices), len(p.Options))
	}
	want := []struct{ label, answer string }{
		{"Allow once", "allow_once"},
		{"Allow for this session (only for rm -rf /tmp/x)", "allow_session"},
		{"Allow always (only for rm -rf /tmp/x)", "allow_always"},
		{"Deny", "deny"},
		{"Deny always", "deny_always"},
	}
	for i, w := range want {
		if d.choices[i].label != w.label {
			t.Errorf("Zeile %d: %q, want %q", i+1, d.choices[i].label, w.label)
		}
		if d.choices[i].answer != w.answer {
			t.Errorf("Zeile %d antwortet %q, want %q", i+1, d.choices[i].answer, w.answer)
		}
		if d.choices[i].scope != perm.Once {
			t.Errorf("Zeile %d merkt sich selbst etwas, obwohl der Agent es kann", i+1)
		}
	}
	if got := d.denyAnswer(); got != "deny" {
		t.Errorf("denyAnswer = %q, want the agent's own deny", got)
	}
}

// TestDialogAddsItsOwnMemoryOnlyWhenNeeded: the edit path offers only once and
// deny, so st offers to remember - and says that it is the one remembering.
func TestDialogAddsItsOwnMemoryOnlyWhenNeeded(t *testing.T) {
	p := acp.Permission{
		Title: "Approve edit: /tmp/a.txt", Tool: "write_file", Kind: "edit", Target: "/tmp/a.txt",
		Options: []acp.Option{
			{ID: "allow_once", Name: "Allow once", Kind: "allow_once"},
			{ID: "deny", Name: "Deny", Kind: "reject_once"},
		},
	}
	d := newPermDialog(p)
	if len(d.choices) != 4 {
		t.Fatalf("%d Zeilen, want 4", len(d.choices))
	}
	if d.choices[0].answer != "allow_once" || d.choices[0].scope != perm.Once {
		t.Errorf("erste Zeile = %+v", d.choices[0])
	}
	if d.choices[1].scope != perm.Session || d.choices[1].answer != "allow_once" {
		t.Errorf("zweite Zeile = %+v", d.choices[1])
	}
	if d.choices[2].scope != perm.Always {
		t.Errorf("dritte Zeile merkt sich nicht dauerhaft: %+v", d.choices[2])
	}
	if d.choices[3].answer != "deny" {
		t.Errorf("letzte Zeile = %+v", d.choices[3])
	}
	if got := d.denyAnswer(); got != "deny" {
		t.Errorf("denyAnswer = %q", got)
	}
}

// TestUnknownOptionKeepsItsName: a harness with its own words is not translated
// into something wrong.
func TestUnknownOptionKeepsItsName(t *testing.T) {
	p := acp.Permission{Options: []acp.Option{{ID: "confirm_x", Name: "Confirm X", Kind: "custom"}}}
	d := newPermDialog(p)
	if d.choices[0].label != "Confirm X" || d.choices[0].answer != "confirm_x" {
		t.Fatalf("choice = %+v", d.choices[0])
	}
}

// TestCursorStartsOnTheFirstAnswer: Enter must decide something without moving.
func TestCursorStartsOnTheFirstAnswer(t *testing.T) {
	d := newPermDialog(hermeticRequest())
	d.build(80)
	row := firstChoiceRow(d)
	if d.choiceAt(row) != 0 {
		t.Fatalf("Cursor steht auf Zeile %d, Auswahl %d", row, d.choiceAt(row))
	}
}
