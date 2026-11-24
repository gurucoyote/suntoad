package pdfpage

// Pages of a PDF as pictures.
//
// OCR needs the page as pixels: the engine's layout gives text, not a picture,
// and a scanned page has no text at all. This package turns a PDF into bitmaps
// in pure Go - no poppler, no C library, no temporary files - so a page can be
// rastered on any machine the browser runs on.
//
// It comes from gohkr (internal/pdfpage, render_go.go): go-pdfkit/reader parses,
// go-pdfkit/render draws. The external tools stay the comparison in the tests,
// not the way the program takes.

import (
	"fmt"
	"image"
	"time"

	"github.com/go-pdfkit/reader"
	"github.com/go-pdfkit/render"
)

// DefaultDPI is what a scan is assumed to have. OCR on a page under about 200
// dots per inch starts to lose small print; 300 is the scanner's usual answer.
const DefaultDPI = 300

// Count is the number of pages in the document.
func Count(data []byte) (int, error) {
	doc, err := open(data)
	if err != nil {
		return 0, err
	}
	n := doc.PageCount()
	if n == 0 {
		return 0, fmt.Errorf("pdfpage: the document has no readable page")
	}
	return n, nil
}

// Render draws page number p (counted from 1) at the given resolution.
func Render(data []byte, p int, dpi float64) (image.Image, error) {
	if dpi <= 0 {
		dpi = DefaultDPI
	}
	doc, err := open(data)
	if err != nil {
		return nil, err
	}
	count := doc.PageCount()
	if p < 1 || p > count {
		return nil, fmt.Errorf("pdfpage: page %d does not exist, the document has %d", p, count)
	}
	img, err := render.Page(doc, p, render.Options{DPI: dpi, MaxDuration: 60 * time.Second})
	if err != nil {
		return nil, fmt.Errorf("pdfpage: render page %d: %w", p, err)
	}
	return img.ToNRGBA(), nil
}

func open(data []byte) (*reader.Document, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("pdfpage: no data")
	}
	doc, err := reader.Open(data)
	if err != nil {
		return nil, fmt.Errorf("pdfpage: parse: %w", err)
	}
	return doc, nil
}
