package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"suntoad/fetch"
	"suntoad/internal/browser"
	"suntoad/internal/pdfdoc"
)

// writePDF is the headless path to a tagged PDF: an address in, a document out,
// through whichever way this run uses.
//
// Why: the engine's own way to a PDF (html2pdf, st any2pdf) is the reference for
// the documents; the CDP way needs the same yardstick - the same page, as a
// document, to read side by side (Martin, 2026-11-27: "de cdp weg zu einem pdf,
// einfach auch als gegenkontrolle zum engine renderer"). One flag for both ways,
// because the comparison is only worth something when the command is the same.
func writePDF(ctx context.Context, sess *fetch.Session, way, cdpURL, target string, cols int, out string, timeout time.Duration) int {
	if !strings.HasSuffix(strings.ToLower(out), ".pdf") {
		out += ".pdf"
	}
	path := absName(out)
	var (
		html, url, title string
		note             string
	)
	switch way {
	case "cdp":
		session, err := openCDP(ctx, cdpURL, target, cols)
		if err != nil {
			if ctx.Err() != nil {
				return 130
			}
			fmt.Fprintf(os.Stderr, "st: %v\n", err)
			return 1
		}
		defer session.Close()
		note = session.note
		url, title = session.page.URL(), session.page.Title()
		ctxHTML, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		html, err = session.page.HTML(ctxHTML)
		if err != nil {
			fmt.Fprintf(os.Stderr, "st: %v\n", err)
			return 1
		}
	default:
		pctx, cancel := context.WithTimeout(ctx, timeout)
		page, err := browser.LoadWith(pctx, sess, target, cols, statusLine)
		cancel()
		if err != nil {
			if ctx.Err() != nil {
				return 130
			}
			fmt.Fprintf(os.Stderr, "st: %v\n", err)
			return 1
		}
		html, url, title = page.HTML(), page.URL, page.Title
	}
	if strings.TrimSpace(html) == "" {
		fmt.Fprintf(os.Stderr, "st: %s: no HTML to build a PDF from\n", target)
		return 1
	}
	opts := pdfdoc.Options{Tagged: true, Chrome: pdfdoc.Chrome{Header: true, Footer: true}}
	stats, took, err := pdfdoc.BuildHTML([]byte(html), url, filepath.Dir(path), title, path, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "st: %v\n", err)
		return 1
	}
	fmt.Printf("%s: %d Zeichen, %d Verweise, %.1f s - getaggt\n", path, stats.Glyphs, stats.Links, took.Seconds())
	if note != "" {
		statusLine(note)
	}
	return 0
}
