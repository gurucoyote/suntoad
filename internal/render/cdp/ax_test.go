package cdp

import (
	"strings"
	"testing"

	"github.com/gurucoyote/suntoad/internal/ui/width"
)

// TestWrapCountsColumnsNotRunes: a Japanese rune is two columns wide, so 40
// runes are 80 columns. Counting runes gave a line twice as wide as the window
// (suntoad-7xu).
func TestWrapCountsColumnsNotRunes(t *testing.T) {
	text := strings.Repeat("日本語の文章です。", 6)
	for _, cols := range []int{20, 40, 80} {
		for _, p := range splitText(text, cols) {
			if w := width.StringWidth(p.Text); w > cols {
				t.Fatalf("cols %d: a piece is %d columns wide: %q", cols, w, p.Text)
			}
		}
	}
}

// TestCJKBreaksWithoutASpace: Japanese has no spaces, so a break between two CJK
// runes is the ordinary break - and without it the whole paragraph runs off the
// side. A Latin word is still not torn (suntoad-m0n).
func TestCJKBreaksWithoutASpace(t *testing.T) {
	pieces := splitText(strings.Repeat("中", 30), 10)
	if len(pieces) < 3 {
		t.Fatalf("the paragraph did not break: %d pieces", len(pieces))
	}
	long := splitText(strings.Repeat("Donaudampfschifffahrt", 2), 10)
	if len(long) != 1 {
		t.Fatalf("a long Latin word was torn into %d pieces", len(long))
	}
}

// TestCombiningMarksStayWithTheirLetter: a combining accent is no column of its
// own; a wrap must not put it on the next line.
func TestCombiningMarksStayWithTheirLetter(t *testing.T) {
	text := strings.Repeat("e\u0301 ", 40)
	for _, p := range splitText(text, 10) {
		if strings.HasPrefix(p.Text, "\u0301") {
			t.Fatalf("a combining mark starts a line: %q", p.Text)
		}
		if w := width.StringWidth(p.Text); w > 10 {
			t.Fatalf("a piece is %d columns wide", w)
		}
	}
}

// TestCJKWithNumbersBreaksToo: the break fell between "3" and "," - two narrow
// runes - so the line was taken for one Latin word and went out 118 columns
// wide at 80. Whether the block is laid out in wide glyphs decides, not the two
// runes beside the break (suntoad-7xu, measured on ja.wikipedia.org).
func TestCJKWithNumbersBreaksToo(t *testing.T) {
	text := "利子の受け取りが次第に増大している。2023年末時点で、日本の対外資産残高は1,488兆3,425億円、対外負債残高は1,017兆364億円"
	pieces := splitText(text, 80)
	if len(pieces) < 2 {
		t.Fatalf("the paragraph was not broken: %d piece(s)", len(pieces))
	}
	for _, p := range pieces {
		if w := width.StringWidth(p.Text); w > 80 {
			t.Fatalf("a piece is %d columns wide: %q", w, p.Text)
		}
	}
}

// TestAddressGetsItsOwnReadableLine: a reference address is decoded, cut to the
// window with both ends kept, and stands alone - the prose around it moves to its
// own line, so a reader can skip the address by skipping one line. The link stays
// on the address line, so the address that is followed is still the real one
// (Martin, 2026-12-01).
func TestAddressGetsItsOwnReadableLine(t *testing.T) {
	const enc = "https://kotobank.jp/word/%E6%97%A5%E7%B1%B3%E5%AE%89%E5%85%A8%E4%BF%9D%E9%9A%9C%E6%9D%A1%E7%B4%84"
	lines := wrapLines([]Line{{
		Text:  "Siehe " + enc + " dort.",
		Tag:   "P",
		Links: []LinkSpan{{Start: 6, End: 6 + len([]rune(enc)), Href: enc}},
	}}, 40)
	var texts []string
	addr := -1
	for _, l := range lines {
		if l.Text == "" {
			continue
		}
		texts = append(texts, l.Text)
		if width.StringWidth(l.Text) > 40 {
			t.Fatalf("a line is %d columns wide: %q", width.StringWidth(l.Text), l.Text)
		}
		if strings.HasPrefix(l.Text, "https://") {
			addr = len(texts) - 1
			if !strings.Contains(l.Text, "…") {
				t.Fatalf("the address was not shortened: %q", l.Text)
			}
			if l.Link != enc {
				t.Fatalf("the address line lost its link: %q", l.Link)
			}
		}
	}
	if len(texts) != 3 {
		t.Fatalf("want text, address, text - got %d: %q", len(texts), texts)
	}
	if addr != 1 {
		t.Fatalf("the address is line %d, want 1: %q", addr, texts)
	}
}

// TestMultiSelectAndFileReadInOneLine: a reader hears how many options are
// chosen and which file will go out, in one line (suntoad-p39).
func TestMultiSelectAndFileReadInOneLine(t *testing.T) {
	multi := fieldText(&Field{
		Kind:    FieldMulti,
		Label:   "Fächer",
		Value:   "Mathe, Physik",
		Options: []string{"x Mathe", "  Deutsch", "x Physik"},
	})
	if !strings.Contains(multi, "2 von 3") || !strings.Contains(multi, "Mathe, Physik") {
		t.Fatalf("multi = %q", multi)
	}
	none := fieldText(&Field{Kind: FieldFile, Label: "Anhang"})
	if !strings.Contains(none, "keine gewählt") {
		t.Fatalf("file without a path = %q", none)
	}
	withOne := fieldText(&Field{Kind: FieldFile, Label: "Anhang", Value: "anhang.txt"})
	if !strings.Contains(withOne, "anhang.txt") {
		t.Fatalf("file with a path = %q", withOne)
	}
}
