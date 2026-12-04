package viewer

import (
	"testing"

	"github.com/gdamore/tcell/v2"
)

// TestTheInputLineKeepsItsRow: the rows reserved for the input line stay
// untouched. Without that the page blanked them every frame, the prompt wrote
// its text again, and a screenreader read the whole input from the first
// character - one row was enough while the input was a single line, and from
// the second line on it broke again (Martin, 04.12.; same problem as in lait).
func TestTheInputLineKeepsItsRow(t *testing.T) {
	scr := tcell.NewSimulationScreen("UTF-8")
	if err := scr.Init(); err != nil {
		t.Fatal(err)
	}
	scr.SetSize(40, 6)
	v := &Viewer{Lines: [][]rune{[]rune("erste"), []rune("zweite")}}

	// The input line has written itself into the last two rows.
	for i, ch := range []rune(": hallo") {
		scr.SetContent(i, 5, ch, nil, tcell.StyleDefault)
	}
	for i, ch := range []rune("zweite zeile") {
		scr.SetContent(i, 4, ch, nil, tcell.StyleDefault)
	}

	v.ReservedRows = 2
	if err := v.RenderScreen(scr); err != nil {
		t.Fatal(err)
	}
	read := func(row int, n int) string {
		got := ""
		for i := 0; i < n; i++ {
			ch, _, _, _ := scr.GetContent(i, row)
			got += string(ch)
		}
		return got
	}
	if got := read(5, 7); got != ": hallo" {
		t.Fatalf("die Seite hat die letzte Eingabezeile ueberschrieben: %q", got)
	}
	if got := read(4, 12); got != "zweite zeile" {
		t.Fatalf("die Seite hat die vorletzte Eingabezeile ueberschrieben: %q", got)
	}

	// Closed input: the status row is drawn again.
	v.ReservedRows = 0
	v.Status = "fertig"
	if err := v.RenderScreen(scr); err != nil {
		t.Fatal(err)
	}
	if ch, _, _, _ := scr.GetContent(0, 5); ch != 'f' {
		t.Fatalf("Statuszeile nicht gezeichnet, erstes Zeichen %q", ch)
	}
}
