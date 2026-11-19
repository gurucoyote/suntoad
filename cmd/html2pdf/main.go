// Command html2pdf builds a tagged PDF from a local HTML file through
// go-webengine's own layout and go-pdfkit's structure tree. It answers one
// question: can the structure pdfcanvas/tags.go builds be attached to a real
// output path at all.
package main

import (
	"context"
	"flag"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"time"

	"github.com/go-pdfkit/pdfkit"
	"github.com/go-webengine/engine"
	"github.com/go-webengine/engine/pdfcanvas"

	"joshua/textlayer"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

// run builds one PDF and returns an exit code: 0 on success, 1 on a render
// error, 2 on a bad invocation, the convention of cmd/render.
func run(args []string, stderr *os.File) int {
	fs := flag.NewFlagSet("html2pdf", flag.ContinueOnError)
	fs.SetOutput(stderr)
	file := fs.String("file", "testdata/probe.html", "local HTML file")
	out := fs.String("out", "probe.pdf", "output PDF")
	tagged := fs.Bool("tag", true, "tag the PDF (structure tree); -tag=false is the negative control")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	p, elapsed, err := build(*file, *out, *tagged)
	if err != nil {
		fmt.Fprintln(stderr, "html2pdf:", err)
		return 1
	}
	fmt.Fprintf(stderr, "wrote %s in %s: glyphs=%d vectors=%d images=%d rasterized=%d links=%d tagged=%v\n",
		*out, elapsed, p.Glyphs, p.Vectors, p.Images, p.Rasterized, p.Links, *tagged)
	return 0
}

// Stats counts what PaintVector drew.
type Stats struct{ Glyphs, Vectors, Images, Rasterized, Links int }

// build lays out srcFile at A4 and writes the PDF to outFile. The document is
// written uncompressed, so its structure can be read back without a PDF
// library.
func build(srcFile, outFile string, tagged bool) (Stats, time.Duration, error) {
	var stats Stats
	src, err := os.ReadFile(srcFile)
	if err != nil {
		return stats, 0, err
	}
	abs, err := filepath.Abs(srcFile)
	if err != nil {
		return stats, 0, err
	}
	dir := filepath.Dir(abs)

	// A4 in points; the layout works in CSS pixels, so the viewport is the
	// page in pixels at 96 dpi and scale brings it back to points.
	var (
		scale        = 72.0 / 96.0
		pageW, pageH = 595.0, 842.0
	)
	viewport := image.Rect(0, 0, int(pageW/scale), int(pageH/scale))

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	start := time.Now()
	e := engine.New()
	e.FileRoot = dir
	lay, err := e.LayoutHTML(ctx, string(src), "file://"+dir+"/", viewport)
	if err != nil {
		return stats, 0, fmt.Errorf("layout: %w", err)
	}

	// The engine's own layout does not hand out the title or the document
	// language, so they are read from the source a second time. Parsing is
	// cheap next to layout.
	title, lang := documentMeta(src, filepath.Base(srcFile))

	doc := pdfkit.New(pdfkit.Options{
		Compress: false,
		// A screen reader picks its voice from /Lang and shows /Title in the
		// window's title bar; PDF/UA requires both, and DisplayDocTitle asks
		// viewers to honour the title. PDFUA itself is not claimed: that would
		// say "conformant", and nothing has checked it (joshua-05f.4).
		Title:           title,
		Lang:            lang,
		DisplayDocTitle: true,
	})
	fonts := pdfcanvas.NewFonts()

	// The text layer says where the pages break: its cuts fall between lines,
	// never inside one. One page is always painted, even an empty one.
	text := textlayer.Record(lay)
	usable := float64(viewport.Dy())
	tops := []float64{0}
	tops = append(tops, text.Breaks(usable)...)

	pages := make([]pageTarget, 0, len(tops))
	for i, top := range tops {
		page := doc.AddPage(pdfkit.NewPageSize(pageW, pageH))
		c := pdfcanvas.New(page, scale, fonts)
		if tagged {
			// One structure root per document, the page's elements under it:
			// the shape pdfcanvas.Tag documents for several pages.
			c.Tag(doc.Structure())
		}
		s := &sheet{c: c, top: top, bottom: top + usable}
		st := lay.PaintVector(s)
		if c.Err != nil {
			return stats, 0, fmt.Errorf("paint page %d of %d: %w", i+1, len(tops), c.Err)
		}
		if tagged {
			c.Finish()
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
