// Package wordbreak decides what counts as a word.
//
// The same rule holds in the prompt line and in the text buffer so Ctrl-W
// splits in both places the same way: letters and digits belong to a word,
// everything else separates. "12:30" is "12", ":" and "30" - the way Windows
// programs count words. It came from /root/vannevar (internal/ui/wordbreak).
package wordbreak

import "unicode"

// IsWordRune reports whether r belongs to a word.
func IsWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}
