package docread

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Pandoc is the optional bridge to formats suntoad cannot read itself. Nothing
// here is required: without the program every format we read natively still
// reads, and the ones we do not know stay unread.
//
// The program is asked three things: whether it is there, which input formats
// it knows, and then for one conversion. It is never trusted with a format we
// claim to read ourselves - our own readers come first (see ToHTMLWith).
type Pandoc struct {
	// Path is the program as found in PATH; empty means "not there".
	Path string
	// Version is the first line of pandoc --version, for messages.
	Version string
	// Inputs is what pandoc --list-input-formats answered.
	Inputs []string
}

// Available reports whether a pandoc was found.
func (p Pandoc) Available() bool { return p.Path != "" }

// Supports reports whether this pandoc knows an input format by name.
func (p Pandoc) Supports(format string) bool {
	for _, in := range p.Inputs {
		if in == format {
			return true
		}
	}
	return false
}

// Formats is the input list as one line, for a status message.
func (p Pandoc) Formats() string { return strings.Join(p.Inputs, " ") }

// pandocInput is the timeout for one call: converting a book may take a while,
// but never forever.
const pandocInput = 120 * time.Second

// FindPandoc looks for pandoc in PATH and asks it which formats it knows. An
// absent program is not an error: the answer simply has no Path.
func FindPandoc() Pandoc {
	path, err := exec.LookPath("pandoc")
	if err != nil {
		return Pandoc{}
	}
	p := Pandoc{Path: path}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(ctx, path, "--version").Output(); err == nil {
		if line, _, found := strings.Cut(string(out), "\n"); found {
			p.Version = strings.TrimSpace(line)
		} else {
			p.Version = strings.TrimSpace(string(out))
		}
	}
	if out, err := exec.CommandContext(ctx, path, "--list-input-formats").Output(); err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			if f := strings.TrimSpace(line); f != "" {
				p.Inputs = append(p.Inputs, f)
			}
		}
	}
	if len(p.Inputs) == 0 {
		// A pandoc that cannot name its formats cannot be used safely: we would
		// have to guess what a file is.
		return Pandoc{Path: path, Version: p.Version}
	}
	return p
}

// pandocDefault is the pandoc this process uses, set once at startup.
var (
	pandocMu      sync.RWMutex
	pandocDefault Pandoc
)

// SetPandoc installs the pandoc found at startup. An empty value switches the
// fallback off.
func SetPandoc(p Pandoc) {
	pandocMu.Lock()
	pandocDefault = p
	pandocMu.Unlock()
}

// PandocInUse is the installed pandoc (zero when there is none).
func PandocInUse() Pandoc {
	pandocMu.RLock()
	defer pandocMu.RUnlock()
	return pandocDefault
}

// nativeFormats are the ones our own readers handle. pandoc is never asked for
// these, even when a name would fit: two readers for one file would drift.
var nativeFormats = map[string]bool{
	"html": true, "htm": true, "xhtml": true, "md": true, "markdown": true,
	"pdf": true, "epub": true, "docx": true, "rtf": true, "txt": true,
	"text": true, "rst": true, "creole": true,
}

// pandocAliases maps a file extension onto pandoc's name for what is inside.
// Only extensions that pandoc reads as a document of its own are listed; the
// rest is left to Detect.
var pandocAliases = map[string]string{
	".odt":        "odt",
	".doc":        "doc",
	".tex":        "latex",
	".latex":      "latex",
	".ltx":        "latex",
	".org":        "org",
	".textile":    "textile",
	".mediawiki":  "mediawiki",
	".wiki":       "mediawiki",
	".dokuwiki":   "dokuwiki",
	".twiki":      "twiki",
	".t2t":        "t2t",
	".man":        "man",
	".ms":         "ms",
	".typ":        "typst",
	".typst":      "typst",
	".ipynb":      "ipynb",
	".csv":        "csv",
	".tsv":        "tsv",
	".opml":       "opml",
	".bib":        "biblatex",
	".bibtex":     "bibtex",
	".csljson":    "csljson",
	".muse":       "muse",
	".haddock":    "haddock",
	".native":     "native",
	".json":       "json",
	".fb2":        "fb2",
	".jats":       "jats",
	".tei":        "tei",
	".ris":        "ris",
	".endnote":    "endnotexml",
	".endnotexml": "endnotexml",
	".vcf":        "vcf",
	".xlsx":       "xlsx",
	".pptx":       "pptx",
	".docbook":    "docbook",
	".dbk":        "docbook",
}

// PandocFormatOfExtension says which pandoc format a file's name points at,
// whether or not pandoc is installed. It is what makes a clean message possible
// when the program is missing: "an ODT, and no pandoc" instead of gibberish.
func PandocFormatOfExtension(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	if ext == "" || nativeFormats[strings.TrimPrefix(ext, ".")] {
		return ""
	}
	return pandocAliases[ext]
}

// PandocInputFor says which pandoc input format a file's name points at, or ""
// when pandoc is not the right reader: no pandoc, a native format, an unknown
// extension, or a format this pandoc does not know.
func PandocInputFor(name string, p Pandoc) string {
	if !p.Available() {
		return ""
	}
	ext := strings.ToLower(filepath.Ext(name))
	if ext == "" {
		return ""
	}
	if nativeFormats[strings.TrimPrefix(ext, ".")] {
		return ""
	}
	format, ok := pandocAliases[ext]
	if !ok {
		return ""
	}
	if !p.Supports(format) {
		return ""
	}
	return format
}

// ToHTML converts a document with pandoc, to HTML5 without line wrapping: the
// engine does the wrapping, and a pre-wrapped file would give it the wrong job.
func (p Pandoc) ToHTML(raw []byte, format string) (string, error) {
	if !p.Available() {
		return "", fmt.Errorf("pandoc is not installed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), pandocInput)
	defer cancel()
	cmd := exec.CommandContext(ctx, p.Path, "-f", format, "-t", "html5", "--wrap=none", "--quiet")
	cmd.Stdin = bytes.NewReader(raw)
	var out, errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errOut.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("pandoc could not read %s: %s", format, firstLine(msg))
	}
	if out.Len() == 0 {
		return "", fmt.Errorf("pandoc read %s but wrote nothing", format)
	}
	return out.String(), nil
}

// firstLine keeps an error message to one line: the status line has one row.
func firstLine(s string) string {
	if line, _, found := strings.Cut(s, "\n"); found {
		return strings.TrimSpace(line)
	}
	return s
}

// PandocExtensions lists the file extensions this pandoc is used for, sorted,
// so a status line can say what it adds.
func PandocExtensions(p Pandoc) []string {
	if !p.Available() {
		return nil
	}
	var out []string
	for ext, format := range pandocAliases {
		if p.Supports(format) {
			out = append(out, ext)
		}
	}
	sort.Strings(out)
	return out
}
