package textpdf

// Which face writes which characters.
//
// The embedded face (Lora) carries Latin, Greek and Cyrillic. Everything else
// comes from a second face, fetched only when a character needs it - and only
// for the characters that need it: a German line with one Chinese character stays
// German type except for that one character. Switching the whole line would
// change the look of everything beside the gap, which is not the fault the
// character has (suntoad-dkj).
//
// The text layer is invisible, so nothing of this shows on the page - the page is
// the picture. It matters where the text is shown for checking (Visible) and
// where a reader takes the text and its spacing.

import (
	"fmt"
	"sort"
	"strings"

	"github.com/go-opentype/opentype"
	"github.com/go-pdfkit/pdfkit"

	"github.com/gurucoyote/suntoad/internal/webfonts"
)

// face is one loaded font program with what is needed to use it: the writer's
// handle, the character map, and the advances for placing runs after each other.
type face struct {
	name   string
	font   *pdfkit.Font
	ot     *opentype.Font
	otFace *opentype.Face
	cover  coverFunc
	// rtl marks a face whose script reads right to left. Its characters are
	// placed in visual order and the reader mirrors them back: written in
	// logical order the extraction comes out reversed, which is how Arabic and
	// Hebrew first arrived.
	rtl bool
}

// coverFunc says whether a face has a glyph for a character.
type coverFunc func(rune) bool

// faceSet is the embedded face plus whatever fallbacks a document has asked for.
type faceSet struct {
	primary *face
	ask     func(missing []rune) (ttf []byte, label string, err error)
	loaded  map[string]*face
	// failed remembers scripts whose face could not be had, so a thousand
	// characters do not trigger a thousand downloads.
	failed map[string]bool
}

// run is a piece of a line that one face writes.
type run struct {
	text string
	f    *face
}

func newFaceSet(ask func([]rune) ([]byte, string, error)) (*faceSet, error) {
	f, err := loadFace(webfonts.SansName, webfonts.Book()[0].Faces[0].TTF)
	if err != nil {
		return nil, err
	}
	return &faceSet{primary: f, ask: ask, loaded: map[string]*face{}, failed: map[string]bool{}}, nil
}

// loadFace reads a font program for writing and for measuring.
func loadFace(name string, ttf []byte) (*face, error) {
	font, err := pdfkit.LoadFont(ttf)
	if err != nil {
		return nil, fmt.Errorf("text layer: font %s not readable: %w", name, err)
	}
	ot, err := opentype.Parse(ttf)
	if err != nil {
		return nil, fmt.Errorf("text layer: the character map of %s is not readable: %w", name, err)
	}
	return &face{name: name, font: font, ot: ot, otFace: ot.NewFaceAt(12), cover: func(r rune) bool {
		_, ok := ot.GlyphIndex(r)
		return ok
	}}, nil
}

// runs cuts a line into the pieces each face writes. A character no face carries
// is dropped and named in the report.
func (s *faceSet) runs(line string, report *Report) ([]run, error) {
	var out []run
	var buf strings.Builder
	var current *face
	flush := func() {
		if buf.Len() > 0 && current != nil {
			out = append(out, run{text: buf.String(), f: current})
			buf.Reset()
		}
	}
	for _, r := range line {
		f, err := s.faceFor(r, report)
		if err != nil {
			return nil, err
		}
		if f == nil {
			// No face carries it: it is left out, and said so.
			report.Missing[r]++
			continue
		}
		if f != current {
			flush()
			current = f
		}
		buf.WriteRune(r)
		report.Written++
	}
	flush()
	for i := range out {
		if out[i].f.rtl {
			out[i].text = reverse(out[i].text)
		}
	}
	return out, nil
}

// reverse turns the characters of a text around, without touching their order
// inside a multi-byte rune.
func reverse(text string) string {
	rs := []rune(text)
	for i, j := 0, len(rs)-1; i < j; i, j = i+1, j-1 {
		rs[i], rs[j] = rs[j], rs[i]
	}
	return string(rs)
}

// faceFor is the face that writes one character.
func (s *faceSet) faceFor(r rune, report *Report) (*face, error) {
	if s.primary.cover(r) {
		return s.primary, nil
	}
	script := scriptOf(r)
	if script == "" {
		return nil, nil
	}
	if f, ok := s.loaded[script]; ok {
		if f.cover(r) {
			return f, nil
		}
		return nil, nil
	}
	if s.failed[script] || s.ask == nil {
		return nil, nil
	}
	ttf, label, err := s.ask([]rune{r})
	if err != nil {
		s.failed[script] = true
		return nil, err
	}
	f, err := loadFace(label, ttf)
	if err == nil {
		f.rtl = isRTL(script)
	}
	if err != nil {
		s.failed[script] = true
		return nil, err
	}
	s.loaded[script] = f
	report.Faces = append(report.Faces, label)
	sort.Strings(report.Faces)
	if !f.cover(r) {
		return nil, nil
	}
	return f, nil
}

// isRTL says whether a script reads right to left.
func isRTL(script string) bool { return script == "arabic" || script == "hebrew" }

// width is how wide a text is in points at this size, from the font's own
// advances - a run that follows another starts where the first one ends.
func (f *face) width(text string, size float64) float64 {
	upm := float64(f.ot.UnitsPerEm())
	if upm == 0 {
		return 0
	}
	var units float64
	for _, r := range text {
		gid, ok := f.ot.GlyphIndex(r)
		if !ok {
			continue
		}
		// AdvanceIndexUnits is in font units, so the em has to be divided out
		// and the size multiplied in.
		units += f.otFace.AdvanceIndexUnits(gid)
	}
	return units / upm * size
}

// scriptOf is the script a character belongs to, as far as the fallback faces
// are concerned. Kept here so textpdf needs no knowledge of the model folder.
var scriptOf = webfonts.ScriptOf
