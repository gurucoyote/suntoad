package main

import (
	"context"
	"strings"
	"testing"

	"github.com/gurucoyote/suntoad/internal/browser"
	"github.com/gurucoyote/suntoad/internal/viewer"
)

// pageText joins the lines of a page, for assertions on what it shows.
func pageText(p *browser.Page) string {
	if p == nil {
		return ""
	}
	var b strings.Builder
	for _, l := range p.Lines {
		b.WriteString(l.Text)
		b.WriteString("\n")
	}
	return b.String()
}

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
	if fields[1].Value != "(set)" {
		t.Errorf("Passwortfeld = %q, erwartet (set)", fields[1].Value)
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

// TestTheLinksCommandIsWired: ':links' must reach the list through the command
// table, not only through the helper - a page and its mapping are the proof.
func TestTheLinksCommandIsWired(t *testing.T) {
	a := newTestApp(t, linkPage().Lines)
	if _, err := a.command(context.Background(), "linklist"); err != nil {
		t.Fatal(err)
	}
	if a.page == nil || a.page.Title != "Links" {
		t.Fatalf(":links hat keine Listenseite gesetzt: %+v", a.page)
	}
	if a.listJump == nil || len(a.listJump.targets) != 3 {
		t.Fatalf(":links hat die Zuordnung nicht gesetzt: %+v", a.listJump)
	}
}

// TestFieldsCommandListsTheNumbers: the field list is a command of its own and
// names every field with its number.
func TestFieldsCommandListsTheNumbers(t *testing.T) {
	a := newTestApp(t, linkPage().Lines)
	a.page.Fields = linkPage().Fields
	if _, err := a.command(context.Background(), "fields"); err != nil {
		t.Fatal(err)
	}
	if a.page == nil || a.page.Title != "Fields" {
		t.Fatalf(":felder hat keine Listenseite gesetzt")
	}
	text := pageText(a.page)
	for _, want := range []string{"1  Benutzername", "2  Passwort", "(set)"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q fehlt in der Feldliste:\n%s", want, text)
		}
	}
	if strings.Contains(text, "geheim") {
		t.Errorf("der Passwortwert steht in der Liste:\n%s", text)
	}
}

// TestEnterOnTheListGoesThroughFollow: Enter is answered in follow(), so the
// wiring there is the thing that has to work, not listEnter alone.
func TestEnterOnTheListGoesThroughFollow(t *testing.T) {
	a := newTestApp(t, linkPage().Lines)
	from := a.page
	if _, err := a.command(context.Background(), "linklist"); err != nil {
		t.Fatal(err)
	}
	a.view.CursorRow = 1 // Weiter
	if err := a.follow(context.Background()); err != nil {
		t.Fatal(err)
	}
	if a.page != from {
		t.Fatal("Enter auf der Liste hat die Seite nicht zurueckgebracht")
	}
	if a.view.CursorRow != 0 {
		t.Errorf("Cursor auf Zeile %d, erwartet 0 (Start und Weiter)", a.view.CursorRow)
	}
}

// TestLeavingTheListDropsItsMapping: a list that is no longer shown must not
// steer Enter anywhere.
func TestLeavingTheListDropsItsMapping(t *testing.T) {
	a := newTestApp(t, linkPage().Lines)
	if _, err := a.command(context.Background(), "linklist"); err != nil {
		t.Fatal(err)
	}
	if a.listJump == nil {
		t.Fatal("die Zuordnung fehlt schon vor dem Verlassen")
	}
	a.setPage(browser.BuiltPage("anderswo", nil))
	if a.listJump != nil {
		t.Error("die Zuordnung der Liste blieb nach dem Seitenwechsel stehen")
	}
}

// TestAListOnAPageWithoutLinksSaysSo: the empty case must speak, and the page
// must stay the one it was (positive control: not an empty list page).
func TestAListOnAPageWithoutLinksSaysSo(t *testing.T) {
	a := newTestApp(t, []browser.Line{{Text: "nur Text"}})
	before := a.page
	if _, err := a.command(context.Background(), "linklist"); err != nil {
		t.Fatal(err)
	}
	if a.page != before {
		t.Error("ohne Links wurde trotzdem eine Listenseite gesetzt")
	}
	if !strings.Contains(a.msg, "no links") {
		t.Errorf("message = %q", a.msg)
	}
}

// TestEveryLinkIsNumberedOnceAndPointsAtItsLine is the property beside the
// examples: whatever the page looks like, the numbers run 1..n in page order
// and every entry names a line that really carries that link.
func TestEveryLinkIsNumberedOnceAndPointsAtItsLine(t *testing.T) {
	pages := []*browser.Page{
		{},
		{Lines: []browser.Line{{Text: "leer", Field: -1}}},
		linkPage(),
		{Lines: []browser.Line{
			{Text: "a b c", Links: []browser.LinkRef{
				{Col: 0, Text: "a", Href: "https://x/a"},
				{Col: 2, Text: "b", Href: "https://x/b"},
				{Col: 4, Text: "c", Href: "https://x/c"},
			}, Field: -1},
			{Text: "", Links: []browser.LinkRef{{Col: 0, Text: "", Href: "https://x/bild"}}, Field: -1},
			{Text: "d", Links: []browser.LinkRef{{Col: 0, Text: "d", Href: "https://x/d"}}, Field: -1},
		}},
	}
	for n, p := range pages {
		links := pageLinks(p)
		want := 0
		for _, l := range p.Lines {
			want += len(l.Links)
		}
		if len(links) != want {
			t.Errorf("Seite %d: %d Links, erwartet %d", n, len(links), want)
			continue
		}
		for i, lk := range links {
			if lk.Number != i+1 {
				t.Errorf("Seite %d: Eintrag %d traegt Nummer %d", n, i, lk.Number)
			}
			if lk.Line < 0 || lk.Line >= len(p.Lines) {
				t.Fatalf("Seite %d: Eintrag %d zeigt auf Zeile %d", n, i, lk.Line)
			}
			found := false
			for _, orig := range p.Lines[lk.Line].Links {
				if orig.Href == lk.Href && orig.Col == lk.Col {
					found = true
				}
			}
			if !found {
				t.Errorf("Seite %d: Eintrag %d (%s) steht nicht auf Zeile %d", n, i, lk.Href, lk.Line)
			}
		}
	}
}
