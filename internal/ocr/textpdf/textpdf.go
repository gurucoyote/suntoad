package textpdf

// A PDF with a text layer under the picture.
//
// A scanned page has no text, and a reader cannot search or listen to a
// picture. This package puts the recognised lines back into the page as
// invisible text: the page looks like the scan, and a reader finds the words
// where the picture shows them.
//
// The text is set with pdfkit, the writer this repository already uses: an
// embedded font with a ToUnicode map, so the words come out as characters and
// not as glyph numbers. There is no tagging and no claim of PDF/UA here - the
// structure of a scanned page is not known, and inventing one would be worse
// than saying nothing.

import (
	"bytes"
	"fmt"
	"image"
	"io"
	"sort"
	"strings"

	"github.com/go-opentype/opentype"

	"github.com/go-pdfkit/pdfkit"

	"suntoad/internal/ocr/blocks"
	"suntoad/internal/webfonts"
)

// Options says how the page is made.
type Options struct {
	// DPI is the resolution the picture was rastered at. The page keeps the
	// picture's pixel size at that resolution, so a page is the same size as
	// the paper it came from.
	DPI float64
	// Visible draws the text where it stands, for checking the placement. The
	// default is the invisible layer a reader needs.
	Visible bool
	// Fallback hands over a second face for the scripts the embedded one does
	// not cover, as bytes. It is asked for only when a line needs it, so the
	// download behind it happens when there is a reason and not before. Nil
	// means: no second face, report the gap.
	Fallback func() ([]byte, error)
}

// Default options: 300 dots per inch is what a scanner gives, and the text
// stays invisible.
func DefaultOptions() Options { return Options{DPI: 300} }

// Report says what became of the recognised text. A font has glyphs for the
// scripts it covers, and a character it has no glyph for cannot be written - the
// reader would then lose it without a word, which is the worst way to lose it
// (suntoad-dkj). So the writer counts what it could not write.
type Report struct {
	Written int
	Missing map[rune]int // character -> how often it appeared
	// Switched counts the lines written with the fallback face because the
	// embedded one had no glyph for a character in them.
	Switched int
	// Fallback names the face that was used, empty when none was.
	Fallback string
}

// MissingTotal is how many characters were left out.
func (r Report) MissingTotal() int {
	n := 0
	for _, c := range r.Missing {
		n += c
	}
	return n
}

