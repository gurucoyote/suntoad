package docx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"strings"
	"testing"
)

const probe = `<!doctype html><html lang="de"><head><title>Probe</title>
<style>body{color:red}</style><script>var x = "<p>nicht im Dokument</p>";</script>
</head><body>
<h1>Titel</h1>
<p>Ein Absatz mit <strong>fett</strong>, <em>kursiv</em> und <code>code</code>.</p>
<p>Ein <a href="https://example.com/x?a=1&amp;b=2">Verweis auf Beispiel</a>, eine
<a href="mailto:niemand@example.com">Adresse</a>, ein <a href="#titel">Sprung</a>
und ein <a href="/docs/zwei.html">relativer Weg</a>.</p>
<ul><li>eins</li><li>zwei</li></ul>
<ol><li>erster</li><li>zweiter</li></ol>
<ol><li>neu eins</li><li>neu zwei</li></ol>
<table><thead><tr><th>Spalte</th><th>Wert</th></tr></thead>
<tbody><tr><td>a</td><td>1</td></tr></tbody></table>
<pre>func main() {
	fmt.Println("hallo")
}</pre>
<blockquote><p>Zitat.</p></blockquote>
<img alt="Ein Bild">
</body></html>`

// parts reads the .docx back into its XML parts and checks each one parses.
func parts(t *testing.T, data []byte) map[string]string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("zip: %v", err)
	}
	out := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open %s: %v", f.Name, err)
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatalf("read %s: %v", f.Name, err)
		}
		// Only the XML parts are checked: a picture is bytes, and the zip
		// reader reads it the same way.
		if strings.HasSuffix(f.Name, ".xml") || strings.HasSuffix(f.Name, ".rels") {
			var v any
			if err := xml.Unmarshal(b, &v); err != nil {
				t.Errorf("%s is not well-formed XML: %v", f.Name, err)
			}
		}
		out[f.Name] = string(b)
	}
	return out
}

// TestHTMLLinksAreClickable is the acceptance of Martin's request of
// 2026-11-19: a link on a web page has to arrive in the .docx as a link a
// reader can follow, not as text with a lost address.
func TestHTMLLinksAreClickable(t *testing.T) {
	var buf bytes.Buffer
	if err := FromHTML(&buf, []byte(probe), "https://example.com/base/seite.html"); err != nil {
		t.Fatalf("FromHTML: %v", err)
	}
	p := parts(t, buf.Bytes())
	doc := p["word/document.xml"]
	rels := p["word/_rels/document.xml.rels"]

	// Four hrefs, one of them a fragment: three become hyperlinks.
	if n := strings.Count(doc, "<w:hyperlink "); n != 3 {
		t.Errorf("hyperlinks in document.xml: %d, want 3\n%s", n, doc)
	}
	for _, want := range []string{
		`Target="https://example.com/x?a=1&amp;b=2"`,
		`Target="mailto:niemand@example.com"`,
		// A relative href is resolved against the page it came from.
		`Target="https://example.com/docs/zwei.html"`,
		`TargetMode="External"`,
	} {
		if !strings.Contains(rels, want) {
			t.Errorf("document.xml.rels lacks %q:\n%s", want, rels)
		}
	}
	// Every r:id used in the body has to exist here, or the link shows and
	// does nothing when clicked.
	ids := relIDs(doc)
	if len(ids) != 3 {
		t.Fatalf("r:id values used: %v, want 3", ids)
	}
	for _, id := range ids {
		if !strings.Contains(rels, `Id="`+id+`"`) {
			t.Errorf("document.xml uses %s, the relationship part does not define it", id)
		}
	}
	if ids[0] == ids[1] || ids[1] == ids[2] {
		t.Errorf("two links share a relationship id: %v", ids)
	}
	// A link into the same document has nothing to open: its text stays, no
	// relationship without a part behind it.
	if strings.Contains(rels, `Target="#titel"`) {
		t.Errorf("a fragment link became a relationship:\n%s", rels)
	}
	if !strings.Contains(doc, "Sprung") {
		t.Errorf("fragment link text missing")
	}
	// The link text is what a reader sees.
	if !strings.Contains(doc, "Verweis auf Beispiel") {
		t.Errorf("link text missing from document.xml")
	}
	if !strings.Contains(p["word/styles.xml"], `w:styleId="Hyperlink"`) {
		t.Errorf("styles.xml defines no Hyperlink style")
	}
}

