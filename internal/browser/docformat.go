package browser

// Formats that are not HTML but have a reader here. The reader turns the bytes
// into the HTML the engine lays out, so a PDF, a docx or a book becomes an
// ordinary page: headings, lists, links and :savePdf work without a second view
// or a second set of keys (the pattern internal/mdhtml introduced for Markdown).
//
// The format is decided by what the bytes are, not by the name alone: a download
// called "bericht.pdf" that is really HTML must stay a page, and a PDF served
// without a name is still a PDF.

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"github.com/go-webengine/engine/dom"

	"github.com/gurucoyote/suntoad/internal/docxhtml"
	"github.com/gurucoyote/suntoad/internal/epubmd"
	"github.com/gurucoyote/suntoad/internal/pdfmd"
	"github.com/gurucoyote/suntoad/internal/rtfhtml"
)

// docTitle is the title of a converted document: the one its HTML names.
func docTitle(html string) string {
	root, err := dom.Parse(html)
	if err != nil {
		return ""
	}
	return dom.Title(root)
}

// looksLikePDF checks the header, which is where a PDF says what it is. The
// search is limited to the first kilobyte because a PDF may carry junk before
// the header (readers accept up to 1024 bytes of it).
func looksLikePDF(raw []byte) bool {
	head := raw
	if len(head) > 1024 {
		head = head[:1024]
	}
	return bytes.Contains(head, []byte("%PDF"))
}

// isPDFName reports whether an address names a PDF.
func isPDFName(target string) bool {
	return strings.HasSuffix(strings.ToLower(stripQuery(target)), ".pdf")
}

// stripQuery cuts a query string or fragment off an address: neither is part of
// the file's name.
func stripQuery(target string) string {
	if i := strings.IndexAny(target, "?#"); i >= 0 {
		return target[:i]
	}
	return target
}

// pdfPage turns PDF bytes into the page the browser lays out. A scanned PDF has
// no text layer; its pages are read instead, so a person who opens a scan gets
// the words and not a message about a missing text layer (suntoad-o80).
//
// Only the first pages are read here. The rest comes from the reader it gives
// back, which the caller keeps as Page.More: a 300-page scan is not read while
// nobody looks at it (suntoad-ehc).
func pdfPage(ctx context.Context, raw []byte, log func(string)) (string, string, *scanReader, error) {
	page, err := pdfmd.HTML(raw)
	if err != nil {
		return "", "", nil, err
	}
	if strings.TrimSpace(visibleText(page)) != "" {
		return page, docTitle(page), nil, nil
	}
	if !isScannedPDF(raw) {
		return "", "", nil, fmt.Errorf("PDF has no readable text")
	}
	reader, err := newScanReader(raw)
	if err != nil {
		return "", "", nil, fmt.Errorf("PDF has no text layer: %w", err)
	}
	if _, err := reader.Read(ctx, FirstPages, log); err != nil {
		return "", "", nil, fmt.Errorf("PDF has no text layer and reading it failed: %w", err)
	}
	page = reader.HTML()
	if strings.TrimSpace(visibleText(page)) == "" {
		return "", "", nil, fmt.Errorf("PDF has no text layer, and the pages held nothing to read")
	}
	return page, docTitle(page), reader, nil
}

// looksLikeDOCX checks the ZIP container for the part every Word document has.
// That part's name stands in the archive's directory, so a handful of bytes
// decides the format even when the name says nothing.
func looksLikeDOCX(raw []byte) bool {
	return bytes.Contains(raw, []byte("word/document.xml"))
}

// isDOCXName reports whether an address names a Word document.
func isDOCXName(target string) bool {
	return strings.HasSuffix(strings.ToLower(stripQuery(target)), ".docx")
}

// docxPage turns document bytes into the page the browser lays out: headings,
// lists with their labels, tables and bold or italic as the document has them.
func docxPage(raw []byte) (string, string, error) {
	page, err := docxhtml.HTML(raw)
	if err != nil {
		return "", "", err
	}
	if strings.TrimSpace(visibleText(page)) == "" {
		return "", "", fmt.Errorf("DOCX has no readable text")
	}
	return page, docTitle(page), nil
}

// looksLikeEPUB checks the ZIP container's first entry, which a book announces
// with the media type "application/epub+zip". The name alone is not trusted: a
// download called "buch.epub" that is really a PDF must still be read as one.
func looksLikeEPUB(raw []byte) bool {
	head := raw
	if len(head) > 2048 {
		head = head[:2048]
	}
	return bytes.Contains(head, []byte("application/epub+zip"))
}

// isEPUBName reports whether an address names a book.
func isEPUBName(target string) bool {
	return strings.HasSuffix(strings.ToLower(stripQuery(target)), ".epub")
}

// epubPage turns book bytes into the page the browser lays out. A book is XHTML
// chapters, so nothing has to be rebuilt - the chapters are joined in reading
// order. Pictures have no folder here; the reader puts their description where
// the picture stood, which is what a screenreader gets anyway.
func epubPage(raw []byte) (string, string, error) {
	page, _, err := epubmd.HTML(raw)
	if err != nil {
		return "", "", err
	}
	if strings.TrimSpace(visibleText(page)) == "" {
		return "", "", fmt.Errorf("EPUB has no readable text")
	}
	return page, docTitle(page), nil
}

// looksLikeRTF checks the first bytes for the header every RTF document starts
// with.
func looksLikeRTF(raw []byte) bool {
	head := raw
	if len(head) > 64 {
		head = head[:64]
	}
	return bytes.HasPrefix(bytes.TrimSpace(head), []byte(`{\rtf`))
}

// isRTFName reports whether an address names an RTF document.
func isRTFName(target string) bool {
	return strings.HasSuffix(strings.ToLower(stripQuery(target)), ".rtf")
}

// rtfPage turns a word processor's document into the page the browser lays out.
// RTF was the last format shown as raw markup; now it is a page like any other.
func rtfPage(raw []byte) (string, string, error) {
	page, err := rtfhtml.HTML(raw)
	if err != nil {
		return "", "", err
	}
	if strings.TrimSpace(visibleText(page)) == "" {
		return "", "", fmt.Errorf("RTF has no readable text")
	}
	return page, docTitle(page), nil
}

// visibleText is the visible text of an HTML page, used only to tell "the reader
// found nothing" from "the page says nothing".
func visibleText(html string) string {
	root, err := dom.Parse(html)
	if err != nil {
		return ""
	}
	var b strings.Builder
	walkText(root, &b)
	return b.String()
}

func walkText(n *dom.Node, b *strings.Builder) {
	if n == nil {
		return
	}
	if n.Type == dom.Text {
		b.WriteString(n.Text)
	}
	for _, c := range n.Children {
		walkText(c, b)
	}
}
