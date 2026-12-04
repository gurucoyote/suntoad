package viewer

import (
	"testing"

	"github.com/gdamore/tcell/v2"
)

// TestTheInputLineKeepsItsRow: with OmitStatusRow the page leaves the last row
// alone. Without that the page blanked it every frame, the prompt wrote its text
// again, and a screenreader read the whole input line after each keystroke
// (Martin, 04.12.; same problem and same fix as in lait).
func TestTheInputLineKeepsItsRow(t *testing.T) {
	scr := tcell.NewSimulationScreen("UTF-8")
	if err := scr.Init(); err != nil {
		t.Fatal(err)
	}
	scr.SetSize(40, 6)
	v := &Viewer{Lines: [][]rune{[]rune("erste"), []rune("zweite")}}

	// The input line has written itself into the last row.
	for i, ch := range []rune(": hallo") {
		scr.SetContent(i, 5, ch, nil, tcell.StyleDefault)
	}

	v.OmitStatusRow = true
	if err := v.RenderScreen(scr); err != nil {
		t.Fatal(err)
	}
	got := ""
	for i := 0; i < 7; i++ {
		ch, _, _, _ := scr.GetContent(i, 5)
		got += string(ch)
	}
	if got != ": hallo" {
		t.Fatalf("die Seite hat die Eingabezeile ueberschrieben: %q", got)
	}

	// Closed input: the status row is drawn again.
	v.OmitStatusRow = false
	v.Status = "fertig"
	if err := v.RenderScreen(scr); err != nil {
		t.Fatal(err)
	}
	ch, _, _, _ := scr.GetContent(0, 5)
	if ch != 'f' {
		t.Fatalf("Statuszeile nicht gezeichnet, erstes Zeichen %q", ch)
	}
}
