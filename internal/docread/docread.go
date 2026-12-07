// Package docread turns a document of any format suntoad can read into HTML.
//
// It is the one place that decides what a file is and which reader reads it,
// so the browser and the conversion command cannot drift apart: the browser
// calls it for a local file, "st any2html" calls it for an input at hand.
//
// The format is decided by the bytes first and by the name second. A download
// called "buch.epub" that is really a PDF must still be read as a PDF - the
// name is a hint, the content is the fact.
package docread

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/gurucoyote/suntoad/internal/docxhtml"
	"github.com/gurucoyote/suntoad/internal/epubmd"
	"github.com/gurucoyote/suntoad/internal/mdhtml"
	"github.com/gurucoyote/suntoad/internal/pdfmd"
	"github.com/gurucoyote/suntoad/internal/rtfhtml"
	"github.com/gurucoyote/suntoad/internal/transcript"
)

// Format is what a document is, as far as its bytes tell.
type Format int

const (
	Unknown Format = iota
	HTML
	Markdown
	PDF
	EPUB
	DOCX
	RTF
	// Transcript is a stored agent conversation (Claude Code, so far).
	Transcript
	// ViaPandoc is a document read by the optional external program, not by us.
	ViaPandoc
)

// Name is the format in a word, for messages.
func (f Format) Name() string {
	switch f {
	case HTML:
		return "HTML"
	case Markdown:
		return "Markdown"
	case PDF:
		return "PDF"
	case EPUB:
		return "EPUB"
	case DOCX:
		return "DOCX"
	case RTF:
		return "RTF"
	case Transcript:
		return "Transcript"
	case ViaPandoc:
		return "pandoc"
	}
	return "unknown"
}

// Detect says what a document is. The bytes decide where they can: a PDF, an
// EPUB, a DOCX and an RTF each name themselves at the front. Anything else is
// HTML if it starts with a tag, and Markdown otherwise - a plain text file is
// read as Markdown, which shows it closest to itself.
func Detect(name string, raw []byte) Format {
	head := raw
	if len(head) > 2048 {
		head = head[:2048]
	}
	switch {
	case bytes.Contains(head, []byte("%PDF")):
		return PDF
	case bytes.Contains(head, []byte("application/epub+zip")):
		return EPUB
	case bytes.Contains(raw, []byte("word/document.xml")):
		return DOCX
	case bytes.HasPrefix(bytes.TrimSpace(head), []byte("{\\rtf")):
		return RTF
	}
	// An agent transcript is JSON lines; the markers name the program that
	// wrote it, because a bare .jsonl could be anything.
	wide := raw
	if len(wide) > 32768 {
		wide = wide[:32768]
	}
	if isClaudeTranscript(wide) {
		return Transcript
	}
	// The name decides next, but only for markup: an address says little.
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, ".html") || strings.HasSuffix(lower, ".htm") || strings.HasSuffix(lower, ".xhtml"):
		return HTML
	case strings.HasSuffix(lower, ".md") || strings.HasSuffix(lower, ".markdown"):
		return Markdown
	}
	trimmed := bytes.TrimSpace(head)
	if len(trimmed) > 0 && trimmed[0] == '<' {
		return HTML
	}
	if len(trimmed) > 0 {
		return Markdown
	}
	return Unknown
}

// isClaudeTranscript reports whether the bytes look like the JSON lines Claude
// Code stores: a session id plus the linking the conversation needs.
func isClaudeTranscript(b []byte) bool {
	if !bytes.Contains(b, []byte(`"sessionId"`)) {
		return false
	}
	for _, marker := range []string{`"parentUuid"`, `"isSidechain"`, `"toolUseResult"`, `"api-request"`, `"ai-title"`} {
		if bytes.Contains(b, []byte(marker)) {
			return true
		}
	}
	return false
}

// Image is a picture a reader pulled out of the document, so a caller can put
// it next to the HTML it writes.
type Image struct {
	Name string
	Data []byte
}

// ToHTML reads a document into HTML. base is the address relative links and
// pictures resolve against, usually "file://<folder>/". imagesDir is where a
// reader may write extracted pictures; an empty one means "keep the
// description and skip the files", which is what a terminal reader wants.
func ToHTML(name string, raw []byte, base, imagesDir string) (Format, string, []Image, error) {
	return ToHTMLWith(name, raw, base, imagesDir, PandocInUse())
}

// ToHTMLWith reads like ToHTML, but with p as the fallback for formats we do not
// read ourselves. A nil/zero p leaves it off.
func ToHTMLWith(name string, raw []byte, base, imagesDir string, p Pandoc) (Format, string, []Image, error) {
	f := Detect(name, raw)
	// Detect's catch-all is Markdown, so any text or junk falls there. A name
	// that points at a format we do not read is the stronger hint: it goes to
	// pandoc before the Markdown reader sees bytes it cannot use.
	if f == Markdown || f == Unknown {
		if want := PandocInputFor(name, p); want != "" {
			page, err := p.ToHTML(raw, want)
			if err != nil {
				return f, "", nil, err
			}
			return ViaPandoc, page, nil, nil
		}
		// A known external format without pandoc would otherwise be read as
		// Markdown, which shows bytes as if they were text.
		if want := PandocFormatOfExtension(name); want != "" {
			return f, "", nil, fmt.Errorf("%s: suntoad does not read %s, and pandoc is not available", filepath.Base(name), want)
		}
	}
	switch f {
	case PDF:
		page, err := pdfmd.HTML(raw)
		return f, page, nil, err
	case EPUB:
		page, images, err := epubmd.HTMLInto(raw, imagesDir)
		return f, page, imagesOf(images), err
	case DOCX:
		page, err := docxhtml.HTML(raw)
		return f, page, nil, err
	case RTF:
		page, err := rtfhtml.HTML(raw)
		return f, page, nil, err
	case Transcript:
		sess, err := transcript.Parse(bytes.NewReader(raw))
		if err != nil {
			return f, "", nil, err
		}
		page, err := mdhtml.ConvertWithBase([]byte(sess.Markdown()), base)
		return f, string(page), nil, err
	case Markdown:
		page, err := mdhtml.ConvertWithBase(raw, base)
		return f, string(page), nil, err
	case HTML:
		return f, string(raw), nil, nil
	}
	// Last chance before giving up: a format we do not read, but pandoc might.
	// Markdown is Detect's catch-all for text, so a binary lands here too.
	if want := PandocInputFor(name, p); want != "" {
		page, err := p.ToHTML(raw, want)
		if err != nil {
			return f, "", nil, err
		}
		return ViaPandoc, page, nil, nil
	}
	return f, "", nil, fmt.Errorf("cannot tell what this file is: no PDF, EPUB, DOCX or RTF header, no markup, no text")
}

func imagesOf(in []epubmd.Image) []Image {
	if len(in) == 0 {
		return nil
	}
	out := make([]Image, len(in))
	for i, img := range in {
		out[i] = Image{Name: img.Name, Data: img.Data}
	}
	return out
}

// BaseFor is the address relative references in a file resolve against.
func BaseFor(path string) string {
	dir := filepath.Dir(path)
	if dir == "" {
		dir = "."
	}
	return "file://" + strings.TrimSuffix(filepath.ToSlash(dir), "/") + "/"
}
