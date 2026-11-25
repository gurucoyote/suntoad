package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"suntoad/internal/pdfmd"
)

// TestSplitFlags: the file may come before or after -o. A person writes
// "st any2html bericht.pdf -o b.html" and should not be told to reorder it.
func TestSplitFlags(t *testing.T) {
	cases := []struct {
		args []string
		out  string
		rest []string
	}{
		{[]string{"a.pdf", "-o", "b.html"}, "b.html", []string{"a.pdf"}},
		{[]string{"-o", "b.html", "a.pdf"}, "b.html", []string{"a.pdf"}},
		{[]string{"a.pdf"}, "", []string{"a.pdf"}},
		{[]string{"-o"}, "", []string{}},
		{[]string{"--o", "b.html", "a.pdf", "c.pdf"}, "b.html", []string{"a.pdf", "c.pdf"}},
	}
	for _, c := range cases {
		out, rest := splitFlags(c.args)
		if out != c.out {
			t.Errorf("%v: out = %q, want %q", c.args, out, c.out)
		}
		if len(rest) != len(c.rest) {
			t.Errorf("%v: rest = %v, want %v", c.args, rest, c.rest)
			continue
		}
		for i := range rest {
			if rest[i] != c.rest[i] {
				t.Errorf("%v: rest = %v, want %v", c.args, rest, c.rest)
			}
		}
	}
}

// TestPictureDir: pictures go next to the output, named after it.
func TestPictureDir(t *testing.T) {
	if got := pictureDir("/tmp/buch.html"); got != "/tmp/buch-bilder" {
		t.Errorf("pictureDir = %q", got)
	}
}

// TestAny2PDFWritesATaggedPDF: the command reads a document and writes a PDF
// whose text is there. The full tagging acceptance lives in internal/pdfdoc;
// here it is only checked that the command reaches it at all - a pdfkit or flag
// mistake would show as a missing file or an empty page.
func TestAny2PDFWritesATaggedPDF(t *testing.T) {
	out := filepath.Join(t.TempDir(), "probe.pdf")
	if !any2pdfCommand([]string{"../../testdata/probe.html", "-o", out}) {
		t.Fatal("the command did not handle its own words")
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("no PDF written: %v", err)
	}
	if !strings.Contains(string(data), "/StructTreeRoot") {
		t.Error("the PDF is not tagged")
	}
	// The text is compressed in the stream, so it is read back the way a reader
	// reads it: through our own PDF reader.
	page, err := pdfmd.HTML(data)
	if err != nil {
		t.Fatalf("the written PDF cannot be read back: %v", err)
	}
	if !strings.Contains(page, "Kapitel") {
		t.Errorf("the page text is missing:\n%s", page[:min(200, len(page))])
	}
}

// TestPDFFlagsReadsTheSameWordsAsHTML2PDF: -bare, -ua, -tag=false and -lang.
func TestPDFFlags(t *testing.T) {
	rest, opts := pdfFlags([]string{"a.docx", "-ua", "-tag=false", "-lang", "de", "-bare"})
	if len(rest) != 1 || rest[0] != "a.docx" {
		t.Errorf("rest = %v", rest)
	}
	if !opts.PDFUA || opts.Tagged || opts.FallbackLang != "de" || opts.Chrome.Header {
		t.Errorf("options not read: %+v", opts)
	}
}
