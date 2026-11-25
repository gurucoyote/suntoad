package browser

// A scanned PDF has no text layer, and to a reader it then looks like a broken
// file - nothing to read where a page is. This file closes that: when the pages
// carry no text, they are rastered and read, and the recognised words become
// the page. The reader of the page does not have to know (suntoad-o80).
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

	"suntoad/internal/ocr/blocks"
	"suntoad/internal/ocr/engine"
	"suntoad/internal/ocr/imgx"
	ocrmodels "suntoad/internal/ocr/models"
	"suntoad/internal/ocr/pdfpage"
)

// ocrDPI is the resolution a page is rastered at before it is read. 300 is what
// stocr uses and what the recognition was measured at (docs/messungen.md).
const ocrDPI = pdfpage.DefaultDPI

// pdfOCRPage reads every page of a PDF without a text layer and gives back the
// page as HTML. log gets one line per page, so a screenreader user hears that
// something is happening instead of a terminal that seems dead for a minute.
func pdfOCRPage(ctx context.Context, raw []byte, log func(string)) (string, error) {
	if log == nil {
		log = func(string) {}
	}
	dir, err := ocrmodels.Dir()
	if err != nil {
		return "", err
	}
	// The models are part of the reader now: if they are missing, they are
	// fetched, because a person who opens a scan wants to read it, not to be
	// told about a flag (31 MB, one time).
	if err := ocrmodels.Check(dir); err != nil {
		log("OCR models are missing, fetching them (31 MB, one time)")
		if err := ocrmodels.Fetch(ctx, dir, log); err != nil {
			return "", err
		}
	}
	eng, err := engine.Open(engine.Config{
		DetPath:  dir + "/det_small.onnx",
		RecPath:  dir + "/rec_small.onnx",
		DictPath: dir + "/dict_small.txt",
	})
	if err != nil {
		return "", fmt.Errorf("OCR models in %s: %w", dir, err)
	}
	count, err := pdfpage.Count(raw)
	if err != nil {
		return "", err
	}
	opts := blocks.DefaultOptions()
	var body strings.Builder
	for i := 1; i <= count; i++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		page, err := pdfpage.Render(raw, i, ocrDPI)
		if err != nil {
			return "", fmt.Errorf("page %d: %w", i, err)
		}
		recognised, err := blocks.Analyse(readFunc(eng), imgx.FromImage(page), opts)
		if err != nil {
			return "", fmt.Errorf("page %d: %w", i, err)
		}
		if i > 1 {
			body.WriteString("<hr>\n")
		}
		writeBlocks(&body, recognised)
		log(fmt.Sprintf("page %d of %d: %d block(s) read", i, count, len(recognised)))
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return "<html><body>\n" + body.String() + "</body></html>\n", nil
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
