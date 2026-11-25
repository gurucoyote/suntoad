package width

import "testing"

// TestWidthsAreDisplayColumns pins what "width" means in this package: one
// column for a normal rune, one for an umlaut, two for a CJK character. A
// terminal draws columns, so counting runes lies exactly where the screen
// breaks - and a broken right edge is what a screenreader user hears as
// mangled text.
func TestWidthsAreDisplayColumns(t *testing.T) {
	cases := []struct {
		s    string
		want int
	}{
		{"", 0},
		{"abc", 3},
		{"äöü", 3},
		{"日本語", 6},
		{"aä日", 4},
	}
	for _, c := range cases {
		if got := StringWidth(c.s); got != c.want {
			t.Errorf("StringWidth(%q) = %d, want %d columns", c.s, got, c.want)
		}
	}
	if got := RuneWidth('日'); got != 2 {
		t.Errorf("RuneWidth('日') = %d, want 2", got)
	}
}

// TestTrimToWidthNeverSplitsAWideRune: at three columns the CJK character
// does not fit, and half a glyph is not a partial line but a broken screen -
// so it is dropped, not cut.
func TestTrimToWidthNeverSplitsAWideRune(t *testing.T) {
	cases := []struct {
		in   string
		max  int
		want string
	}{
		{"aä日x", 3, "aä"},
		{"aä日x", 4, "aä日"},
		{"aä日x", 10, "aä日x"},
		{"日本語", 5, "日本"},
		{"abcdef", 3, "abc"},
		{"abcdef", 6, "abcdef"},
	}
	for _, c := range cases {
		if got := string(TrimToWidth([]rune(c.in), c.max)); got != c.want {
			t.Errorf("TrimToWidth(%q, %d) = %q, want %q", c.in, c.max, got, c.want)
		}
	}
	if got := TrimToWidth([]rune("abc"), 0); got != nil {
		t.Errorf("TrimToWidth at width 0 = %q, want nil", string(got))
	}
	if got := TrimToWidth(nil, 5); got != nil {
		t.Errorf("TrimToWidth of nothing = %q, want nil", string(got))
	}
}

// TestPadOrTrimFillsToExactColumns: the result is exactly maxWidth columns
// wide, measured in what the terminal draws, not in runes.
func TestPadOrTrimFillsToExactColumns(t *testing.T) {
	cases := []struct {
		in   string
		max  int
		want string
	}{
		{"abc", 5, "abc  "},
		{"abcdef", 3, "abc"},
		{"日", 4, "日  "}, // two columns drawn, two spaces owed
		{"aä日", 4, "aä日"},
	}
	for _, c := range cases {
		got := PadOrTrim(c.in, c.max)
		if got != c.want {
			t.Errorf("PadOrTrim(%q, %d) = %q, want %q", c.in, c.max, got, c.want)
		}
		// The claim is about columns, so measure it the way the screen does.
		if w := StringWidth(got); w != c.max {
			t.Errorf("PadOrTrim(%q, %d) is %d columns wide, want %d", c.in, c.max, w, c.max)
		}
	}
	for _, bad := range []int{0, -1} {
		if got := PadOrTrim("abc", bad); got != "" {
			t.Errorf("PadOrTrim(_, %d) = %q, want empty", bad, got)
		}
	}
}
