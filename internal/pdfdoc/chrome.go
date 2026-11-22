package pdfdoc

import (
	"fmt"
	"strings"

	"github.com/go-opentype/opentype"

	"github.com/go-webengine/engine/css"
	"github.com/go-webengine/engine/paint"

	"suntoad/internal/webfonts"
)

// Chrome is what a page carries besides its content: a running title at the
// top and a page number at the bottom.
//
// The two lines are real text, not a picture of it: they are drawn as glyph
// runs like the body, so a reader can find "Seite 3 von 12" by searching, and
// printing on paper says where you are (measured: a 4-page document from the
// browser's own save path carried neither before, 2026-11-19).
type Chrome struct {
	// Header draws the document title at the top of every page.
	Header bool
	// Footer draws "Seite N von M" at the bottom of every page.
	Footer bool
}

// Enabled reports whether anything is to be drawn.
func (c Chrome) Enabled() bool { return c.Header || c.Footer }

// Layout in device pixels, on top of the A4 page: the body keeps clear of the
// two lines instead of running under them.
const (
	chromeTop    = 34.0
	chromeBottom = 26.0
	chromeSize   = 9.0  // px, about 6.75 pt
	chromeInset  = 42.0 // px from the page edge to the first and last character
)

// chromeFont is parsed once: the page number of every page is set in the same
// face as the body, so a document has one look.
func chromeFont() (*opentype.Font, error) {
	book := webfonts.Book()
	if len(book) == 0 || len(book[0].Faces) == 0 {
		return nil, fmt.Errorf("chrome: keine Schrift im Buch")
	}
	f, err := opentype.Parse(book[0].Faces[0].TTF)
	if err != nil {
		return nil, fmt.Errorf("chrome: Schrift nicht lesbar: %w", err)
	}
	return f, nil
}

// textRun turns a string into one glyph run of the given size, and reports its
// width. Shaping is not used: a page number and a title have no ligatures worth
// the machinery, and the body text comes from the engine's own shaper.
func textRun(f *opentype.Font, size float64, text string) (*paint.GlyphRun, float64) {
	face := f.NewFaceAt(size)
	run := &paint.GlyphRun{
		Font: f, Size: size,
		// A grey, not black: the furniture should not compete with the text.
		// The colour has to be set, or the run is transparent and invisible.
		Color:  css.Color{R: 0x55, G: 0x55, B: 0x55, A: 0xff},
		Glyphs: make([]paint.Glyph, 0, len(text)),
	}
	x := 0.0
	for _, r := range text {
		id, ok := f.GlyphIndex(r)
		if !ok {
			// A missing glyph would leave a hole; a space keeps the words apart.
			r = ' '
			id, ok = f.GlyphIndex(r)
			if !ok {
				continue
			}
		}
		run.Glyphs = append(run.Glyphs, paint.Glyph{ID: id, X: x, Text: string(r)})
		x += float64(face.Advance(r))
	}
	return run, x
}

// drawChrome writes the running title and the page number onto one page.
func drawChrome(c *sheet, f *opentype.Font, title string, page, of int, draw Chrome) {
	if draw.Header && title != "" {
		run, _ := textRun(f, chromeSize, title)
		run.X = chromeInset
		run.Y = chromeTop - 12
		c.c.Glyphs(run)
	}
	if draw.Footer {
		label := fmt.Sprintf("Seite %d von %d", page, of)
		run, w := textRun(f, chromeSize, label)
		run.X = (c.width - chromeInset - w) // right-aligned
		run.Y = c.height - chromeBottom + 10
		c.c.Glyphs(run)
	}
}

// ruleWidth is how wide the page is, for the right-aligned footer; kept next to
// the drawing so both use the same number.
func headerText(title string) string { return strings.TrimSpace(title) }
