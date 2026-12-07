package browser

// A page that takes seconds says what it is doing, phase by phase (suntoad-3yu).

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gurucoyote/suntoad/fetch"
)

// TestLoadReportsItsPhases: loading, laying out and the summary each appear once,
// in that order. Without them a terminal is blank for the time the layout takes.
func TestLoadReportsItsPhases(t *testing.T) {
	abs, err := filepath.Abs("../../testdata/probe.html")
	if err != nil {
		t.Fatal(err)
	}
	var said []string
	if _, err := LoadWith(context.Background(), fetch.New(), abs, 60, func(msg string) { said = append(said, msg) }); err != nil {
		t.Fatalf("Load: %v", err)
	}
	joined := strings.Join(said, "\n")
	for _, want := range []string{"loading ", "laying out the page", "ready in "} {
		if !strings.Contains(joined, want) {
			t.Errorf("no line with %q:\n%s", want, joined)
		}
	}
	// The order is the story: first the address, then the layout, then how long
	// it took.
	if i, j, k := indexOf(said, "loading "), indexOf(said, "laying out"), indexOf(said, "ready in "); !(i < j && j < k) {
		t.Errorf("the phases are out of order (%d, %d, %d): %v", i, j, k, said)
	}
}

// indexOf finds the first line that contains s.
func indexOf(lines []string, s string) int {
	for i, l := range lines {
		if strings.Contains(l, s) {
			return i
		}
	}
	return -1
}
