package main

import (
	"context"
	"time"

	"github.com/gurucoyote/suntoad/internal/doc"
	"github.com/gurucoyote/suntoad/internal/docout"
)

// savePDF builds a tagged PDF from the page on screen. The source is the live
// DOM, not the bytes the server sent: a page built by scripts becomes a document
// here too, and the structure tree comes from the same builder that html2pdf
// uses (internal/pdfdoc).
func (r *cdpReader) savePDF(name string) {
	r.busy("baue das PDF")
	ctx, cancel := context.WithTimeout(r.ctx, 2*time.Minute)
	defer cancel()
	d, err := doc.FromPage(ctx, r.source)
	if err != nil {
		r.msg = err.Error()
		return
	}
	res, err := docout.PDF(ctx, d, name)
	if err != nil {
		r.msg = err.Error()
		return
	}
	r.msg = res.Message
}

// saveHTMLFile writes the page's HTML as it stands, so a script-built page can
// be looked at, or fed to another tool.
func (r *cdpReader) saveHTMLFile(name string) {
	r.busy("schreibe die Seite")
	ctx, cancel := context.WithTimeout(r.ctx, 30*time.Second)
	defer cancel()
	d, err := doc.FromPage(ctx, r.source)
	if err != nil {
		r.msg = err.Error()
		return
	}
	res, err := docout.HTMLFile(ctx, d, name)
	if err != nil {
		r.msg = err.Error()
		return
	}
	r.msg = res.Message
}

// saveDOCX builds a Word document from the page as it stands. The source is the
// live DOM, as with the PDF, so a script-built page becomes a document too; the
// pictures are fetched on the way.
func (r *cdpReader) saveDOCX(name string) {
	r.busy("baue das Word-Dokument")
	ctx, cancel := context.WithTimeout(r.ctx, 2*time.Minute)
	defer cancel()
	d, err := doc.FromPage(ctx, r.source)
	if err != nil {
		r.msg = err.Error()
		return
	}
	res, err := docout.DOCX(ctx, d, name)
	if err != nil {
		r.msg = err.Error()
		return
	}
	r.msg = res.Message
}
