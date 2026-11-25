package docxhtml

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
)

// buildDOCX assembles the smallest package that carries a second-level
// heading, a bold word and a two-column table. It is built here instead of
// kept as a fixture: a test that ships an opaque file cannot say what it
// asserts.
func buildDOCX(t *testing.T, parts map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range parts {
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

const testDocument = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>
<w:p><w:pPr><w:pStyle w:val="Heading2"/></w:pPr><w:r><w:t>Kapitel zwei</w:t></w:r></w:p>
<w:p><w:r><w:t>Ein Absatz mit </w:t></w:r><w:r><w:rPr><w:b/></w:rPr><w:t>fettem Wort</w:t></w:r><w:r><w:t>.</w:t></w:r></w:p>
<w:tbl>
<w:tr><w:tc><w:p><w:r><w:t>Spalte A</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>Spalte B</w:t></w:r></w:p></w:tc></w:tr>
<w:tr><w:tc><w:p><w:r><w:t>1</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>2</w:t></w:r></w:p></w:tc></w:tr>
</w:tbl>
</w:body></w:document>`

const testStyles = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
<w:style w:type="paragraph" w:styleId="Heading2"><w:name w:val="heading 2"/></w:style>
<w:style w:type="paragraph" w:styleId="Standard"><w:name w:val="Standard"/></w:style>
</w:styles>`

const testTypes = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
<Default Extension="xml" ContentType="application/xml"/>
<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>
</Types>`

// TestHTMLKeepsTheStructure: what a screenreader hears as a heading, a bold
// word and a table must be exactly that in the HTML - the browser later builds
// its jump index from these tags. A level that slips (h2 read as a paragraph)
// loses the key h, not just a font.
func TestHTMLKeepsTheStructure(t *testing.T) {
	html, err := HTML(buildDOCX(t, map[string]string{
		"[Content_Types].xml": testTypes,
		"word/styles.xml":     testStyles,
		"word/document.xml":   testDocument,
	}))
	if err != nil {
		t.Fatalf("HTML: %v", err)
	}
	for _, want := range []string{
		"<h2>Kapitel zwei</h2>",
		"<strong>fettem Wort</strong>",
		"<table>",
		"<thead>",
		"<th>Spalte A</th>",
		"<td>1</td>",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the HTML does not carry %q:\n%s", want, html)
		}
	}
	// The heading must not arrive as a plain paragraph: that is the negative
	// control for the h2 above, and it is the mistake a reader makes when the
	// style name is not resolved.
	if strings.Contains(html, "<p>Kapitel zwei</p>") {
		t.Error("the heading came out as a paragraph")
	}
}

// TestHTMLOfAPackageWithoutABodyFails: a ZIP that is not a Word document is an
// error with a name, not an empty page - an empty page looks like a broken
// reader, and the caller cannot tell the difference.
func TestHTMLOfAPackageWithoutABodyFails(t *testing.T) {
	html, err := HTML(buildDOCX(t, map[string]string{"[Content_Types].xml": testTypes}))
	if err == nil {
		t.Fatalf("a package without word/document.xml was read as a page: %q", html)
	}
	if html != "" {
		t.Errorf("a failed read still returned HTML: %q", html)
	}
	if !strings.Contains(err.Error(), "not a Word document") {
		t.Errorf("the error does not name the problem: %v", err)
	}
}

// TestHTMLOfGarbageFails: bytes that are not a ZIP at all are the same class of
// mistake - and they must not panic.
func TestHTMLOfGarbageFails(t *testing.T) {
	if html, err := HTML([]byte("das ist kein docx")); err == nil {
		t.Fatalf("garbage was read as a document: %q", html)
	}
}
