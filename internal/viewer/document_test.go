package viewer

import (
	"strings"
	"testing"
)

func lines(out [][]rune) []string {
	s := make([]string, len(out))
	for i, l := range out {
		s[i] = string(l)
	}
	return s
}

func sameLines(got [][]rune, want []string) (string, bool) {
	g := lines(got)
	if len(g) != len(want) {
		return strings.Join(g, "|"), false
	}
	for i := range want {
		if g[i] != want[i] {
			return strings.Join(g, "|"), false
		}
	}
	return "", true
}

// TestWrapLineBreaksBetweenWords: a word is never cut, the break is at the
// space, and the pieces are single-spaced. A cut word is unreadable by ear.
func TestWrapLineBreaksBetweenWords(t *testing.T) {
	cases := []struct {
		in    string
		width int
		want  []string
	}{
		{"aaaa bbbb cccc", 9, []string{"aaaa bbbb", "cccc"}},
		{"aaaa bbbb cccc", 4, []string{"aaaa", "bbbb", "cccc"}},
		{"aaaa bbbb", 80, []string{"aaaa bbbb"}},
		{"wort", 1, []string{"wort"}}, // a word longer than the line stays whole
		{"", 10, []string{""}},
	}
	for _, c := range cases {
		got, ok := sameLines(wrapLine(c.in, c.width), c.want)
		if !ok {
			t.Errorf("wrapLine(%q, %d) = %s, want %q", c.in, c.width, got, c.want)
		}
	}
}

// TestFormatLinesKeepsALinkOnItsOwnLine: a bare link is what Enter follows, so
// it stays one piece even when it is longer than the width. The text around it
// is wrapped - that is the positive control: an output that split nothing
// would be just as broken.
func TestFormatLinesKeepsALinkOnItsOwnLine(t *testing.T) {
	got, ok := sameLines(FormatLines([][]rune{[]rune("Ein Satz [Link](https://example.com/x)")}, 5),
		[]string{"Ein", "Satz", "[Link](https://example.com/x)"})
	if !ok {
		t.Errorf("FormatLines = %s, want Ein|Satz|[Link](https://example.com/x)", got)
	}
	// A naked URL is a link on its own as well.
	got, ok = sameLines(FormatLines([][]rune{[]rune("-> https://example.com/a?b=1")}, 8),
		[]string{"->", "https://example.com/a?b=1"})
	if !ok {
		t.Errorf("FormatLines = %s, want ->|https://example.com/a?b=1", got)
	}
}

// TestDocumentReadsAtTheCurrentWidth: the wrapped lines are kept per width.
// Asking again with another width must give the new shape, and asking again
// with the old one must give the old shape - a cache keyed on nothing but
// "already formatted" answers the first width forever.
func TestDocumentReadsAtTheCurrentWidth(t *testing.T) {
	d := NewDocument([][]rune{[]rune("aa bb cc")}, true)
	if n := len(d.Lines(80)); n != 1 {
		t.Fatalf("at 80 columns: %d lines, want 1", n)
	}
	if got, ok := sameLines(d.Lines(3), []string{"aa", "bb", "cc"}); !ok {
		t.Fatalf("at 3 columns: %s, want aa|bb|cc", got)
	}
	if n := len(d.Lines(80)); n != 1 {
		t.Errorf("back at 80 columns: %d lines, want 1 again", n)
	}
}

// TestDocumentWithoutPostProcessIsUntouched: the raw lines come back as they
// went in, at every width.
func TestDocumentWithoutPostProcessIsUntouched(t *testing.T) {
	raw := [][]rune{[]rune("eine sehr lange zeile ohne umbruch")}
	d := NewDocument(raw, false)
	for _, w := range []int{1, 10, 80} {
		got := d.Lines(w)
		if len(got) != 1 || string(got[0]) != string(raw[0]) {
			t.Errorf("width %d: %q, want the raw line", w, lines(got))
		}
	}
}

// TestFormatLinesOfEmptyInputIsOneEmptyLine: a page with no lines still has to
// draw one, or the view has no row to put the cursor on.
func TestFormatLinesOfEmptyInputIsOneEmptyLine(t *testing.T) {
	for _, in := range [][][]rune{nil, {}, {[]rune("")}} {
		got := FormatLines(in, 40)
		if len(got) != 1 || string(got[0]) != "" {
			t.Errorf("FormatLines(%v) = %q, want one empty line", in, lines(got))
		}
	}
	if got := FormatLines(nil, 0); got != nil {
		t.Errorf("FormatLines with no width = %q, want nil", lines(got))
	}
}
