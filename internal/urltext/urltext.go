// Package urltext makes an address readable in the page text.
//
// Two problems, one place. A reference in the Japanese Wikipedia shows the
// address as its link text, and percent-encoding turns 25 Japanese characters
// into more than 200 ASCII ones ("%E6%97%A5" is 日); a screenreader reads that
// as percent, E, six, nine, seven - numbers, not an address. And an address
// that long runs off the side of the window, where a clipped line cannot be read
// at all (measured 2026-12-01, suntoad-7xu).
//
// What this package does not do: it does not touch the href. The address that
// is opened is the real one; only what stands in the text is a readable form of
// it. The line keeps its link, so a shortened address is still followed and
// still copied in full by the tool that uses the link.
package urltext

import (
	"strings"
	"unicode/utf8"

	"github.com/gurucoyote/suntoad/internal/ui/width"
)

// Decode turns percent-encoded UTF-8 back into characters: "%E6%97%A5" becomes
// 日. What cannot be decoded stays as it was - half an address is worse than the
// escape.
func Decode(s string) string {
	if !strings.Contains(s, "%") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if s[i] == '%' && i+2 < len(s) {
			if out, n, ok := escapeAt(s, i); ok {
				b.WriteString(out)
				i += n
				continue
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// escapeAt reads one run of %XX at index i. Multi-byte UTF-8 is decoded as a
// whole sequence, because a single byte of it is not a character; a byte that is
// no UTF-8 start stays escaped.
func escapeAt(s string, i int) (string, int, bool) {
	var raw []byte
	j := i
	for j+2 < len(s) && s[j] == '%' {
		hi, ok1 := unhex(s[j+1])
		lo, ok2 := unhex(s[j+2])
		if !ok1 || !ok2 {
			break
		}
		raw = append(raw, hi<<4|lo)
		j += 3
	}
	if len(raw) == 0 {
		return "", 0, false
	}
	for n := len(raw); n >= 1; n-- {
		if r, size := utf8.DecodeRune(raw[:n]); r != utf8.RuneError && size == n {
			return string(r), n * 3, true
		}
	}
	return "", 0, false
}

func unhex(c byte) (byte, bool) {
	switch {
	case '0' <= c && c <= '9':
		return c - '0', true
	case 'a' <= c && c <= 'f':
		return c - 'a' + 10, true
	case 'A' <= c && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

// Shorten cuts an address to cols columns with an ellipsis in the middle, so
// both ends stay visible: the host says where, the tail says what. An address
// that fits is left alone.
func Shorten(s string, cols int) string {
	if cols <= 0 || width.StringWidth(s) <= cols {
		return s
	}
	const mark = "…"
	room := cols - width.StringWidth(mark)
	if room < 8 {
		// Too narrow for two useful halves: keep the beginning, which names the
		// host.
		return cutRight(s, cols)
	}
	head := room * 2 / 3
	tail := room - head
	return cutRight(s, head) + mark + cutLeft(s, tail)
}

// cutRight keeps the first cols columns of s, without splitting a wide rune.
func cutRight(s string, cols int) string {
	var b strings.Builder
	w := 0
	for _, r := range s {
		rw := width.RuneWidth(r)
		if w+rw > cols {
			break
		}
		b.WriteRune(r)
		w += rw
	}
	return b.String()
}

// cutLeft keeps the last cols columns of s.
func cutLeft(s string, cols int) string {
	rs := []rune(s)
	w := 0
	i := len(rs)
	for i > 0 {
		rw := width.RuneWidth(rs[i-1])
		if w+rw > cols {
			break
		}
		w += rw
		i--
	}
	return string(rs[i:])
}

// Display is what a reader sees in place of the address: decoded, and cut to the
// window with both ends kept.
func Display(s string, cols int) string {
	return Shorten(Decode(s), cols)
}

// IsURL reports whether the whole of s is one address - that is what stands in a
// reference line, and what may be shortened without changing a sentence.
func IsURL(s string) bool {
	t := strings.TrimSpace(s)
	if t == "" || strings.ContainsAny(t, " \t") {
		return false
	}
	return strings.HasPrefix(t, "http://") || strings.HasPrefix(t, "https://")
}
