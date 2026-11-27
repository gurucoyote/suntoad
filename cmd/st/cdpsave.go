package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"suntoad/internal/pdfdoc"
)

// savePDF builds a tagged PDF from the page on screen. The source is the live
// DOM, not the bytes the server sent: a page built by scripts becomes a document
// here too, and the structure tree comes from the same builder that html2pdf
// uses (internal/pdfdoc).
func (r *cdpReader) savePDF(name string) {
	if name == "" {
		name = docName(r.title, r.url, ".pdf")
	}
	if !strings.HasSuffix(strings.ToLower(name), ".pdf") {
		name += ".pdf"
	}
	path := absName(name)
	r.busy("baue das PDF " + path)
	ctx, cancel := context.WithTimeout(r.ctx, 2*time.Minute)
	defer cancel()
	html, err := r.source.HTML(ctx)
	if err != nil {
		r.msg = err.Error()
		return
	}
	opts := pdfdoc.Options{Tagged: true, Chrome: pdfdoc.Chrome{Header: true, Footer: true}}
	stats, took, err := pdfdoc.BuildHTML([]byte(html), r.url, filepath.Dir(path), r.title, path, opts)
	if err != nil {
		r.msg = err.Error()
		return
	}
	r.msg = fmt.Sprintf("%s: %d Zeichen, %d Verweise, %.1f s - getaggt", path, stats.Glyphs, stats.Links, took.Seconds())
}

// saveHTMLFile writes the page's HTML as it stands, so a script-built page can
// be looked at, or fed to another tool.
func (r *cdpReader) saveHTMLFile(name string) {
	if name == "" {
		name = docName(r.title, r.url, ".html")
	}
	if !strings.HasSuffix(strings.ToLower(name), ".html") {
		name += ".html"
	}
	path := absName(name)
	r.busy("schreibe " + path)
	ctx, cancel := context.WithTimeout(r.ctx, 30*time.Second)
	defer cancel()
	html, err := r.source.HTML(ctx)
	if err != nil {
		r.msg = err.Error()
		return
	}
	if err := os.WriteFile(path, []byte(html), 0o644); err != nil {
		r.msg = err.Error()
		return
	}
	r.msg = fmt.Sprintf("%d KB nach %s geschrieben", len(html)/1024, path)
}

// docName makes a file name out of the page's title, because a title with
// slashes or colons in it is not a file name.
func docName(title, url, suffix string) string {
	name := strings.TrimSpace(title)
	if name == "" {
		name = strings.TrimPrefix(strings.TrimPrefix(url, "https://"), "http://")
		name = strings.TrimSuffix(name, "/")
		if i := strings.LastIndex(name, "/"); i >= 0 && i+1 < len(name) {
			name = name[i+1:]
		}
	}
	var b strings.Builder
	for _, ch := range name {
		switch ch {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|', '\n', '\t':
			b.WriteRune('-')
		default:
			b.WriteRune(ch)
		}
	}
	clean := strings.TrimSpace(b.String())
	if clean == "" {
		clean = "seite"
	}
	if len([]rune(clean)) > 80 {
		clean = string([]rune(clean)[:80])
	}
	return clean + suffix
}

// absName is the path a save writes to: a bare name goes to the working
// directory, so the status line can say where the file is.
func absName(name string) string {
	if filepath.IsAbs(name) {
		return name
	}
	wd, err := os.Getwd()
	if err != nil {
		return name
	}
	return filepath.Join(wd, name)
}
