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
}

// Default options: 300 dots per inch is what a scanner gives, and the text
// stays invisible.
func DefaultOptions() Options { return Options{DPI: 300} }

// Page is one sheet: the picture and the text recognised on it.
type Page struct {
	Image  image.Image
	Blocks []blocks.Block
}

// Build writes a single sheet. The pages of a scanned document go through
// Write, which puts them in one file.
func Build(img image.Image, b []blocks.Block, opts Options) ([]byte, error) {
	var out bytes.Buffer
	if err := Write(&out, []Page{{Image: img, Blocks: b}}, opts); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// Write writes the pages in the order given, one sheet each.
func Write(w io.Writer, pages []Page, opts Options) error {
	if len(pages) == 0 {
		return fmt.Errorf("text layer: no page to write")
	}
	if opts.DPI <= 0 {
		opts.DPI = 300
	}
	scale := 72.0 / opts.DPI
	doc := pdfkit.New(pdfkit.Options{Producer: "suntoad", Compress: true})
	font, err := textFont()
	if err != nil {
		return err
	}
	for i, p := range pages {
		bounds := p.Image.Bounds()
		w, h := bounds.Dx(), bounds.Dy()
		if w == 0 || h == 0 {
			return fmt.Errorf("text layer: page %d has no size", i+1)
		}
		page := doc.AddPage(pdfkit.PageSize{Width: float64(w) * scale, Height: float64(h) * scale})
		page.DrawImage(p.Image, pdfkit.Rect{Width: float64(w) * scale, Height: float64(h) * scale})
		for _, block := range p.Blocks {
			writeBlock(page, font, block, h, scale, opts.Visible)
		}
	}
	return doc.Write(w)
}

// writeBlock puts a block's lines where the picture has them. A block that was
// read rotated is drawn rotated around its own centre: a reader that takes the
// text without the picture should still get it in reading order.
func writeBlock(page *pdfkit.Page, font *pdfkit.Font, b blocks.Block, h int, scale float64, visible bool) {
	boxes := b.LineBoxes()
	for i, line := range b.Lines {
		if line == "" {
			continue
		}
		box := b.Box
		if i < len(boxes) {
			box = boxes[i]
		}
		size := float64(box[3]-box[1]) * scale * 0.8
		if size < 1 {
			size = 1
		}
		// PDF counts from the bottom of the page, the picture from the top, and
		// the baseline sits a little above the line's lower edge.
		x := float64(box[0]) * scale
		y := float64(h-box[3])*scale + size*0.2

		page.Save()
		if b.Rotation != 0 {
			cx := float64(box[0]+box[2]) / 2 * scale
			cy := float64(h-(box[1]+box[3])/2) * scale
			page.Translate(cx, cy)
			page.Rotate(-float64(b.Rotation))
			page.Translate(-cx, -cy)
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
}

// textFont loads the face this repository embeds. One face is enough: the text
// layer carries words, not typography.
func textFont() (*pdfkit.Font, error) {
	book := webfonts.Book()
	if len(book) == 0 || len(book[0].Faces) == 0 {
		return nil, fmt.Errorf("text layer: no font in the book")
	}
	font, err := pdfkit.LoadFont(book[0].Faces[0].TTF)
	if err != nil {
		return nil, fmt.Errorf("text layer: font not readable: %w", err)
	}
	return font, nil
}
