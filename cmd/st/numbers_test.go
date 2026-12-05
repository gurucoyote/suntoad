package main

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

// TestTheNumberInTheListIsTheNumberTheAgentUses: the number on the :linklist
// page, the number pageLinks computes, and the line Enter jumps to must be the
// same link. That is the claim the later MCP tool "click N" stands on.
func TestTheNumberInTheListIsTheNumberTheAgentUses(t *testing.T) {
	from := linkPage()
	a := newTestApp(t, from.Lines)
	a.page = from
	a.page.Fields = from.Fields
	if _, err := a.command(context.Background(), "linklist"); err != nil {
		t.Fatal(err)
	}
	links := pageLinks(from)
	// The list page itself must show the same numbers, in the same order.
	shown := pageText(a.page)
	for _, lk := range links {
		want := fmt.Sprintf("%d  %s", lk.Number, lk.Text)
		if !strings.Contains(shown, want) {
			t.Errorf("list page does not show %q:\n%s", want, shown)
		}
	}
	// Numbering is stable: a second build gives the same order.
	again := pageLinks(from)
	for i := range links {
		if again[i].Number != links[i].Number || again[i].Href != links[i].Href {
			t.Fatalf("numbering changed between builds: %+v vs %+v", again[i], links[i])
		}
	}
	// Enter on row N lands on the line that carries link N.
	for _, lk := range links {
		a.view.CursorRow = lk.Number - 1
		if !a.listEnter() {
			t.Fatalf("Enter on row %d did nothing", lk.Number)
		}
		if a.page != from {
			t.Fatalf("Enter on row %d left the page", lk.Number)
		}
		if a.view.CursorRow != lk.Line {
			t.Errorf("number %d jumps to line %d, want %d (%s)", lk.Number, a.view.CursorRow, lk.Line, lk.Href)
		}
		// Reopen the list for the next row.
		if _, err := a.command(context.Background(), "linklist"); err != nil {
			t.Fatal(err)
		}
	}
}

// TestFieldNumbersMatchTheFields: the number on :fields is the index into the
// page fields, and Enter lands on that field's line.
func TestFieldNumbersMatchTheFields(t *testing.T) {
	from := linkPage()
	a := newTestApp(t, from.Lines)
	a.page = from
	a.page.Fields = from.Fields
	if _, err := a.command(context.Background(), "fields"); err != nil {
		t.Fatal(err)
	}
	fields := pageFields(from)
	shown := pageText(a.page)
	for _, f := range fields {
		want := fmt.Sprintf("%d  %s", f.Number, f.Label)
		if !strings.Contains(shown, want) {
			t.Errorf("field list does not show %q:\n%s", want, shown)
		}
		if f.Index != f.Number-1 {
			t.Errorf("field %q has number %d but index %d", f.Label, f.Number, f.Index)
		}
	}
	a.view.CursorRow = 1 // password field, number 2
	if !a.listEnter() {
		t.Fatal("Enter on the field list did nothing")
	}
	if a.page != from || a.view.CursorRow != fields[1].Line {
		t.Errorf("Enter on field 2 lands on line %d, want %d", a.view.CursorRow, fields[1].Line)
	}
}
