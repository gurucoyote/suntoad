package main

import (
	"testing"

	"github.com/gurucoyote/suntoad/internal/viewer"
)

// TestStatusRowSaysOnlyWhatChanged: the last row is empty unless there is a
// message. No position, no key help - a reader who steps through a page would
// otherwise hear the row again after every key (Martin, 04.12.).
func TestStatusRowSaysOnlyWhatChanged(t *testing.T) {
	a := &app{view: &viewer.Viewer{}}
	if got := a.statusText(); got != "" {
		t.Errorf("ohne message = %q, erwartet leer", got)
	}

	a.msg = "fertig"
	if got := a.statusText(); got != "fertig" {
		t.Errorf("mit message = %q", got)
	}

	a.msg = ""
	if got := a.statusText(); got != "" {
		t.Errorf("nach dem Loeschen = %q", got)
	}
}
