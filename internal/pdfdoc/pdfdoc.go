// Package pdfdoc lays out an HTML file at A4 and writes a tagged PDF: the
// engine's own layout, the text layer for reading order and roles, and
// go-pdfkit's structure tree. It is the code behind cmd/html2pdf; the browser
// uses it for ":savePdf", and another viewer can take it unchanged.
package pdfdoc

import (
	"context"
	"fmt"
	"image"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-opentype/opentype"
	"github.com/go-pdfkit/pdfkit"
	"github.com/go-webengine/engine"
	"github.com/go-webengine/engine/dom"
	"github.com/go-webengine/engine/pdfcanvas"

	"github.com/gurucoyote/suntoad/fetch"
	"github.com/gurucoyote/suntoad/textlayer"
)

// Stats counts what PaintVector drew.
type Stats struct {
	Glyphs, Vectors, Images, Rasterized, Links int
	// Controls are the form controls the page carries, Fields the ones that
	// reached the PDF as an /AcroForm field (a submit button is a control but
	// no field).
	Controls, Fields int
	// PDFUA reports whether the file really claims PDF/UA-1. The caller asked
	// for it; whether it could be honoured depends on the language, so the
	// answer is a measurement, not a repeat of the request.
	PDFUA bool
}

// Options are what a caller decides about the document.
type Options struct {
	// Tagged writes the structure tree a screen reader follows.
	Tagged bool
	// Chrome is the running title and the page number. The zero value draws
	// neither, which is what a caller that wants a bare page passes.
	Chrome Chrome
	// PDFUA claims ISO 14289-1 (PDF/UA-1): the XMP metadata stream with the
	// title and the pdfuaid:part identification. It is a claim, not a proof -
	// veraPDF has to agree (suntoad-05f.4, docs/messungen.md), and the claim
	// needs Tagged, Title and Lang to be anything but a lie. Without Tagged it
	// is refused rather than written.
	PDFUA bool
	// NormalizeHeadings renumbers the page's headings so the structure starts
	// at H1 and never skips a level, which PDF/UA-1 requires (rule 7.4.2-1).
	// Off by default: the PDF follows the page, and the page's own outline is
	// what the author wrote. On, it is the outline a reader can follow. Only
	// the structure changes; the visible page does not.
	NormalizeHeadings bool
	// NormalizeLang rewrites lang and xml:lang values into RFC 3066 tags
	// ("de_DE" becomes "de-DE"), which PDF/UA-1 requires of every /Lang in the
	// structure (rule 7.2-29). Off by default, for the same reason as
	// NormalizeHeadings: the PDF follows the page.
	NormalizeLang bool
	// FallbackLang is the language to use when the page names none: what the
	// session asked for (--lang) or what the server answered in. Empty means
	// no fallback, which for PDF/UA means the claim is not made.
	FallbackLang string
}

// Build lays out srcFile at A4 and writes the PDF to outFile. The document is
// written uncompressed, so its structure can be read back without a PDF
// library.
func Build(srcFile, outFile string, tagged bool) (Stats, time.Duration, error) {
	return BuildWith(srcFile, outFile, Options{Tagged: tagged})
}

// BuildWith is Build with the page furniture a caller asks for.
func BuildWith(srcFile, outFile string, opts Options) (Stats, time.Duration, error) {
	src, err := os.ReadFile(srcFile)
	if err != nil {
		return Stats{}, 0, err
	}
	abs, err := filepath.Abs(srcFile)
	if err != nil {
		return Stats{}, 0, err
	}
	dir := filepath.Dir(abs)
	return build(src, "file://"+dir+"/", dir, filepath.Base(srcFile), opts.FallbackLang, engine.New(), outFile, opts)
}

// BuildHTML builds the PDF from HTML in hand: a document that was read out of
// another format has no file of its own, and a caller must not invent one. base
// is the address relative pictures resolve against, fileRoot the folder they
// are read from; fallbackTitle names the document when the HTML carries no
// title of its own.
func BuildHTML(src []byte, base, fileRoot, fallbackTitle string, outFile string, opts Options) (Stats, time.Duration, error) {
	return build(src, base, fileRoot, fallbackTitle, opts.FallbackLang, engine.New(), outFile, opts)
}

// BuildURL fetches rawurl and builds the PDF from the answer.
//
// The difference to BuildWith is not the fetch, it is the base address: the
// layout runs against the page's own URL, so the engine resolves what the page
// links to - its scripts above all - over http, exactly as the browser does. A
// file:// base cannot do that: the engine only fetches http(s), so a page whose
// text is written by an external script came out almost empty
// (docs/messungen.md, measured on todomvc: 19 words).
func BuildURL(rawurl, outFile string, opts Options) (Stats, time.Duration, error) {
	return BuildURLWith(fetch.New(), rawurl, outFile, opts)
}

