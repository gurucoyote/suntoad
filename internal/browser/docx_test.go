package browser

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gurucoyote/suntoad/fetch"
)

// buildDOCX writes the smallest Word document that carries a heading, a
// paragraph, a bold run and a list item. It is built here instead of kept as a
// binary fixture: a test that ships an opaque file cannot say what it checks.
func buildDOCX(t *testing.T) []byte {
	t.Helper()
	const document = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>
<w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:t>Kapitel eins</w:t></w:r></w:p>
<w:p><w:r><w:t>Ein Absatz mit </w:t></w:r><w:r><w:rPr><w:b/></w:rPr><w:t>fettem Wort</w:t></w:r><w:r><w:t>.</w:t></w:r></w:p>
<w:p><w:r><w:t>Erster Punkt</w:t></w:r></w:p>
</w:body></w:document>`
	// A style is what makes a heading a heading: the paragraph names a style,
	// and the style's name carries the level. Without this part Word's own
	// "Heading1" would arrive as a style id nobody can read.
	const styles = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
<w:style w:type="paragraph" w:styleId="Heading1"><w:name w:val="heading 1"/></w:style>
<w:style w:type="paragraph" w:styleId="Standard"><w:name w:val="Standard"/></w:style>
</w:styles>`
	const types = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
<Default Extension="xml" ContentType="application/xml"/>
<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>
</Types>`

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range map[string]string{
		"[Content_Types].xml": types,
		"word/styles.xml":     styles,
		"word/document.xml":   document,
	} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

// TestDOCXIsReadAsAPage: a Word document is a ZIP of word processing XML with
// structure in it - a heading is a heading, a list is a list. The browser lays
// that out as a page instead of a rebuilt text.
func TestDOCXIsReadAsAPage(t *testing.T) {
	file := filepath.Join(t.TempDir(), "probe.docx")
	if err := os.WriteFile(file, buildDOCX(t), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := Load(ctx, fetch.New(), file, 70)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	text := pageText(p)
	for _, want := range []string{"Kapitel eins", "Ein Absatz mit fettem Wort.", "Erster Punkt"} {
		if !strings.Contains(text, want) {
			t.Errorf("page text lacks %q:\n%s", want, text)
		}
	}
	heading := false
	for _, l := range p.Lines {
		if l.Heading == 1 && strings.Contains(l.Text, "Kapitel eins") {
			heading = true
		}
	}
	if !heading {
		t.Errorf("the heading did not become a heading: h would not find it")
	}
}

// TestDOCXWithNoBodyIsReported: a ZIP without word/document.xml is not a Word
// document, and saying so beats an empty page.
func TestDOCXWithNoBodyIsReported(t *testing.T) {
	file := filepath.Join(t.TempDir(), "leer.docx")
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("word/document.xml")
	if err != nil {
		t.Fatalf("zip create: %v", err)
	}
	if _, err := w.Write([]byte("<w:document/>")); err != nil {
		t.Fatalf("zip write: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	if err := os.WriteFile(file, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := Load(ctx, fetch.New(), file, 70); err == nil {
		t.Fatalf("a document without a body was read without complaint")
	}
}
