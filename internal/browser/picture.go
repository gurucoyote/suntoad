package browser

// Text in pictures. A page can hold its words in an image - a photographed sign,
// a chart, a screenshot - and then a reader finds nothing where the words are,
// or only the alt text somebody wrote. This file reads the picture on request
// (suntoad-rnj).
//
// It is not automatic: a page with twenty pictures would read twenty images
// nobody asked for, at a second or two each. The key is the visitor's, the text
// is the answer.

import (
	"bytes"
	"context"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"os"
	"strings"

	"github.com/gurucoyote/suntoad/fetch"
	"github.com/gurucoyote/suntoad/internal/ocr/blocks"
	"github.com/gurucoyote/suntoad/internal/ocr/engine"
	"github.com/gurucoyote/suntoad/internal/ocr/imgx"
	ocrmodels "github.com/gurucoyote/suntoad/internal/ocr/models"
)

// PictureText reads the text in one picture and gives it back as HTML. addr is
// what a line's Image says: an absolute address, http(s) or file://.
//
// The picture is cached by its own bytes, so the same picture read twice costs
// nothing the second time - the same rule as for a scanned page.
func PictureText(ctx context.Context, s *fetch.Session, addr string, log func(string)) (string, error) {
	if log == nil {
		log = func(string) {}
	}
	raw, err := pictureBytes(ctx, s, addr)
	if err != nil {
		return "", err
	}
	cache := newOCRCache()
	if bs, ok := cache.load(raw, 0, ocrDPI); ok {
		log("the picture was read before: taking the text from the cache")
		return blocksHTML(bs), nil
	}
	// The picture is decoded before anything is loaded: telling somebody that a
	// file is not an image must not cost the models.
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return "", fmt.Errorf("the picture is not a readable image: %w", err)
	}
	log("reading the picture with OCR, this takes a few seconds")
	eng, err := openEngine(ctx, log)
	if err != nil {
		return "", err
	}
	recognised, err := blocks.Analyse(readFunc(eng), imgx.FromImage(img), blocks.DefaultOptions())
	if err != nil {
		return "", err
	}
	cache.save(raw, 0, ocrDPI, recognised)
	if len(recognised) == 0 {
		return "", fmt.Errorf("the picture held no text that could be read")
	}
	return blocksHTML(recognised), nil
}

// pictureBytes reads the picture, from the session for a URL and from disk for a
// file.
func pictureBytes(ctx context.Context, s *fetch.Session, addr string) ([]byte, error) {
	if IsURL(addr) {
		raw, _, err := s.GetRaw(ctx, addr)
		return raw, err
	}
	path := strings.TrimPrefix(addr, "file://")
	if i := strings.Index(path, "#"); i >= 0 {
		path = path[:i]
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("the picture cannot be read: %w", err)
	}
	return raw, nil
}

// blocksHTML is the recognised text as a page of paragraphs.
func blocksHTML(bs []blocks.Block) string {
	var b strings.Builder
	b.WriteString("<html><body>\n")
	writeBlocks(&b, bs)
	b.WriteString("</body></html>\n")
	return b.String()
}

// TextPage lays out HTML the reader built itself - the text of a picture, a note
// the browser writes - as a page of its own.
func TextPage(ctx context.Context, s *fetch.Session, doc, url, title string, cols int) (*Page, error) {
	p := &Page{URL: url, Title: title, html: doc, baseURL: url}
	if err := p.Relayout(ctx, s, cols); err != nil {
		return nil, err
	}
	return p, nil
}

// openEngine fetches the models when they are missing and starts the engine.
func openEngine(ctx context.Context, log func(string)) (*engine.Engine, error) {
	dir, err := ocrmodels.Dir()
	if err != nil {
		return nil, err
	}
	if err := ocrmodels.Check(dir); err != nil {
		log("OCR models are missing, fetching them (31 MB, one time)")
		if err := ocrmodels.Fetch(ctx, dir, log); err != nil {
			return nil, err
		}
	}
	return engine.Open(engine.Config{
		DetPath:  dir + "/det_small.onnx",
		RecPath:  dir + "/rec_small.onnx",
		DictPath: dir + "/dict_small.txt",
	})
}