// MissingRunes lists the characters that were left out, in order, so a message
// can name them instead of saying "something".
func (r Report) MissingRunes() []rune {
	out := make([]rune, 0, len(r.Missing))
	for r := range r.Missing {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// String names the gap in one line, empty when there is none.
func (r Report) String() string {
	if r.MissingTotal() == 0 {
		return ""
	}
	return fmt.Sprintf("%d character(s) had no glyph in the font and are not in the text layer: %s",
		r.MissingTotal(), string(r.MissingRunes()))
}

// Page is one sheet: the picture and the text recognised on it.
type Page struct {
	Image  image.Image
	Blocks []blocks.Block
}

// Build writes a single sheet. The pages of a scanned document go through
// Write, which puts them in one file.
func Build(img image.Image, b []blocks.Block, opts Options) ([]byte, Report, error) {
	var out bytes.Buffer
	report, err := Write(&out, []Page{{Image: img, Blocks: b}}, opts)
	if err != nil {
		return nil, report, err
	}
	return out.Bytes(), report, nil
}

// Write writes the pages in the order given, one sheet each, and says which
// characters the font could not carry.
func Write(w io.Writer, pages []Page, opts Options) (Report, error) {
	report := Report{Missing: map[rune]int{}}
	if len(pages) == 0 {
		return report, fmt.Errorf("text layer: no page to write")
	}
	if opts.DPI <= 0 {
		opts.DPI = 300
	}
	scale := 72.0 / opts.DPI
	doc := pdfkit.New(pdfkit.Options{Producer: "suntoad", Compress: true})
	faces, err := newFaces(opts.Fallback)
	if err != nil {
		return report, err
	}
	for i, p := range pages {
		bounds := p.Image.Bounds()
		w, h := bounds.Dx(), bounds.Dy()
		if w == 0 || h == 0 {
			return report, fmt.Errorf("text layer: page %d has no size", i+1)
		}
		page := doc.AddPage(pdfkit.PageSize{Width: float64(w) * scale, Height: float64(h) * scale})
		page.DrawImage(p.Image, pdfkit.Rect{Width: float64(w) * scale, Height: float64(h) * scale})
		for _, block := range p.Blocks {
			if err := writeBlock(page, faces, block, h, scale, opts.Visible, &report); err != nil {
				return report, err
			}
		}
	}
	if err := doc.Write(w); err != nil {
		return report, err
	}
	return report, nil
}

// writeBlock puts a block's lines where the picture has them. A block that was
// read rotated is drawn rotated around its own centre: a reader that takes the
// text without the picture should still get it in reading order.
func writeBlock(page *pdfkit.Page, faces *faceSet, b blocks.Block, h int, scale float64, visible bool, report *Report) error {
	boxes := b.LineBoxes()
	for i, line := range b.Lines {
		if line == "" {
			continue
		}
		font, line, err := faces.pick(line, report)
		if err != nil {
			return err
		}
		if line == "" {
			continue
		}
		box := b.Box
		if i < len(boxes) {
			box = boxes[i]
		}
		size := lineSize(box, scale, b.Rotation)
		x, y, angle := anchor(box, h, scale, size, b.Rotation)

		page.Save()
		if angle != 0 {
			// The line is drawn along its own direction: the origin moves to the
			// corner the text starts from, then the frame turns. Turning around
			// the page instead puts the words beside the page, and a reader finds
			// nothing there - that is how the first version lost exactly the
			// lines read sideways and upside down.
			page.Translate(x, y)
			page.Rotate(angle)
			x, y = 0, 0
		}
		page.SetFont(font, size)
		if !visible {
			// Character rendering mode 3: the text is there and is not drawn.
			page.SetRenderMode(3)
		}
		// A line that does not fit its box is squeezed by the reader; nothing
		// here stretches it, because the box came from the same recognition.
		_ = page.Text(x, y, line)
		page.Restore()
	}
	return nil
}

// faceSet is the embedded face plus, when a line needs it, the fallback. The two
// are tried per line and not per character: a line that is written whole in one
// face keeps its spacing, and a fallback face that covers Latin as well as its
// own script makes that possible.
type faceSet struct {
	primary  *pdfkit.Font
	cover    coverFunc
	load     func() ([]byte, error)
	fallback *pdfkit.Font
	fbCover  coverFunc
	asked    bool
}

func newFaces(load func() ([]byte, error)) (*faceSet, error) {
	font, covered, err := textFont()
	if err != nil {
		return nil, err
	}
	return &faceSet{primary: font, cover: covered, load: load}, nil
}

// pick gives the face and the text for a line. A line the embedded face covers
// stays as it is; a line it does not cover goes to the fallback, which is fetched
// and loaded the first time it is needed. What neither covers is dropped from
// the line and named in the report.
func (f *faceSet) pick(line string, report *Report) (*pdfkit.Font, string, error) {
	if covers(f.cover, line) {
		report.Written += len([]rune(line))
		return f.primary, line, nil
	}
	font, err := f.ensureFallback(report)
	if err != nil {
		return nil, "", err
	}
	if font != nil && covers(f.fbCover, line) {
		report.Switched++
		report.Written += len([]rune(line))
		return font, line, nil
	}
	// Neither face carries the whole line: keep what the embedded one can write.
	return f.primary, writable(line, f.cover, report), nil
}

// ensureFallback fetches and loads the second face once.
func (f *faceSet) ensureFallback(report *Report) (*pdfkit.Font, error) {
	if f.asked || f.load == nil {
		return f.fallback, nil
	}
	f.asked = true
	ttf, err := f.load()
	if err != nil {
		return nil, err
	}
	font, err := pdfkit.LoadFont(ttf)
	if err != nil {
		return nil, fmt.Errorf("text layer: fallback font not readable: %w", err)
	}
	covered, err := coverage(ttf)
	if err != nil {
		return nil, err
	}
	f.fallback, f.fbCover = font, covered
	report.Fallback = webfonts.FallbackName
	return font, nil
}

// covers reports whether a face carries every character of a text.
func covers(covered coverFunc, text string) bool {
	if covered == nil {
		return true
	}
	for _, r := range text {
		if !covered(r) {
			return false
		}
	}
	return true
}

// lineSize is the height of the letters. A line read sideways is as tall as its
// box is wide: taking the box height there gives a font many times too large,
// and the words run off the page.
func lineSize(box [4]int, scale float64, rotation int) float64 {
	var px int
	if rotation == 90 || rotation == 270 {
		px = box[2] - box[0]
	} else {
		px = box[3] - box[1]
	}
	size := float64(px) * scale * 0.8
	if size < 1 {
		return 1
	}
	return size
}

// anchor is where a line starts and which way it runs. The picture counts from
// the top left, the page from the bottom left; a line read at an angle starts at
// the corner the turn leaves it with, so it covers its box and not the paper
// beside it.
func anchor(box [4]int, h int, scale, size float64, rotation int) (x, y, angle float64) {
	left, top := float64(box[0])*scale, float64(h-box[1])*scale
	right, bottom := float64(box[2])*scale, float64(h-box[3])*scale
	switch rotation {
	case 90: // read upwards: from the lower left corner
		return left + size*0.2, bottom, 90
	case 180: // upside down: from the upper right corner
		return right, top, 180
	case 270: // read downwards: from the upper right corner
		return right, top, -90
	}
	// Level text sits a little above the line's lower edge, on its baseline.
	return left, bottom + size*0.2, 0
}

// textFont loads the face this repository embeds, with the answer to "does this
// face have a glyph for that character". One face is enough for the writing:
// the text layer carries words, not typography - but a face covers only the
// scripts it was cut for, and that has to be known before writing.
func textFont() (*pdfkit.Font, coverFunc, error) {
	book := webfonts.Book()
	if len(book) == 0 || len(book[0].Faces) == 0 {
		return nil, nil, fmt.Errorf("text layer: no font in the book")
	}
	ttf := book[0].Faces[0].TTF
	font, err := pdfkit.LoadFont(ttf)
	if err != nil {
		return nil, nil, fmt.Errorf("text layer: font not readable: %w", err)
	}
	covered, err := coverage(ttf)
	if err != nil {
		return nil, nil, err
	}
	return font, covered, nil
}

// coverFunc says whether the embedded face has a glyph for a character.
type coverFunc func(rune) bool

// coverage reads the character map of the font program. The same program is
// embedded, so what this map says is what the page can carry.
func coverage(ttf []byte) (coverFunc, error) {
	face, err := opentype.Parse(ttf)
	if err != nil {
		return nil, fmt.Errorf("text layer: font character map not readable: %w", err)
	}
	return func(r rune) bool {
		_, ok := face.GlyphIndex(r)
		return ok
	}, nil
}

// writable keeps the characters the font can carry and counts the rest. A
// missing character is dropped from the line and named in the report: the page
// cannot show what the face has no glyph for, but the reader has to hear it.
func writable(line string, covered coverFunc, report *Report) string {
	if covered == nil {
		return line
	}
	var out strings.Builder
	out.Grow(len(line))
	for _, r := range line {
		if covered(r) {
			report.Written++
			out.WriteRune(r)
			continue
		}
		report.Missing[r]++
	}
	return out.String()
}
