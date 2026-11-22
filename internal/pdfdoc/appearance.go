package pdfdoc

// The appearance of one field: what a reader draws where the widget sits. The
// writer generates it, so every reader shows the same thing and PDF/UA has a
// font to point at (suntoad-cfa).

import (
	"fmt"
	"strings"

	"github.com/go-opentype/opentype"
	"github.com/go-pdfkit/pdfkit"

	"suntoad/textlayer"
)

// fieldPadding is the gap between the box and its text, in points.
const fieldPadding = 3.0

// fieldAppearance draws the field's box and its value.
func fieldAppearance(doc *pdfkit.Document, ff *formFont, f textlayer.Field, w, h float64) *pdfkit.RawObject {
	var c strings.Builder
	// A field is white with a thin grey frame: it has to be visible on paper.
	fmt.Fprintf(&c, "q 1 1 1 rg 0 0 %.2f %.2f re f Q\n", w, h)
	fmt.Fprintf(&c, "q 0.5 w 0.45 0.45 0.45 RG 0.25 0.25 %.2f %.2f re S Q\n", w-0.5, h-0.5)

	switch f.Kind {
	case "checkbox":
		if f.Checked {
			drawTick(&c, w, h)
		}
	case "radio":
		drawRadio(&c, w, h, f.Checked)
	default:
		drawValue(&c, ff, f, w, h)
	}

	s := pdfkit.NewRawStream([]byte(c.String()))
	s.SetDict("Type", pdfkit.RawName("XObject"))
	s.SetDict("Subtype", pdfkit.RawName("Form"))
	s.SetDict("BBox", []any{0.0, 0.0, w, h})
	if f.Kind != "checkbox" && f.Kind != "radio" {
		res := pdfkit.NewRawDict()
		font := pdfkit.NewRawDict()
		font.Set(ff.name, ff.ref)
		res.Set("Font", font)
		s.SetDict("Resources", res)
	}
	return s
}

// drawValue sets the value into the box, wrapped at the box width and cut off
// below the last line that fits. A textarea keeps its line breaks.
func drawValue(c *strings.Builder, ff *formFont, f textlayer.Field, w, h float64) {
	size := fieldFontSize
	inner := w - 2*fieldPadding
	value := f.Value
	if f.Kind == "password" && value != "" {
		value = strings.Repeat("*", len([]rune(value)))
	}
	var paras []string
	if f.Kind == "textarea" {
		paras = strings.Split(strings.ReplaceAll(value, "\r\n", "\n"), "\n")
	} else {
		paras = strings.Split(value, "\n")
	}
	lines := wrapLines(ff.font, size, paras, inner)

	// A field one line high has no room for a second: the rest is cut, which is
	// what the box does anyway.
	lineH := size * 1.25
	maxLines := int((h - 2*fieldPadding) / lineH)
	if maxLines < 1 {
		maxLines = 1
	}
	if len(lines) > maxLines {
		lines = lines[:maxLines]
	}

	fmt.Fprintf(c, "BT 0 g /%s %.2f Tf\n", ff.name, size)
	ascent := ff.ascent(size)
	for i, line := range lines {
		y := h - fieldPadding - ascent - float64(i)*lineH
		fmt.Fprintf(c, "1 0 0 1 %.2f %.2f Tm (%s) Tj\n", fieldPadding, y, escapeText(winAnsiBytes(line)))
	}
	c.WriteString("ET\n")
}

// wrapLines breaks the text at spaces so it fits the width, and keeps a word
// that is wider than the box on a line of its own rather than dropping it.
func wrapLines(f *opentype.Font, size float64, paras []string, width float64) []string {
	var out []string
	for _, para := range paras {
		words := strings.Fields(para)
		if len(words) == 0 {
			out = append(out, "")
			continue
		}
		line := words[0]
		for _, word := range words[1:] {
			if textWidth(f, size, line+" "+word) <= width {
				line += " " + word
				continue
			}
			out = append(out, line)
			line = word
		}
		out = append(out, line)
	}
	return out
}

// textWidth measures a line in points, the way the appearance stream will draw
// it: one width per WinAnsi code, no kerning.
func textWidth(f *opentype.Font, size float64, s string) float64 {
	upem := float64(f.UnitsPerEm())
	total := 0.0
	for _, r := range winAnsiBytes(s) {
		rr, ok := winAnsiRune(byte(r))
		if !ok {
			rr = '?'
		}
		gid, ok := f.GlyphIndex(rr)
		if !ok {
			gid, _ = f.GlyphIndex(' ')
		}
		total += float64(f.GlyphAdvance(gid)) / upem * size
	}
	return total
}

// drawTick marks a checked box with two strokes, not a glyph: ZapfDingbats would
// have to be embedded for one character (it was the second unembedded font).
func drawTick(c *strings.Builder, w, h float64) {
	fmt.Fprintf(c, "q 0.9 w 0 0 0 RG 1 0 0 1 0 0 cm ")
	fmt.Fprintf(c, "%.2f %.2f m %.2f %.2f l %.2f %.2f l S Q\n",
		w*0.22, h*0.50, w*0.42, h*0.25, w*0.78, h*0.75)
}

// drawRadio is a circle, filled when chosen.
func drawRadio(c *strings.Builder, w, h float64, on bool) {
	r := w * 0.45
	if h*0.45 < r {
		r = h * 0.45
	}
	cx, cy := w/2, h/2
	k := r * 0.5523
	fmt.Fprintf(c, "q 0.6 w 0 0 0 RG 1 1 1 rg %.2f %.2f m ", cx+r, cy)
	fmt.Fprintf(c, "%.2f %.2f %.2f %.2f %.2f %.2f c ", cx+r, cy+k, cx+k, cy+r, cx, cy+r)
	fmt.Fprintf(c, "%.2f %.2f %.2f %.2f %.2f %.2f c ", cx-k, cy+r, cx-r, cy+k, cx-r, cy)
	fmt.Fprintf(c, "%.2f %.2f %.2f %.2f %.2f %.2f c ", cx-r, cy-k, cx-k, cy-r, cx, cy-r)
	fmt.Fprintf(c, "%.2f %.2f %.2f %.2f %.2f %.2f c B Q\n", cx+k, cy-r, cx+r, cy-k, cx+r, cy)
	if on {
		r2 := r * 0.5
		k2 := r2 * 0.5523
		fmt.Fprintf(c, "q 0 0 0 rg %.2f %.2f m ", cx+r2, cy)
		fmt.Fprintf(c, "%.2f %.2f %.2f %.2f %.2f %.2f c ", cx+r2, cy+k2, cx+k2, cy+r2, cx, cy+r2)
		fmt.Fprintf(c, "%.2f %.2f %.2f %.2f %.2f %.2f c ", cx-k2, cy+r2, cx-r2, cy+k2, cx-r2, cy)
		fmt.Fprintf(c, "%.2f %.2f %.2f %.2f %.2f %.2f c ", cx-r2, cy-k2, cx-k2, cy-r2, cx, cy-r2)
		fmt.Fprintf(c, "%.2f %.2f %.2f %.2f %.2f %.2f c f Q\n", cx+k2, cy-r2, cx+r2, cy-k2, cx+r2, cy)
	}
}
