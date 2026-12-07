package docout

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gurucoyote/suntoad/internal/doc"
)

// TestPDFWritesATaggedFile: a small page becomes a PDF with the structure of the
// source, the suffix is added when it is missing, and the message names the file.
func TestPDFWritesATaggedFile(t *testing.T) {
	dir := t.TempDir()
	d := doc.Document{
		HTML:  []byte(`<html lang="de"><body><h1>Kapitel</h1><p>Ein Absatz und <a href="https://example.com/">ein Verweis</a>.</p></body></html>`),
		Base:  "https://example.com/",
		Title: "Probe",
	}
	name := filepath.Join(dir, "probe")
	res, err := PDF(context.Background(), d, name)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(res.Path, ".pdf") {
		t.Fatalf("path = %q, the suffix was not added", res.Path)
	}
	info, err := os.Stat(res.Path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() < 1000 {
		t.Fatalf("the PDF is %d bytes", info.Size())
	}
	if res.Bytes != info.Size() {
		t.Fatalf("the result says %d bytes, the file has %d", res.Bytes, info.Size())
	}
	if res.Glyphs == 0 || res.Links != 1 {
		t.Fatalf("numbers: %d glyphs, %d links", res.Glyphs, res.Links)
	}
	if !strings.Contains(res.Message, res.Path) || !strings.Contains(res.Message, "getaggt") {
		t.Fatalf("message = %q", res.Message)
	}
	raw, err := os.ReadFile(res.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(raw), "%PDF") {
		t.Fatalf("not a PDF")
	}
}

// TestHTMLFileWritesTheMarkupAsItStands: the file is byte for byte the markup, so
// a script-built page can be handed to another tool.
func TestHTMLFileWritesTheMarkupAsItStands(t *testing.T) {
	dir := t.TempDir()
	markup := "<html><body><div id=\"app\">gebaut</div></body></html>"
	res, err := HTMLFile(context.Background(), doc.Document{HTML: []byte(markup), Base: "https://example.com/"}, filepath.Join(dir, "seite"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(res.Path)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != markup {
		t.Fatalf("the file differs from the markup:\n%s", raw)
	}
}

// TestDOCXWritesAWordFile: the ZIP magic and a size a Word file has.
func TestDOCXWritesAWordFile(t *testing.T) {
	dir := t.TempDir()
	d := doc.Document{
		HTML:  []byte(`<html lang="de"><body><h1>Kapitel</h1><p>Ein Absatz.</p></body></html>`),
		Base:  "https://example.com/",
		Title: "Probe",
	}
	res, err := DOCX(context.Background(), d, filepath.Join(dir, "probe"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(res.Path)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) < 4 || string(raw[:2]) != "PK" {
		t.Fatalf("not a ZIP file")
	}
	if !strings.Contains(res.Message, "geschrieben") {
		t.Fatalf("message = %q", res.Message)
	}
}

// TestFileNameIsMadeFromTheTitle: apertures of the naming, which used to be in
// cmd/st and belonged to nobody in particular.
func TestFileNameIsMadeFromTheTitle(t *testing.T) {
	cases := []struct {
		title, base, suffix, want string
	}{
		{"Ein: Titel/mit Zeichen", "https://example.com/x", ".pdf", "Ein- Titel-mit Zeichen.pdf"},
		{"", "https://example.com/blog/artikel", ".pdf", "example.com-blog-artikel.pdf"},
		{"", "https://example.com/", ".pdf", "example.com.pdf"},
		{"", "", ".pdf", "seite.pdf"},
		{"Titel", "", ".html", "Titel.html"},
	}
	for _, c := range cases {
		if got := FileName(c.title, c.base, c.suffix); got != c.want {
			t.Errorf("FileName(%q, %q, %q) = %q, want %q", c.title, c.base, c.suffix, got, c.want)
		}
	}
}

// TestNameKeepsANameAndTheSuffix: a name that is given stays, and the suffix is
// added once.
func TestNameKeepsANameAndTheSuffix(t *testing.T) {
	d := doc.Document{Title: "Titel", Base: "https://example.com/"}
	got := Name(d, "/tmp/bericht.pdf", ".pdf")
	if got != "/tmp/bericht.pdf" {
		t.Fatalf("got %q", got)
	}
	if got := Name(d, "", ".docx"); !strings.HasSuffix(got, "Titel.docx") {
		t.Fatalf("got %q", got)
	}
}
