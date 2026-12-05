package main

import (
	"strings"
	"testing"

	"suntoad/internal/browser"
	"suntoad/internal/viewer"
)

// linkPage builds a page with three links on two lines and one field.
func linkPage() *browser.Page {
	return &browser.Page{
		Title: "Probe",
		URL:   "https://example.org/",
		Lines: []browser.Line{
			{Text: "Start und Weiter", Links: []browser.LinkRef{
				{Col: 0, Text: "Start", Href: "https://example.org/start"},
				{Col: 10, Text: "Weiter", Href: "https://example.org/weiter"},
			}, Field: -1},
			{Text: "Impressum", Links: []browser.LinkRef{
				{Col: 0, Text: "Impressum", Href: "https://example.org/impressum"},
			}, Field: -1},
			{Text: "Name: [______]", Field: -1},
		},
		Fields: []browser.Field{
			{Name: "user", Type: "text", Label: "Benutzername", Value: "martin", Line: 2},
			{Name: "pw", Type: "password", Label: "Passwort", Value: "geheim", Line: 2},
		},
	}
}

// TestLinksAreNumberedInPageOrder: the number Martin sees is the one the agent
// will use, so the order must be the page order, not a map order.
func TestLinksAreNumberedInPageOrder(t *testing.T) {
	links := pageLinks(linkPage())
	if len(links) != 3 {
		t.Fatalf("%d Links, erwartet 3", len(links))
	}
	for i, want := range []string{"Start", "Weiter", "Impressum"} {
		if links[i].Number != i+1 {
			t.Errorf("Link %d hat Nummer %d", i, links[i].Number)
		}
		if links[i].Text != want {
			t.Errorf("Link %d heisst %q, erwartet %q", i+1, links[i].Text, want)
		}
	}
	if links[2].Line != 1 {
		t.Errorf("Impressum steht auf Zeile %d, erwartet 1", links[2].Line)
	}
}

// TestTheFieldListNeverShowsAPassword: the list can be read aloud and copied,
// so a password value must not appear in it.
func TestTheFieldListNeverShowsAPassword(t *testing.T) {
	fields := pageFields(linkPage())
	if len(fields) != 2 {
		t.Fatalf("%d Felder, erwartet 2", len(fields))
	}
	if fields[0].Value != "martin" {
		t.Errorf("Textfeldwert = %q", fields[0].Value)
	}
	if fields[1].Value == "geheim" || strings.Contains(fields[1].Value, "geheim") {
		t.Errorf("Passwortwert steht in der Liste: %q", fields[1].Value)
	}
	if fields[1].Value != "(gesetzt)" {
		t.Errorf("Passwortfeld = %q, erwartet (gesetzt)", fields[1].Value)
	}
}

// TestEnterInTheListLeadsBackToTheLine: Enter on a list row goes to the page
// the list was made from and puts the cursor on the entry's line.
func TestEnterInTheListLeadsBackToTheLine(t *testing.T) {
	from := linkPage()
	a := &app{page: from, bufs: []*buffer{{page: from}}, view: &viewer.Viewer{}}
	a.showLinks()
	if a.listJump == nil {
		t.Fatal("nach :links fehlt die Zuordnung der Zeilen")
	}
	if a.page == from {
		t.Fatal("die Liste steht nicht in der Anzeige")
	}
	a.view.CursorRow = 2 // Impressum
	if !a.listEnter() {
		t.Fatal("Enter auf der Liste hat nichts getan")
	}
	if a.page != from {
		t.Fatal("Enter hat nicht zur Seite zurueckgefuehrt")
	}
	if a.view.CursorRow != 1 {
		t.Errorf("Cursor auf Zeile %d, erwartet 1 (Impressum)", a.view.CursorRow)
	}
	if a.listJump != nil {
		t.Error("die Zuordnung blieb stehen")
	}
}
