package pdfdoc

// The appearances a form field carries (suntoad-cfa): the writer draws the
// value itself instead of asking the reader to. Stage 1 left that to
// /NeedAppearances, which costs nothing and works - but PDF/UA does not accept
// it (veraPDF named the unembedded /DR fonts, rules 7.21.4.1-1 and 7.21.7-1),
// and a field without an appearance is drawn differently in every reader.
//
// One font is embedded for the whole document, the same face the body uses
// (Lora), as a full TrueType program with its descriptor and a ToUnicode map.
// The file grows by the font - the text stays findable and copyable, which a
// picture of the text would not be.

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"strings"

	"github.com/go-opentype/opentype"
	"github.com/go-pdfkit/pdfkit"

	"suntoad/internal/webfonts"
)

// fieldFontSize is what a field's text is set in, in points.
const fieldFontSize = 10.0

// formFont is the font the fields are drawn with: parsed once per document,
// embedded once per document.
type formFont struct {
	font *opentype.Font
	ref  pdfkit.RawRef // the /Font dictionary
	name string        // the resource name inside an appearance's /Resources
}

// ascent is the face's height above the baseline at that size, in points.
func (ff *formFont) ascent(size float64) float64 {
	return float64(ff.font.Ascent()) / float64(ff.font.UnitsPerEm()) * size
}

// newFormFont embeds the body's regular face and returns the /DR entries for it.
func newFormFont(doc *pdfkit.Document) (*formFont, error) {
	book := webfonts.Book()
	if len(book) == 0 || len(book[0].Faces) == 0 {
		return nil, fmt.Errorf("form font: keine Schrift im Buch")
	}
	data := book[0].Faces[0].TTF
	f, err := opentype.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("form font: Schrift nicht lesbar: %w", err)
	}
	ff := &formFont{font: f, name: "F1"}

	// The program itself, compressed by us: the document is written
	// uncompressed so its structure stays readable, and a font in the clear
	// would be a third of the file.
	program, err := deflateStream(data)
	if err != nil {
		return nil, err
	}
	program.SetDict("Type", pdfkit.RawName("FontFile2"))
	// Length1 is the uncompressed size; a reader needs it to rebuild the face.
	program.SetDict("Length1", len(data))
	programRef := doc.AddRawObject(program)

	upem := float64(f.UnitsPerEm())
	xMin, yMin, xMax, yMax := f.FontBBox()
	scale := 1000.0 / upem
	fontName := "Lora-Regular"

	desc := pdfkit.NewRawDict()
	desc.Set("Type", pdfkit.RawName("FontDescriptor"))
	desc.Set("FontName", pdfkit.RawName(fontName))
	// Flags: symbolic would hide the encoding; 32 is nonsymbolic, and italic
	// and serif are read from the face.
	flags := 32
	if f.IsItalic() {
		flags |= 64
	}
	desc.Set("Flags", flags)
	desc.Set("FontBBox", []any{
		float64(xMin) * scale, float64(yMin) * scale,
		float64(xMax) * scale, float64(yMax) * scale,
	})
	desc.Set("ItalicAngle", f.ItalicAngle())
	desc.Set("Ascent", float64(f.Ascent())*scale)
	desc.Set("Descent", float64(f.Descent())*scale)
	desc.Set("CapHeight", float64(f.CapHeight())*scale)
	// StemV has no reading in a TrueType face; 80 is what writers put there for
	// a regular weight, and nothing depends on it for display.
	desc.Set("StemV", 80)
	desc.Set("FontFile2", programRef)
	descRef := doc.AddRawObject(desc)

	widths := pdfkit.NewRawArray()
	for code := 32; code <= 255; code++ {
		widths.Append(advanceWidth(f, rune(code), scale))
	}

	fontDict := pdfkit.NewRawDict()
	fontDict.Set("Type", pdfkit.RawName("Font"))
	fontDict.Set("Subtype", pdfkit.RawName("TrueType"))
	fontDict.Set("BaseFont", pdfkit.RawName(fontName))
	fontDict.Set("FirstChar", 32)
	fontDict.Set("LastChar", 255)
	fontDict.Set("Widths", widths)
	fontDict.Set("Encoding", pdfkit.RawName("WinAnsiEncoding"))
	fontDict.Set("FontDescriptor", descRef)

	// The map stays in the clear: it is a few kilobytes, and a reader (and a
	// test) can see which codes mean which letters without unpacking a stream.
	fontDict.Set("ToUnicode", doc.AddRawObject(pdfkit.NewRawStream([]byte(toUnicodeCMap(fontName)))))

	ff.ref = doc.AddRawObject(fontDict)
	return ff, nil
}

// advanceWidth is one character's width in 1/1000 of the em, as /Widths wants
// it. A character the face does not have gets the width of a space, so the
// array keeps 224 entries whatever the coverage.
func advanceWidth(f *opentype.Font, r rune, scale float64) float64 {
	gid, ok := f.GlyphIndex(r)
	if !ok {
		if r == ' ' {
			return 250
		}
		gid, ok = f.GlyphIndex(' ')
		if !ok {
			return 500
		}
	}
	return float64(f.GlyphAdvance(gid)) * scale
}

