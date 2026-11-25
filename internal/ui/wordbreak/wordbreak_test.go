package wordbreak

import "testing"

func TestIsWordRune(t *testing.T) {
	words := []rune{'a', 'Z', '7', 'ä', 'ß'}
	for _, r := range words {
		if !IsWordRune(r) {
			t.Errorf("%q should be a word rune", r)
		}
	}
	separators := []rune{' ', ':', '-', '_', '.', '/', '\\', '\t'}
	for _, r := range separators {
		if IsWordRune(r) {
			t.Errorf("%q should not be a word rune", r)
		}
	}
}
