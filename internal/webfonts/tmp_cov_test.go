package webfonts

import (
	"testing"

	"github.com/go-opentype/opentype"
)

// TestTmpCoverage prints which scripts the book covers. Temporary probe.
func TestTmpCoverage(t *testing.T) {
	f, err := opentype.Parse(Book()[0].Faces[0].TTF)
	if err != nil {
		t.Fatal(err)
	}
	for name, r := range map[string]rune{
		"a": 'a', "ae": 'ä', "ss": 'ß', "cyrillic": 'Ж', "greek": 'Ω',
		"cjk": '冰', "arabic": 'م', "hebrew": 'א', "devanagari": 'क', "thai": 'ก',
	} {
		_, ok := f.GlyphIndex(r)
		t.Logf("%-10s %q covered=%v", name, r, ok)
	}
}
