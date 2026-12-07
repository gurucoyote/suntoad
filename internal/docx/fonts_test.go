package docx

import (
	"bytes"
	"strings"
	"testing"

	"github.com/gurucoyote/suntoad/internal/webfonts"
)

// TestFontsAreEmbedded is the acceptance: the font programs travel with the
// file, or the document asks the reader's machine for a face it may not have.
func TestFontsAreEmbedded(t *testing.T) {
	page := `<html><body><h1>Titel</h1><p>Text mit <code>code</code>.</p></body></html>`
	var buf bytes.Buffer
	if err := FromHTML(&buf, []byte(page), "https://example.com/"); err != nil {
		t.Fatalf("FromHTML: %v", err)
	}
	p := parts(t, buf.Bytes())

	// One part per face, obfuscated as the format demands.
	faces := 0
	for _, fam := range webfonts.Book() {
		faces += len(fam.Faces)
	}
	fonts := 0
	for name := range p {
		if strings.HasPrefix(name, "word/fonts/") && strings.HasSuffix(name, ".odttf") {
			fonts++
		}
	}
	if fonts != faces {
		t.Errorf("font parts: %d, want %d", fonts, faces)
	}
	ft := p["word/fontTable.xml"]
	for _, want := range []string{`w:name="Lora"`, `w:name="Go Mono"`, "w:embedRegular", "w:embedBold", "w:embedItalic", "w:fontKey="} {
		if !strings.Contains(ft, want) {
			t.Errorf("fontTable.xml lacks %q", want)
		}
	}
	rels := p["word/_rels/fontTable.xml.rels"]
	if n := strings.Count(rels, "relationships/font"); n != faces {
		t.Errorf("font relationships: %d, want %d", n, faces)
	}
	// Every r:id the table names has to be defined where it is looked up,
	// otherwise the part is unreachable.
	for _, id := range relIDs(ft) {
		if !strings.Contains(rels, `Id="`+id+`"`) {
			t.Errorf("fontTable uses %s, its relationship part does not define it", id)
		}
	}
	ct := p["[Content_Types].xml"]
	for _, want := range []string{`Extension="odttf"`, `PartName="/word/fontTable.xml"`} {
		if !strings.Contains(ct, want) {
			t.Errorf("content types lack %q", want)
		}
	}
	if !strings.Contains(p["word/_rels/document.xml.rels"], "relationships/fontTable") {
		t.Errorf("the document does not relate the font table")
	}
	if !strings.Contains(p["word/styles.xml"], `w:ascii="Lora"`) ||
		!strings.Contains(p["word/styles.xml"], `w:ascii="Go Mono"`) {
		t.Errorf("the styles do not name the embedded families")
	}
}

// TestFontsSurviveObfuscation proves the bytes in the package are the font
// again: the obfuscation is reversible with the GUID, and the result has to be
// the program that was embedded.
func TestFontsSurviveObfuscation(t *testing.T) {
	fam := webfonts.Book()[0]
	orig := fam.Faces[0].TTF
	guid := fontGUID(1)
	hidden := obfuscate(orig, guid)
	if bytes.Equal(hidden[:32], orig[:32]) {
		t.Fatalf("the first bytes were not obfuscated")
	}
	// The rest of the program is untouched.
	if !bytes.Equal(hidden[32:], orig[32:]) {
		t.Fatalf("bytes after the first 32 were changed")
	}
	back := deobfuscate(hidden, guid)
	if !bytes.Equal(back, orig) {
		t.Fatalf("deobfuscation does not restore the font")
	}
	// A wrong key must not restore it: otherwise the test proves nothing.
	if other := deobfuscate(hidden, fontGUID(2)); bytes.Equal(other, orig) {
		t.Fatalf("a different GUID restored the same bytes")
	}
}

// TestFontsMayBeEmbedded checks the licence of what we ship: the OS/2 fsType
// bit has to allow embedding, or the file must not carry the program at all.
func TestFontsMayBeEmbedded(t *testing.T) {
	for _, fam := range webfonts.Book() {
		for _, f := range fam.Faces {
			fs, ok := webfonts.FS(f.TTF)
			if !ok {
				t.Errorf("%s %s: no OS/2 table, cannot tell whether embedding is allowed", fam.Name, f.Style)
				continue
			}
			if fs&0x0002 != 0 { // bit 1: restricted licence, embedding forbidden
				t.Errorf("%s %s: fsType %d forbids embedding", fam.Name, f.Style, fs)
			}
		}
	}
}
