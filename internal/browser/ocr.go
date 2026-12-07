package browser

// A scanned PDF has no text layer, and to a reader it then looks like a broken
// file - nothing to read where a page is. This file closes that: pages are
// rastered and read, and the recognised words become the page. The reader does
// not have to know (suntoad-o80).
//
// Three things it does not do (Martin, 2026-11-25, suntoad-ehc):
//
//   - It does not read a whole document up front. A 300-page scan would keep the
//     terminal silent for minutes; instead the first pages are read, and the rest
//     is read when the reader asks for it (key r).
//   - It does not start silently. Before the first page, a line says that the
//     file is a scan, that reading needs OCR, and how long that roughly takes.
//   - It does not read the same page twice. Every page that was read is kept, so
//     the second visit costs nothing and needs no models at all.
//
// It is not a second display path: what comes out is HTML, like every other
// reader's output, and the browser lays it out as usual.

import (
	"bytes"
	"context"
	"fmt"
	"html"
	"image"
	"strings"

	"github.com/gurucoyote/suntoad/internal/ocr/blocks"
	"github.com/gurucoyote/suntoad/internal/ocr/engine"
	"github.com/gurucoyote/suntoad/internal/ocr/imgx"
	"github.com/gurucoyote/suntoad/internal/ocr/pdfpage"
)

// ocrDPI is the resolution a page is rastered at before it is read. 300 is what
// stocr uses and what the recognition was measured at (docs/messungen.md).
const ocrDPI = pdfpage.DefaultDPI

// FirstPages is how much of a scan is read when it is opened: enough to see
// whether it is the right document, not enough to make anybody wait long.
const FirstPages = 2

// NextPages is how much is read when the reader asks for more.
const NextPages = 5

// secPerPage is the measured cost of one page (docs/messungen.md: 80 pages in
// 137 s). It only feeds the estimate in the warning; the real time is reported
// per page.
const secPerPage = 1.7

// scanReader reads a scanned PDF piece by piece and remembers what it has.
type scanReader struct {
	raw    []byte
	count  int
	next   int // the next page to read, 1-based
	cache  *ocrCache
	eng    *engine.Engine
	body   strings.Builder
	warned bool
	// onLog is where Read reports while it works; open() needs it for a model
	// download that happens in the middle.
	onLog func(string)
}

// newScanReader counts the pages. Nothing is read and no model is loaded: a
// cached document needs neither.
func newScanReader(raw []byte) (*scanReader, error) {
	count, err := pdfpage.Count(raw)
	if err != nil {
		return nil, err
	}
	return &scanReader{raw: raw, count: count, next: 1, cache: newOCRCache()}, nil
}

// Remaining is how many pages have not been read yet.
func (r *scanReader) Remaining() int { return r.count - r.next + 1 }

// Read reads the next pages and appends them to the body. It reports the number
// of pages read and says on the way what it is doing, because a terminal that
// says nothing for a minute looks dead.
func (r *scanReader) Read(ctx context.Context, pages int, log func(string)) (int, error) {
	if log == nil {
		log = func(string) {}
	}
	r.onLog = log
	if r.Remaining() <= 0 {
		return 0, nil
	}
	// The warning is about work to come. A page that is already in the cache
	// costs nothing, so a second visit says nothing about OCR (suntoad-ehc).
	if !r.warned {
		_, cached := r.cache.load(r.raw, r.next, ocrDPI)
		if !cached {
			r.warned = true
			log(fmt.Sprintf("this PDF is a scan without a text layer: reading it needs OCR, %s for %d page(s)",
				estimate(r.Remaining()), r.Remaining()))
		}
	}
	end := min(r.next+pages-1, r.count)
	read := 0
	for page := r.next; page <= end; page++ {
		if err := ctx.Err(); err != nil {
			return read, err
		}
		recognised, cached, err := r.page(ctx, page)
		if err != nil {
			return read, fmt.Errorf("page %d: %w", page, err)
		}
		if r.body.Len() > 0 {
			r.body.WriteString("<hr>\n")
		}
		writeBlocks(&r.body, recognised)
		r.next = page + 1
		read++
		if cached {
			log(fmt.Sprintf("page %d of %d: %d block(s) from the cache", page, r.count, len(recognised)))
		} else {
			log(fmt.Sprintf("page %d of %d: %d block(s) read, %d page(s) to go", page, r.count, len(recognised), r.Remaining()))
		}
	}
	return read, nil
}

// page gives the blocks of one page, from the cache when it was read before.
func (r *scanReader) page(ctx context.Context, page int) ([]blocks.Block, bool, error) {
	if bs, ok := r.cache.load(r.raw, page, ocrDPI); ok {
		return bs, true, nil
	}
	if err := r.open(ctx); err != nil {
		return nil, false, err
	}
	img, err := pdfpage.Render(r.raw, page, ocrDPI)
	if err != nil {
		return nil, false, err
	}
	recognised, err := blocks.Analyse(readFunc(r.eng), imgx.FromImage(img), blocks.DefaultOptions())
	if err != nil {
		return nil, false, err
	}
	r.cache.save(r.raw, page, ocrDPI, recognised)
	return recognised, false, nil
}

// open starts the engine - once, and only when a page really has to be read. A
// cached page never gets here, so a second visit loads no models.
func (r *scanReader) open(ctx context.Context) error {
	if r.eng != nil {
		return nil
	}
	eng, err := openEngine(ctx, func(msg string) { r.log(msg) })
	if err != nil {
		return err
	}
	r.eng = eng
	return nil
}

// log is set by Read so open can report a model download on the same line.
func (r *scanReader) log(msg string) {
	if r.onLog != nil {
		r.onLog(msg)
	}
}

// HTML is the page as it stands: the pages read so far, and a line that says how
// many are left.
func (r *scanReader) HTML() string {
	var out strings.Builder
	out.WriteString("<html><body>\n")
	out.WriteString(r.body.String())
	if left := r.Remaining(); left > 0 {
		fmt.Fprintf(&out, "<p>pages %d to %d of %d are not read yet: press r to read them</p>\n",
			r.next, r.count, r.count)
	}
	out.WriteString("</body></html>\n")
	return out.String()
}

// estimate is what the warning says about the time to come: seconds under a
// minute, minutes above it.
func estimate(pages int) string {
	sec := float64(pages) * secPerPage
	switch {
	case sec < 60:
		return fmt.Sprintf("about %d seconds", int(sec+0.5))
	default:
		return fmt.Sprintf("about %d minutes", int(sec/60+0.5))
	}
}

// readFunc adapts the engine to the block reader, as stocr does.
func readFunc(e *engine.Engine) blocks.ReadFunc {
	return func(img image.Image) ([]engine.Line, error) {
		return e.Lines(img)
	}
}

// writeBlocks writes the recognised blocks as paragraphs. A block's lines are
// joined with a space: the lines are the layout, the paragraph is the text, and
// the browser does its own wrapping.
func writeBlocks(out *strings.Builder, bs []blocks.Block) {
	for _, b := range bs {
		var parts []string
		for _, line := range b.Lines {
			if text := strings.TrimSpace(line); text != "" {
				parts = append(parts, text)
			}
		}
		if len(parts) == 0 {
			continue
		}
		out.WriteString("<p>" + html.EscapeString(strings.Join(parts, " ")) + "</p>\n")
	}
}

// isScannedPDF reports whether these PDF bytes are a PDF at all; the text check
// itself is done by the reader that produced the page.
func isScannedPDF(raw []byte) bool {
	head := raw
	if len(head) > 1024 {
		head = head[:1024]
	}
	return bytes.Contains(head, []byte("%PDF"))
}
