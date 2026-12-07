package main

import (
	"fmt"
	"strings"

	"github.com/gurucoyote/suntoad/internal/docread"
)

// pandocReport is what "st --pandoc" prints: one line at a time, because a
// screenreader reads it.
func pandocReport(disabled bool) string {
	p := docread.PandocInUse()
	var b strings.Builder
	if disabled {
		b.WriteString("pandoc: off (--no-pandoc)\n")
		b.WriteString("formats suntoad does not read itself stay unread in this run\n")
		return b.String()
	}
	if !p.Available() {
		b.WriteString("pandoc: not installed\n")
		b.WriteString("formats suntoad does not read itself stay unread: ODT, DOC, LaTeX, Org, Textile and others\n")
		b.WriteString("with pandoc in PATH they are read through it, converted to HTML\n")
		return b.String()
	}
	fmt.Fprintf(&b, "pandoc: %s\n", p.Path)
	if p.Version != "" {
		fmt.Fprintf(&b, "version: %s\n", p.Version)
	}
	if ext := docread.PandocExtensions(p); len(ext) > 0 {
		fmt.Fprintf(&b, "file types read through pandoc (%d): %s\n", len(ext), strings.Join(ext, " "))
	} else {
		b.WriteString("file types read through pandoc: none of the ones st knows\n")
	}
	fmt.Fprintf(&b, "input formats pandoc offers (%d): %s\n", len(p.Inputs), p.Formats())
	b.WriteString("suntoad's own readers come first: PDF, EPUB, DOCX, RTF, HTML and Markdown never go to pandoc\n")
	b.WriteString("--no-pandoc switches it off for one run\n")
	return b.String()
}

// pandocStatus is :pandoc: the short form in the status line, the whole report
// on request.
func (a *app) pandocStatus(full bool) {
	p := docread.PandocInUse()
	if full {
		a.msg = strings.Join(strings.Split(strings.TrimRight(pandocReport(false), "\n"), "\n"), " | ")
		return
	}
	if !p.Available() {
		a.msg = "pandoc: not installed - st --pandoc says what it could do"
		return
	}
	a.msg = fmt.Sprintf("pandoc %s: %d Dateitypen (st --pandoc zeigt alle)", p.Path, len(docread.PandocExtensions(p)))
}