// deflateStream packs bytes as a /FlateDecode stream, which every reader
// understands and which keeps an embedded font out of the way.
func deflateStream(data []byte) (*pdfkit.RawObject, error) {
	var buf bytes.Buffer
	// zlib, not raw deflate: /FlateDecode is the wrapped form (RFC 1950), and a
	// reader refuses the bare stream - veraPDF said "Can't parse font program".
	w, err := zlib.NewWriterLevel(&buf, zlib.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(data); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	s := pdfkit.NewRawStream(buf.Bytes())
	s.SetDict("Filter", pdfkit.RawName("FlateDecode"))
	return s, nil
}

// toUnicodeCMap maps the WinAnsi byte codes back to Unicode, so a value can be
// searched and copied out of a field (PDF/UA 7.21.7-1).
func toUnicodeCMap(fontName string) string {
	var b strings.Builder
	// The comment names the map: pdfkit writes its own ToUnicode maps for the
	// body fonts, so a test needs a mark of its own (a PostScript comment is
	// legal inside a CMap).
	b.WriteString("% suntoad: field appearances\n")
	b.WriteString("/CIDInit /ProcSet findresource begin\n12 dict begin\nbegincmap\n")
	b.WriteString("/CIDSystemInfo << /Registry (Adobe) /Ordering (UCS) /Supplement 0 >> def\n")
	b.WriteString("/CMapName /Adobe-Identity-UCS def\n/CMapType 2 def\n")
	b.WriteString("1 begincodespacerange\n<00> <FF>\nendcodespacerange\n")
	// 100 entries per block is the format's limit.
	for start := 32; start <= 255; start += 100 {
		end := start + 99
		if end > 255 {
			end = 255
		}
		fmt.Fprintf(&b, "%d beginbfchar\n", end-start+1)
		for code := start; code <= end; code++ {
			r, ok := winAnsiRune(byte(code))
			if !ok {
				r = '?'
			}
			fmt.Fprintf(&b, "<%02X> <%04X>\n", code, r)
		}
		b.WriteString("endbfchar\n")
	}
	b.WriteString("endcmap\nCMapName currentdict /CMap defineresource pop\nend\nend\n")
	_ = fontName
	return b.String()
}

// winAnsiRune is the Unicode value of a WinAnsiEncoding byte, for the range a
// form value can plausibly hold: Latin-1, with the quotes and dashes the
// encoding puts in the 0x80-0x9F band.
func winAnsiRune(code byte) (rune, bool) {
	switch code {
	case 0x80:
		return 0x20AC, true // euro
	case 0x82:
		return 0x201A, true
	case 0x84:
		return 0x201E, true
	case 0x85:
		return 0x2026, true
	case 0x86:
		return 0x2020, true
	case 0x87:
		return 0x2021, true
	case 0x8B:
		return 0x2039, true
	case 0x91:
		return 0x2018, true
	case 0x92:
		return 0x2019, true
	case 0x93:
		return 0x201C, true
	case 0x94:
		return 0x201D, true
	case 0x95:
		return 0x2022, true
	case 0x96:
		return 0x2013, true
	case 0x97:
		return 0x2014, true
	case 0x99:
		return 0x2122, true
	case 0x9B:
		return 0x203A, true
	}
	if code >= 32 && code < 127 {
		return rune(code), true
	}
	if code >= 0xA0 {
		return rune(code), true // Latin-1 is the same in WinAnsi
	}
	return 0, false
}

// winAnsiBytes encodes a value for a content stream: the codes of
// WinAnsiEncoding, with '?' for anything the encoding cannot carry.
func winAnsiBytes(s string) string {
	var b strings.Builder
	for _, r := range s {
		code, ok := winAnsiCode(r)
		if !ok {
			b.WriteByte('?')
			continue
		}
		b.WriteByte(code)
	}
	return b.String()
}

// winAnsiCode is the reverse of winAnsiRune.
func winAnsiCode(r rune) (byte, bool) {
	switch r {
	case 0x20AC:
		return 0x80, true
	case 0x201A:
		return 0x82, true
	case 0x201E:
		return 0x84, true
	case 0x2026:
		return 0x85, true
	case 0x2020:
		return 0x86, true
	case 0x2021:
		return 0x87, true
	case 0x2039:
		return 0x8B, true
	case 0x2018:
		return 0x91, true
	case 0x2019:
		return 0x92, true
	case 0x201C:
		return 0x93, true
	case 0x201D:
		return 0x94, true
	case 0x2022:
		return 0x95, true
	case 0x2013:
		return 0x96, true
	case 0x2014:
		return 0x97, true
	case 0x2122:
		return 0x99, true
	case 0x203A:
		return 0x9B, true
	}
	if r >= 32 && r < 127 {
		return byte(r), true
	}
	if r >= 0xA0 && r <= 0xFF {
		return byte(r), true
	}
	return 0, false
}

// escapeText protects the characters a PDF string cannot carry raw.
func escapeText(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `(`, `\(`, `)`, `\)`, "\r", "", "\n", " ")
	return r.Replace(s)
}
