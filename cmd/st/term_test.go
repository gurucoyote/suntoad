package main

import (
	"strings"
	"testing"
)

// TestTermScreenDrawsAPicture: the sequences vim and less send - cursor, erase,
// clear - end up as a picture of rows, not as bytes on the page.
func TestTermScreenDrawsAPicture(t *testing.T) {
	s := newTermScreen(6, 20)
	s.Feed([]byte("\x1b[2J\x1b[H Datei\r\nZeile zwei\r\n\x1b[3;1Hzuletzt\x1b[K"))
	rows := s.Rows()
	if len(rows) != 3 {
		t.Fatalf("Zeilen %q", rows)
	}
	if rows[0] != " Datei" || rows[1] != "Zeile zwei" || rows[2] != "zuletzt" {
		t.Fatalf("Bild %q", rows)
	}
}

// TestTermScreenOverwritesInPlace: a progress line that rewrites itself with CR
// must not pile up, and SGR colour codes must not leak into the text.
func TestTermScreenOverwritesInPlace(t *testing.T) {
	s := newTermScreen(4, 20)
	s.Feed([]byte("\x1b[32mfertig\x1b[0m\r\nzwei"))
	rows := s.Rows()
	if len(rows) != 2 || rows[0] != "fertig" || rows[1] != "zwei" {
		t.Fatalf("Bild %q", rows)
	}
	if strings.Contains(s.String(), "\x1b") {
		t.Fatal("Steuerzeichen auf dem Schirm")
	}
}
