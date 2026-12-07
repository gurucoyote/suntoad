package browser

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gurucoyote/suntoad/internal/ui/width"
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

// TestReferenceAddressStaysReadable: a reference line is one long percent-encoded
// address. It is shown decoded and cut to the window, and its link stays - the
// address that is followed is still the real one (suntoad-7xu). The read view
// itself is measured on ja.wikipedia.org (docs/messungen.md); the engine is not
// loaded in a unit test.
func TestReferenceAddressStaysReadable(t *testing.T) {
	const enc = "https://kotobank.jp/word/%E6%97%A5%E7%B1%B3%E5%AE%89%E5%85%A8%E4%BF%9D%E9%9A%9C%E6%9D%A1%E7%B4%84"
	for _, cols := range []int{40, 80} {
		lines := readableAddresses([]Line{{
			Text:  enc,
			Links: []LinkRef{{Col: 0, Text: enc, Href: enc}},
		}}, cols)
		got := lines[0].Text
		if w := width.StringWidth(got); w > cols {
			t.Fatalf("cols %d: %d columns: %q", cols, w, got)
		}
		if strings.Contains(got, "%E6") {
			t.Fatalf("cols %d: still percent-encoded: %q", cols, got)
		}
		if len(lines[0].Links) != 1 || lines[0].Links[0].Href != enc {
			t.Fatalf("cols %d: the link is gone: %+v", cols, lines[0].Links)
		}
	}
	// A line of prose is not touched.
	prose := []Line{{Text: "Ein Satz über https://example.com/a und mehr."}}
	if out := readableAddresses(prose, 80); out[0].Text != prose[0].Text {
		t.Fatalf("a prose line was rewritten: %q", out[0].Text)
	}
}

// TestMultiSelectAndFileLinesSayWhatWillGoOut: the engine path shows every
// chosen option and the file's path, not just the first (suntoad-p39).
func TestMultiSelectAndFileLinesSayWhatWillGoOut(t *testing.T) {
	f := Field{Type: "multiselect", Label: "Fächer", Options: []string{"Mathe", "Deutsch", "Physik"}, Chosen: []int{0, 2}}
	if got := fieldText(f); !strings.Contains(got, "Mathe") || !strings.Contains(got, "Physik") || !strings.Contains(got, "2 von 3") {
		t.Fatalf("multi line = %q", got)
	}
	f = Field{Type: "multiselect", Label: "Fächer", Options: []string{"Mathe", "Deutsch"}}
	if got := fieldText(f); !strings.Contains(got, "nichts gewählt") {
		t.Fatalf("empty multi line = %q", got)
	}
	if got := fieldText(Field{Type: "file", Label: "Anhang"}); !strings.Contains(got, "keine gewählt") {
		t.Fatalf("empty file line = %q", got)
	}
	if got := fieldText(Field{Type: "file", Label: "Anhang", Path: "/tmp/anhang.txt"}); !strings.Contains(got, "/tmp/anhang.txt") {
		t.Fatalf("file line = %q", got)
	}
}