// BuildURLWith is BuildURL on a session the caller configured - its language
// above all (Session.SetLanguage), which the page sees as Accept-Language and
// which is the last answer when the page names no language of its own.
func BuildURLWith(sess *fetch.Session, rawurl, outFile string, opts Options) (Stats, time.Duration, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	doc, err := sess.Get(ctx, rawurl)
	if err != nil {
		return Stats{}, 0, err
	}
	// A fresh engine for the layout, but with the session's client: the page
	// was fetched once, and the scripts and images it points at must come from
	// the same cookie jar and user agent. Reusing the session's own engine was
	// measured to render less - its settle state is already spent on the fetch
	// (vuejs.org: 139 words against 293, docs/messungen.md).
	e := engine.New()
	e.Client = sess.Client()
	// The language, in the order cheapest and most reliable first: the page's
	// own lang attribute and meta tags are read inside build; what the server
	// answered in comes from the session's recorded header; the session's own
	// preference is the last thing known.
	fallbackLang := sess.AnswerLanguage()
	if fallbackLang == "" {
		fallbackLang = sess.Language()
	}
	if opts.FallbackLang != "" {
		fallbackLang = opts.FallbackLang
	}
	return build([]byte(doc.HTML), doc.URL, "", pageName(doc.URL), fallbackLang, e, outFile, opts)
}

// pageName is the title a page falls back to when it has none: its last path
// segment, else the host.
func pageName(rawurl string) string {
	u, err := url.Parse(rawurl)
	if err != nil {
		return "Seite"
	}
	if i := strings.LastIndex(u.Path, "/"); i >= 0 && i+1 < len(u.Path) {
		if name := u.Path[i+1:]; name != "" {
			return name
		}
	}
	return u.Host
}