// TestDocumentDeclaresRelationshipNamespace guards the declaration that makes
// a hyperlink valid: without xmlns:r on w:document, the r:id inside the
// w:hyperlink is an unknown attribute and the whole file is refused (measured
// with LibreOffice: "source file could not be loaded", as soon as one link was
// in the document).
func TestDocumentDeclaresRelationshipNamespace(t *testing.T) {
	var buf bytes.Buffer
	if err := FromHTML(&buf, []byte(`<p><a href="https://example.com/x">x</a></p>`), "https://example.com/"); err != nil {
		t.Fatalf("FromHTML: %v", err)
	}
	doc := parts(t, buf.Bytes())["word/document.xml"]
	want := `xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
	if !strings.Contains(doc, want) {
		t.Errorf("document.xml lacks %s", want)
	}
}

// TestHTMLStructureArrives covers what a page has and a document needs: the
// heading level, the list markers, the table, the code block, and nothing from
// the head.
func TestHTMLStructureArrives(t *testing.T) {
	var buf bytes.Buffer
	if err := FromHTML(&buf, []byte(probe), "https://example.com/"); err != nil {
		t.Fatalf("FromHTML: %v", err)
	}
	p := parts(t, buf.Bytes())
	doc := p["word/document.xml"]
	for _, want := range []string{
		`<w:pStyle w:val="Heading1"/>`,
		`<w:b/>`,
		`<w:i/>`,
		`<w:tbl>`,
		`<w:numId w:val="2"/>`,  // bullets
		`<w:numId w:val="10"/>`, // first numbered list
		`<w:numId w:val="11"/>`, // second numbered list
		"hallo",
		"Zitat.",
		"[Ein Bild]",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("document.xml lacks %q", want)
		}
	}
	// Two numbered lists, two numbering instances: otherwise the second list
	// counts on from the first.
	num := p["word/numbering.xml"]
	if n := strings.Count(num, `<w:abstractNumId w:val="1"/>`); n != 2 {
		t.Errorf("numbered lists in numbering.xml: %d, want 2\n%s", n, num)
	}
	// Style and script text must not end up in the document.
	for _, unwanted := range []string{"color:red", "nicht im Dokument"} {
		if strings.Contains(doc, unwanted) {
			t.Errorf("head content leaked into the document: %q", unwanted)
		}
	}
}

// TestWhitespaceIsFolded keeps the source's line breaks out of the runs: an
// HTML paragraph handed over with indentation would otherwise carry it into
// Word, where it shows as a ragged line.
func TestWhitespaceIsFolded(t *testing.T) {
	source := "<p>\n  Ein   Absatz\n  mit Umbruch.\n</p>"
	d := New()
	if err := d.HTML([]byte(source), ""); err != nil {
		t.Fatalf("HTML: %v", err)
	}
	body := d.body.String()
	if !strings.Contains(body, ">Ein Absatz mit Umbruch.<") {
		t.Errorf("text not folded: %s", body)
	}
	if strings.Contains(body, "  ") {
		t.Errorf("double space survived: %s", body)
	}
}

// TestSpacesAroundInlineCode guards a real loss: the source "cmd <code>x</code>
// schreibt" came out as "cmdxschreibt", because folding the whitespace dropped
// the space that stood before the code span and the one behind it.
func TestSpacesAroundInlineCode(t *testing.T) {
	d := New()
	if err := d.HTML([]byte(`<p>cmd <code>x</code> schreibt</p>`), ""); err != nil {
		t.Fatalf("HTML: %v", err)
	}
	var got []string
	body := d.body.String()
	for {
		i := strings.Index(body, `preserve">`)
		if i < 0 {
			break
		}
		body = body[i+len(`preserve">`):]
		j := strings.Index(body, "<")
		if j < 0 {
			break
		}
		got = append(got, body[:j])
		body = body[j:]
	}
	joined := strings.Join(got, "|")
	if !strings.Contains(joined, "cmd|") || !strings.Contains(joined, "x|") {
		t.Fatalf("runs: %q", joined)
	}
	// The space before the code is its own run, the one after it belongs to
	// the next word.
	if joined != "cmd| |x| schreibt" {
		t.Errorf("runs: %q, want cmd| |x| schreibt", joined)
	}
}

// relIDs lists the r:id values a body uses, in order.
func relIDs(body string) []string {
	var out []string
	for {
		i := strings.Index(body, `r:id="`)
		if i < 0 {
			return out
		}
		body = body[i+len(`r:id="`):]
		j := strings.IndexByte(body, '"')
		if j < 0 {
			return out
		}
		out = append(out, body[:j])
		body = body[j:]
	}
}
