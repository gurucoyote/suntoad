package docread

import (
	"os"
	"strings"
	"testing"
)

// TestDetectByBytes: what a document is, the bytes say - not the name. The
// name is a hint for markup, nothing more.
func TestDetectByBytes(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want Format
	}{
		{"bericht.pdf", "%PDF-1.7\n...", PDF},
		{"buch.epub", "PK\x03\x04...application/epub+zip...", EPUB},
		{"brief.docx", "PK\x03\x04...[Content_Types].xml...word/document.xml...", DOCX},
		{"alt.rtf", "{\\rtf1\\ansi Text}", RTF},
		{"seite.html", "<!doctype html><p>Text</p>", HTML},
		{"notiz.md", "# Titel\n\nText", Markdown},
		{"ohne-endung", "<h1>Titel</h1>", HTML},
		{"telefon.txt", "einfach Text", Markdown},
		{"leer.txt", "", Unknown},
		// The name lies: a PDF called .epub is still a PDF.
		{"falsch.epub", "%PDF-1.4", PDF},
	}
	for _, c := range cases {
		if got := Detect(c.name, []byte(c.raw)); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got.Name(), c.want.Name())
		}
	}
}

// TestToHTMLReadsAProbeFile: the reader set under one roof, on the file the
// project measures with.
func TestToHTMLReadsAProbeFile(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/probe.html")
	if err != nil {
		t.Fatal(err)
	}
	format, page, images, err := ToHTML("probe.html", raw, BaseFor("probe.html"), "")
	if err != nil {
		t.Fatalf("ToHTML: %v", err)
	}
	if format != HTML {
		t.Errorf("format = %s, want HTML", format.Name())
	}
	if !strings.Contains(page, "Kapitel eins") {
		t.Errorf("the page does not carry its text")
	}
	if len(images) != 0 {
		t.Errorf("%d pictures out of an HTML file", len(images))
	}
}

// TestMarkdownIsConverted: a file with no markup of its own becomes HTML.
func TestMarkdownIsConverted(t *testing.T) {
	format, page, _, err := ToHTML("notiz.md", []byte("# Titel\n\nEin Absatz mit **fett**.\n"), "", "")
	if err != nil {
		t.Fatalf("ToHTML: %v", err)
	}
	if format != Markdown {
		t.Errorf("format = %s, want Markdown", format.Name())
	}
	for _, want := range []string{"<h1", "Titel", "<strong>fett</strong>"} {
		if !strings.Contains(page, want) {
			t.Errorf("the HTML does not carry %q:\n%s", want, page)
		}
	}
}

// TestEmptyIsAnError: a file with nothing in it is refused, not read as an
// empty document - an empty page looks like a broken reader.
func TestEmptyIsAnError(t *testing.T) {
	_, _, _, err := ToHTML("leer.txt", nil, "", "")
	if err == nil {
		t.Fatal("an empty file was read without complaint")
	}
	if !strings.Contains(err.Error(), "cannot tell what this file is") {
		t.Errorf("unhelpful message: %v", err)
	}
}

// TestPictureDirAndBase: the two addresses a conversion needs.
func TestBaseFor(t *testing.T) {
	if got := BaseFor("/tmp/berichte/a.html"); got != "file:///tmp/berichte/" {
		t.Errorf("BaseFor = %q", got)
	}
	if got := BaseFor("a.html"); got != "file://./" {
		t.Errorf("BaseFor without a folder = %q", got)
	}
}
