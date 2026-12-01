package browser

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"suntoad/internal/ui/width"
)

// TestMarkdownViewWrapsByColumns: a Japanese rune is two columns wide, so a line
// of 40 runes is 80 columns. Measuring against the terminal is what decides; the
// Markdown view counted runes until 2026-12-01 (suntoad-7xu).
func TestMarkdownViewWrapsByColumns(t *testing.T) {
	path := filepath.Join("..", "..", "testdata", "mixed-width.html")
	page, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, cols := range []int{40, 80} {
		for _, line := range wrapRunes(string(page), cols) {
			if w := width.StringWidth(line); w > cols {
				t.Fatalf("cols %d: a line is %d columns wide: %q", cols, w, line)
			}
		}
	}
}

// TestWrapKeepsEveryRune: wrapping may not lose text, and a wide rune may not be
// split - it is one character, not two columns of two characters.
func TestWrapKeepsEveryRune(t *testing.T) {
	text := strings.Repeat("日本語の文章です。", 5)
	var got strings.Builder
	for _, line := range wrapRunes(text, 13) {
		got.WriteString(line)
	}
	if got.String() != text {
		t.Fatalf("text changed:\n got %q\nwant %q", got.String(), text)
	}
	// A line of one wide rune at cols 1 still comes out.
	if line := wrapRunes("中", 1); len(line) != 1 || line[0] != "中" {
		t.Fatalf("a wide rune at cols 1 = %q", line)
	}
}
