package width

import "github.com/mattn/go-runewidth"

func RuneWidth(r rune) int {
	return runewidth.RuneWidth(r)
}

func StringWidth(s string) int {
	return runewidth.StringWidth(s)
}

func SliceWidth(rs []rune) int {
	width := 0
	for _, r := range rs {
		width += runewidth.RuneWidth(r)
	}
	return width
}

func TrimToWidth(rs []rune, maxWidth int) []rune {
	if maxWidth <= 0 || len(rs) == 0 {
		return nil
	}
	width := 0
	end := 0
	for end < len(rs) {
		w := runewidth.RuneWidth(rs[end])
		if width+w > maxWidth {
			break
		}
		width += w
		end++
	}
	return rs[:end]
}

func PadOrTrim(s string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	rs := []rune(s)
	rs = TrimToWidth(rs, maxWidth)
	width := SliceWidth(rs)
	if width < maxWidth {
		pad := make([]rune, maxWidth-width)
		for i := range pad {
			pad[i] = ' '
		}
		rs = append(rs, pad...)
	}
	return string(rs)
}
