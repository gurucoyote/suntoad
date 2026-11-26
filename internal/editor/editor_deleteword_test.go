package editor

import "testing"

// Strg+W (im Insert-Modus die Umschrift von Strg+Rücktaste) löscht das Wort
// links vom Cursor, samt der Trennzeichen davor.
func TestLineEditorDeleteWordBack(t *testing.T) {
	text := []rune("eins zwei drei")
	e := New([][]rune{text})
	e.row, e.col = 0, len(text)

	e.DeleteWord()

	if got := e.Text(); got != "eins zwei " {
		t.Fatalf("got %q want \"eins zwei \"", got)
	}
	if r, c := e.Cursor(); r != 0 || c != len("eins zwei ") {
		t.Fatalf("cursor %d,%d want 0,%d", r, c, len("eins zwei "))
	}
}

func TestLineEditorDeleteWordTrenntAnSatzzeichen(t *testing.T) {
	text := []rune("seek 12:30")
	e := New([][]rune{text})
	e.row, e.col = 0, len(text)

	e.DeleteWord()

	if got := e.Text(); got != "seek 12:" {
		t.Fatalf("got %q want \"seek 12:\"", got)
	}
}

func TestLineEditorDeleteWordAmZeilenanfangTutNichts(t *testing.T) {
	e := New([][]rune{[]rune("abc")})
	e.row, e.col = 0, 0

	e.DeleteWord()

	if got := e.Text(); got != "abc" {
		t.Fatalf("got %q want abc", got)
	}
	if _, c := e.Cursor(); c != 0 {
		t.Fatalf("cursor col %d want 0", c)
	}
}