// build is the one path both entries take: the page's source, the address it
// came from, and the engine that resolves what the page points at.
func build(src []byte, base, fileRoot, fallbackTitle, fallbackLang string, e *engine.Engine, outFile string, opts Options) (Stats, time.Duration, error) {
	var stats Stats

	// A4 in points; the layout works in CSS pixels, so the viewport is the
	// page in pixels at 96 dpi and scale brings it back to points.
	var (
		scale        = 72.0 / 96.0
		pageW, pageH = 595.0, 842.0
	)
	pageX, pageY := pageW/scale, pageH/scale
	viewport := image.Rect(0, 0, int(pageX), int(pageY))

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	if opts.NormalizeHeadings {
		src = []byte(normalizeHeadingLevels(string(src)))
	}
	if opts.NormalizeLang {
		src = []byte(normalizeLangTags(string(src)))
	}

	// Fields first, on a page of their own: their rectangles come from the
	// live document's element index, and there is no other public way from the
	// engine to a control's box (the paint stream marks controls as artifacts,
	// docs/messungen.md). That pass is kept apart from the layout pass on
	// purpose - its DOM is the settled one, the layout's is the plain one, and
	// mixing them cost content: a second layout on a live tree either drops
	// images the page loads lazily or draws them twice (measured 2026-11-21 on
	// vuejs.org, docs/messungen.md). For a form on a plain page both geometries
	// are the same. Where they differ, the widget rectangle may sit off - that
	// is suntoad-kpo.4's problem to solve, not a reason to lose text.
	fields := fieldRects(ctx, string(src), base, fileRoot, viewport)

	start := time.Now()
	if fileRoot != "" {
		e.FileRoot = fileRoot
	}
	lay, err := e.LayoutHTML(ctx, string(src), base, viewport)
	if err != nil {
		return stats, 0, fmt.Errorf("layout: %w", err)
	}

	// The engine's own layout does not hand out the title or the document
	// language, so they are read from the source a second time. Parsing is
	// cheap next to layout.
	title, lang := documentMeta(src, fallbackTitle)
	if lang == "" {
		// What the page cannot know: the language the server answered in, or
		// the one the session asks for. A caller passes it in; from a file
		// there is none.
		lang = fallbackLang
	}
	// PDF/UA is a claim about the document, and a language is part of it: a
	// reader picks its voice from /Lang. Without one the claim is not made -
	// the file is still written, and the caller is told why.
	claimPDFUA := opts.PDFUA && opts.Tagged
	stats.PDFUA = claimPDFUA
	if claimPDFUA && lang == "" {
		fmt.Fprintf(os.Stderr, "pdfdoc: no language known (page, meta, server, --lang): not claiming PDF/UA\n")
		claimPDFUA = false
		stats.PDFUA = false
	}

	doc := pdfkit.New(pdfkit.Options{
		Compress: false,
		// A screen reader picks its voice from /Lang and shows /Title in the
		// window's title bar; PDF/UA requires both, and DisplayDocTitle asks
		// viewers to honour the title. The claim itself comes from the caller
		// (Options.PDFUA) and only holds for a tagged document: veraPDF named
		// the missing metadata stream as the single failure, everything else it
		// checks was already in place (docs/messungen.md, 2026-11-21).
		Title:           title,
		Lang:            lang,
		DisplayDocTitle: true,
		PDFUA:           claimPDFUA,
	})
	fonts := pdfcanvas.NewFonts()

	// The text layer says where the pages break: its cuts fall between lines,
	// never inside one. One page is always painted, even an empty one.
	text := textlayer.Record(lay)
	text.Fields = fields
	stats.Controls = len(fields)
	usable := float64(viewport.Dy())
	var chrome *opentype.Font
	pad := 0.0
	if opts.Chrome.Enabled() {
		// The body keeps clear of the two lines; the page gets the same
		// width, only less height that text can use.
		pad = chromeTop
		usable = pageY - chromeTop - chromeBottom
		f, err := chromeFont()
		if err != nil {
			return stats, 0, err
		}
		chrome = f
	}
	tops := []float64{0}
	tops = append(tops, text.Breaks(usable)...)

	pages := make([]pageTarget, 0, len(tops))
	for i, top := range tops {
		page := doc.AddPage(pdfkit.NewPageSize(pageW, pageH))
		c := pdfcanvas.New(page, scale, fonts)
		if opts.Tagged {
			// One structure root per document, the page's elements under it:
			// the shape pdfcanvas.Tag documents for several pages.
			c.Tag(doc.Structure())
		}
		s := &sheet{c: c, top: top, bottom: top + usable, pad: pad, width: pageX, height: pageY}
		st := lay.PaintVector(s)
		if c.Err != nil {
			return stats, 0, fmt.Errorf("paint page %d of %d: %w", i+1, len(tops), c.Err)
		}
		if opts.Tagged {
			c.Finish()
		}
		if opts.Chrome.Enabled() {
			// After Finish, so the page furniture stands outside the
			// document's structure: it is not content, it is the frame. It
			// is still text, so it can be found and copied.
			drawChrome(s, chrome, title, i+1, len(tops), opts.Chrome)
		}
		// Glyphs are what this page actually drew: the paint stats count every
		// glyph handed to the canvas, and every page is offered the whole
		// document. Vectors and images come from the paint stats unchanged;
		// they are offered per page the same way.
		stats.Glyphs += s.drawn
		stats.Vectors += st.Vectors
		stats.Images += st.Images
		stats.Rasterized += st.Rasterized
		pages = append(pages, pageTarget{page: page, canvas: c, top: top, bottom: top + usable})
	}

	// Links after the pages: an annotation belongs to a page, and the Link
	// element it hangs under is the one that page's canvas made.
	stats.Links = addLinkAnnotations(pages, text.Links, pageH, scale)
	stats.Fields = addAcroForm(doc, pages, fields, pageH, scale, opts.Tagged)
	elapsed := time.Since(start)

	f, err := os.Create(outFile)
	if err != nil {
		return stats, elapsed, err
	}
	defer f.Close()
	if err := doc.Write(f); err != nil {
		return stats, elapsed, fmt.Errorf("write: %w", err)
	}
	return stats, elapsed, nil
}

// fieldRects measures the page's controls on a live document: one run for the
// index, then the document closed. Nil when the page has no control and no
// script, because then there is nothing to measure and no script to run.
func fieldRects(ctx context.Context, htmlSrc, base, fileRoot string, viewport image.Rectangle) []textlayer.Field {
	root, err := dom.Parse(htmlSrc)
	if err != nil {
		return nil
	}
	if !needsLiveRun(root) {
		return nil
	}
	e := engine.New()
	if fileRoot != "" {
		e.FileRoot = fileRoot
	}
	doc := &engine.Document{URL: base, Title: dom.Title(root), Root: root, HTML: htmlSrc}
	live, err := e.OpenDocument(ctx, doc, viewport)
	if err != nil {
		return nil
	}
	els := live.Elements()
	live.Close()
	return textlayer.Fields(root, els)
}

// needsLiveRun reports whether the page needs the live document at all: a
// control to measure, or a script that may itself create one.
func needsLiveRun(root *dom.Node) bool {
	found := false
	var walk func(*dom.Node)
	walk = func(n *dom.Node) {
		if found || n == nil {
			return
		}
		switch n.Tag {
		case "input", "select", "textarea", "button", "script":
			found = true
			return
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)
	return found
}
