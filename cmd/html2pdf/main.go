// Command html2pdf builds a tagged PDF from a local HTML file through
// go-webengine's own layout and go-pdfkit's structure tree. It answers one
// question: can the structure pdfcanvas/tags.go builds be attached to a real
// output path at all.
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/gurucoyote/suntoad/fetch"

	"github.com/gurucoyote/suntoad/internal/pdfdoc"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

// run builds one PDF and returns an exit code: 0 on success, 1 on a render
// error, 2 on a bad invocation, the convention of cmd/render.
func run(args []string, stderr *os.File) int {
	fs := flag.NewFlagSet("html2pdf", flag.ContinueOnError)
	bare := fs.Bool("bare", false, "no running title, no page number")
	fs.SetOutput(stderr)
	file := fs.String("file", "testdata/probe.html", "local HTML file")
	lang := fs.String("lang", "", "language to fall back to when the page names none: sent as Accept-Language, used for /Lang (empty = whatever the page or the server says)")
	addr := fs.String("url", "", "address to fetch and build instead of --file: the layout then resolves scripts and images over http, which a file cannot")
	out := fs.String("out", "probe.pdf", "output PDF")
	tagged := fs.Bool("tag", true, "tag the PDF (structure tree); --tag=false is the negative control")
	ua := fs.Bool("ua", false, "claim PDF/UA-1 in the XMP metadata; needs --tag (veraPDF has to agree)")
	langs := fs.Bool("normalize-lang", false, "rewrite lang values into RFC 3066 tags (de_DE becomes de-DE), as PDF/UA 7.2-29 requires; off keeps the page's own values")
	headings := fs.Bool("normalize-headings", false, "renumber headings so the structure starts at H1 and skips none (PDF/UA 7.4.2-1); off keeps the page's own levels")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	opts := pdfdoc.Options{
		FallbackLang:      *lang,
		Tagged:            *tagged,
		PDFUA:             *ua,
		NormalizeHeadings: *headings,
		NormalizeLang:     *langs,
		Chrome:            pdfdoc.Chrome{Header: !*bare, Footer: !*bare},
	}
	var (
		p       pdfdoc.Stats
		elapsed time.Duration
		err     error
	)
	if *addr != "" {
		sess := fetch.New()
		sess.SetLanguage(*lang)
		p, elapsed, err = pdfdoc.BuildURLWith(sess, *addr, *out, opts)
	} else {
		p, elapsed, err = pdfdoc.BuildWith(*file, *out, opts)
	}
	if err != nil {
		fmt.Fprintln(stderr, "html2pdf:", err)
		return 1
	}
	fmt.Fprintf(stderr, "wrote %s in %s: glyphs=%d vectors=%d images=%d rasterized=%d links=%d controls=%d fields=%d tagged=%v\n",
		*out, elapsed, p.Glyphs, p.Vectors, p.Images, p.Rasterized, p.Links, p.Controls, p.Fields, *tagged)
	// The claim is reported from the result, not from the request: a page with
	// no language is written without it (suntoad-auo).
	if *ua {
		if p.PDFUA {
			fmt.Fprintf(stderr, "claimed PDF/UA-1 (pdfuaid:part 1)%s\n", uaNote(*tagged))
		} else if !*tagged {
			fmt.Fprintln(stderr, "PDF/UA needs --tag: the structure tree is the point")
		}
	}
	if *langs && *tagged {
		fmt.Fprintln(stderr, "normalized the language tags: de_DE reads de-DE in the structure")
	}
	if *headings && *tagged {
		fmt.Fprintln(stderr, "renumbered the headings: the structure starts at H1, the page keeps its text and its size")
	}
	return 0
}

// uaNote says why no claim was written when --ua came with --tag=false: a PDF/UA
// claim on an untagged document would be a lie, so the option is refused.
func uaNote(tagged bool) string {
	if tagged {
		return ""
	}
	return " - refused: --tag=false, PDF/UA needs a structure tree"
}
