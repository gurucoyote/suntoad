package urltext

import (
	"strings"
	"testing"

	"github.com/gurucoyote/suntoad/internal/ui/width"
)

// TestDecodeTurnsJapaneseBackIntoCharacters: the case from the Japanese
// Wikipedia - 25 characters became more than 200, and a screenreader read them
// as percent, E, six, nine, seven.
func TestDecodeTurnsJapaneseBackIntoCharacters(t *testing.T) {
	in := "https://kotobank.jp/word/%E6%97%A5%E7%B1%B3%E5%AE%89%E5%85%A8%E4%BF%9D%E9%9A%9C%E6%9D%A1%E7%B4%84"
	want := "https://kotobank.jp/word/日米安全保障条約"
	if got := Decode(in); got != want {
		t.Fatalf("Decode() = %q, want %q", got, want)
	}
}

// TestDecodeKeepsWhatItCannotRead: half an address is worse than the escape.
func TestDecodeKeepsWhatItCannotRead(t *testing.T) {
	for in, want := range map[string]string{
		"https://example.com/a%2Fb":     "https://example.com/a/b", // %2F is valid UTF-8
		"https://example.com/%ZZ":       "https://example.com/%ZZ",
		"https://example.com/%E6%97":    "https://example.com/%E6%97", // truncated sequence
		"https://example.com/plain":     "https://example.com/plain",
		"https://example.com/?q=a%20b":  "https://example.com/?q=a b",
		"https://example.com/%E6%97%A5": "https://example.com/日",
	} {
		if got := Decode(in); got != want {
			t.Errorf("Decode(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestShortenKeepsBothEnds: the host says where, the tail says what, the middle
// goes.
func TestShortenKeepsBothEnds(t *testing.T) {
	long := "https://www.shugiin.go.jp/internet/itdb_annai.nsf/html/statics/shiryo/r4annualreport_2-2-4.pdf"
	got := Shorten(long, 40)
	if w := width.StringWidth(got); w > 40 {
		t.Fatalf("shortened to %d columns: %q", w, got)
	}
	if !strings.HasPrefix(got, "https://www.shugiin.go.jp/") {
		t.Fatalf("the host is gone: %q", got)
	}
	if !strings.HasSuffix(got, ".pdf") {
		t.Fatalf("the tail is gone: %q", got)
	}
	if !strings.Contains(got, "…") {
		t.Fatalf("no ellipsis: %q", got)
	}
}

// TestShortenLeavesWhatFits: an address that fits is not touched, and nothing is
// cut in the middle of a wide rune.
func TestShortenLeavesWhatFits(t *testing.T) {
	short := "https://example.com/a"
	if got := Shorten(short, 80); got != short {
		t.Fatalf("Shorten() = %q", got)
	}
	wide := "https://example.com/" + strings.Repeat("日", 60)
	for _, cols := range []int{20, 41, 80} {
		got := Shorten(wide, cols)
		if w := width.StringWidth(got); w > cols {
			t.Fatalf("cols %d: %d columns: %q", cols, w, got)
		}
		if strings.Contains(got, "\uFFFD") {
			t.Fatalf("cols %d: a rune was split: %q", cols, got)
		}
	}
}

// TestIsURL: only a line that is one address is an address.
func TestIsURL(t *testing.T) {
	yes := []string{"https://a.example/x", "http://a.example/", "  https://a.example/x  "}
	no := []string{"", "siehe https://a.example/x", "https://a.example/x und mehr", "a.example/x"}
	for _, s := range yes {
		if !IsURL(s) {
			t.Errorf("IsURL(%q) = false", s)
		}
	}
	for _, s := range no {
		if IsURL(s) {
			t.Errorf("IsURL(%q) = true", s)
		}
	}
}

// TestDisplayIsTheWholeDeal: decoded, then cut to the window.
func TestDisplayIsTheWholeDeal(t *testing.T) {
	in := "https://kotobank.jp/word/%E6%97%A5%E7%B1%B3%E5%AE%89%E5%85%A8%E4%BF%9D%E9%9A%9C%E6%9D%A1%E7%B4%84"
	got := Display(in, 30)
	if w := width.StringWidth(got); w > 30 {
		t.Fatalf("%d columns: %q", w, got)
	}
	if strings.Contains(got, "%E6") {
		t.Fatalf("still percent-encoded: %q", got)
	}
}
