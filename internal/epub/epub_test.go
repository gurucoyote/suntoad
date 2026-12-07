package epub

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"strings"

	"github.com/gurucoyote/suntoad/internal/webfonts"
	"testing"
)

// open reads the book back the way a reader does: ZIP, first entry, parts.
func open(t *testing.T, data []byte) (map[string]string, []*zip.File) {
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
		out[f.Name] = string(b)
	}
	return out, zr.File
}

func pngDataURL(t *testing.T) (string, []byte) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 30, 20))
	for x := range 30 {
		for y := range 20 {
			img.Set(x, y, color.RGBA{G: 180, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png: %v", err)
	}
	b64 := base64.StdEncoding.EncodeToString(buf.Bytes())
	return "data:image/png;base64," + b64, buf.Bytes()
}

// TestBookIsAValidEPUB is the structural acceptance: what a reader checks
// before it shows anything.
func TestBookIsAValidEPUB(t *testing.T) {
	page := `<!doctype html><html lang="de"><head><title>Probe</title></head><body>
<h1>Erster Teil</h1><p>Ein Absatz mit <strong>fett</strong> und <a href="https://example.com/x">Verweis</a>.</p>
<h2>Unterteil</h2><ul><li>eins</li><li>zwei</li></ul>
<table><tr><th>A</th><th>B</th></tr><tr><td>1</td><td>2</td></tr></table>
<pre>code
zweite Zeile</pre></body></html>`
	var buf bytes.Buffer
	stats, err := FromHTML(&buf, []byte(page), "https://example.com/seite.html", Meta{}, nil)
	if err != nil {
		t.Fatalf("FromHTML: %v", err)
	}
	parts, files := open(t, buf.Bytes())

	// The first entry is the mimetype, stored, and says what it has to say.
	if files[0].Name != "mimetype" {
		t.Errorf("first entry is %q, want mimetype", files[0].Name)
	}
	if files[0].Method != zip.Store {
		t.Errorf("mimetype is compressed, a reader will not find it")
	}
	if got := parts["mimetype"]; got != "application/epub+zip" {
		t.Errorf("mimetype = %q", got)
	}
	// container.xml has to point at the package.
	if !strings.Contains(parts["META-INF/container.xml"], `full-path="OEBPS/content.opf"`) {
		t.Errorf("container.xml does not name the package")
	}
	// Every XML part has to parse: one unclosed tag makes the book unreadable.
	for name, body := range parts {
		if !strings.HasSuffix(name, ".xml") && !strings.HasSuffix(name, ".opf") && !strings.HasSuffix(name, ".xhtml") {
			continue
		}
		var v any
		if err := xml.Unmarshal([]byte(body), &v); err != nil {
			t.Errorf("%s is not well-formed: %v", name, err)
		}
	}
	opf := parts["OEBPS/content.opf"]
	for _, want := range []string{
		`version="3.0"`,
		`<dc:title>Probe</dc:title>`,
		`<dc:language>de</dc:language>`,
		`properties="nav"`,
		`<spine><itemref idref="text"/><itemref idref="colophon"/></spine>`,
	} {
		if !strings.Contains(opf, want) {
			t.Errorf("content.opf lacks %q", want)
		}
	}
	// Every file in OEBPS has to be in the manifest, or a reader ignores it.
	for name := range parts {
		if !strings.HasPrefix(name, "OEBPS/") || name == "OEBPS/content.opf" {
			continue
		}
		rel := strings.TrimPrefix(name, "OEBPS/")
		if !strings.Contains(opf, `href="`+rel+`"`) {
			t.Errorf("%s is not in the manifest", name)
		}
	}
	// And the other way round: a manifest entry that names no file is a broken
	// book as well.
	for _, href := range manifestHrefs(opf) {
		if _, ok := parts["OEBPS/"+href]; !ok {
			t.Errorf("manifest names %q, the file is missing", href)
		}
	}
	if stats.Images != 0 {
		t.Errorf("images: %d, want 0", stats.Images)
	}
	// The text carries the page's structure, as XHTML.
	text := parts["OEBPS/text.xhtml"]
	for _, want := range []string{"<h1", "Erster Teil", "<strong>fett</strong>", "<table>", "<pre>"} {
		if !strings.Contains(text, want) {
			t.Errorf("text.xhtml lacks %q", want)
		}
	}
	// The table of contents names both headings and an anchor in the text.
	nav := parts["OEBPS/nav.xhtml"]
	if !strings.Contains(nav, "Erster Teil") || !strings.Contains(nav, "Unterteil") {
		t.Errorf("nav.xhtml lacks the headings:\n%s", nav)
	}
	if !strings.Contains(text, `id="erster-teil"`) {
		t.Errorf("heading has no anchor the nav could point at:\n%s", text[:400])
	}
	if !strings.Contains(nav, `href="text.xhtml#erster-teil"`) {
		t.Errorf("nav does not point at the heading")
	}
}

// TestImagesGoIntoTheBook: a picture on the page is a file in the book, listed
// in the manifest and referenced from the text.
func TestImagesGoIntoTheBook(t *testing.T) {
	src, data := pngDataURL(t)
	page := `<html><body><h1>Bild</h1><p>Text.</p><img src="` + src + `" alt="Grünes Feld"></body></html>`
	load := func(u string) ([]byte, error) {
		if !strings.HasPrefix(u, "data:image/png;base64,") {
			return nil, errors.New("unerwartete Adresse: " + u)
		}
		return data, nil
	}
	var buf bytes.Buffer
	stats, err := FromHTML(&buf, []byte(page), "https://example.com/", Meta{}, load)
	if err != nil {
		t.Fatalf("FromHTML: %v", err)
	}
	if stats.Images != 1 {
		t.Errorf("images: %d, want 1", stats.Images)
	}
	parts, _ := open(t, buf.Bytes())
	if _, ok := parts["OEBPS/images/bild1.png"]; !ok {
		t.Fatalf("the picture is not a file in the book")
	}
	if !strings.Contains(parts["OEBPS/content.opf"], `href="images/bild1.png" media-type="image/png"`) {
		t.Errorf("the picture is not in the manifest")
	}
	text := parts["OEBPS/text.xhtml"]
	if !strings.Contains(text, `<img src="images/bild1.png" alt="Grünes Feld"/>`) {
		t.Errorf("the text does not reference the picture:\n%s", text)
	}
}

// TestUnreachableImageKeepsItsDescription: no picture, but the reader still
// learns what stood there.
func TestUnreachableImageKeepsItsDescription(t *testing.T) {
	page := `<html><body><img src="https://example.com/x.png" alt="Nicht erreichbar"></body></html>`
	load := func(string) ([]byte, error) { return nil, errors.New("kein Netz") }
	var buf bytes.Buffer
	if _, err := FromHTML(&buf, []byte(page), "https://example.com/", Meta{}, load); err != nil {
		t.Fatalf("FromHTML: %v", err)
	}
	parts, _ := open(t, buf.Bytes())
	if !strings.Contains(parts["OEBPS/text.xhtml"], `class="bild"`) ||
		!strings.Contains(parts["OEBPS/text.xhtml"], "Nicht erreichbar") {
		t.Errorf("description missing:\n%s", parts["OEBPS/text.xhtml"])
	}
}

// TestTOFNestsByLevel keeps a page with jumping heading levels readable: the
// tree nests under the nearest shallower heading, whatever the numbers are.
func TestTOFNestsByLevel(t *testing.T) {
	heads := []heading{
		{level: 1, text: "Eins", id: "eins"},
		{level: 3, text: "Drei", id: "drei"},
		{level: 4, text: "Vier", id: "vier"},
		{level: 2, text: "Zwei", id: "zwei"},
	}
	tree := tocTree(heads)
	// Eins is the only root: Zwei (level 2) is shallower than Vier but still
	// deeper than Eins, so it belongs under Eins and not beside it.
	if len(tree) != 1 {
		t.Fatalf("roots: %d, want 1 (Eins)", len(tree))
	}
	if len(tree[0].kids) != 2 {
		t.Fatalf("Eins carries %d entries, want Drei and Zwei", len(tree[0].kids))
	}
	if tree[0].kids[0].h.id != "drei" {
		t.Errorf("first child is %q, want drei", tree[0].kids[0].h.id)
	}
	if len(tree[0].kids[0].kids) != 1 || tree[0].kids[0].kids[0].h.id != "vier" {
		t.Errorf("Drei does not carry Vier")
	}
	if tree[0].kids[1].h.id != "zwei" {
		t.Errorf("second child is %q, want zwei", tree[0].kids[1].h.id)
	}
	if len(tree[0].kids[1].kids) != 0 {
		t.Errorf("Zwei should have no children")
	}
}

// manifestHrefs lists the href values of a package document.
func manifestHrefs(opf string) []string {
	var out []string
	rest := opf
	for {
		i := strings.Index(rest, `<item `)
		if i < 0 {
			return out
		}
		rest = rest[i:]
		j := strings.Index(rest, `>`)
		if j < 0 {
			return out
		}
		tag := rest[:j]
		rest = rest[j:]
		k := strings.Index(tag, `href="`)
		if k < 0 {
			continue
		}
		tag = tag[k+len(`href="`):]
		e := strings.IndexByte(tag, '"')
		if e < 0 {
			continue
		}
		out = append(out, tag[:e])
	}
}

// TestFontsTravelWithTheBook: the programs are files in the book, declared in
// the stylesheet with @font-face and listed in the manifest - all three, or a
// reader has no way to find them.
func TestFontsTravelWithTheBook(t *testing.T) {
	var buf bytes.Buffer
	stats, err := FromHTML(&buf, []byte(`<html><body><p>Text.</p></body></html>`), "", Meta{}, nil)
	if err != nil {
		t.Fatalf("FromHTML: %v", err)
	}
	faces := 0
	for _, fam := range webfonts.Book() {
		faces += len(fam.Faces)
	}
	if stats.Fonts != faces {
		t.Errorf("fonts: %d, want %d", stats.Fonts, faces)
	}
	parts, _ := open(t, buf.Bytes())
	css := parts["OEBPS/style.css"]
	opf := parts["OEBPS/content.opf"]
	n := 0
	for name := range parts {
		if !strings.HasPrefix(name, "OEBPS/fonts/") {
			continue
		}
		n++
		rel := strings.TrimPrefix(name, "OEBPS/")
		if !strings.Contains(opf, `href="`+rel+`" media-type="font/ttf"`) {
			t.Errorf("%s is not in the manifest as a font", name)
		}
		if !strings.Contains(css, `src: url("`+rel+`")`) {
			t.Errorf("%s has no @font-face rule", name)
		}
	}
	if n != faces {
		t.Errorf("font files: %d, want %d", n, faces)
	}
	if !strings.Contains(css, `font-family: "Lora", serif`) {
		t.Errorf("the body does not ask for the embedded family")
	}
}

// TestLicenceNoticeIsInTheBook: the terms travel with the programs, as a page
// the reader can reach - a licence nobody can find is no licence notice.
func TestLicenceNoticeIsInTheBook(t *testing.T) {
	var buf bytes.Buffer
	if _, err := FromHTML(&buf, []byte(`<html><body><p>Text.</p></body></html>`), "", Meta{}, nil); err != nil {
		t.Fatalf("FromHTML: %v", err)
	}
	parts, _ := open(t, buf.Bytes())
	col := parts["OEBPS/colophon.xhtml"]
	if col == "" {
		t.Fatalf("no colophon in the book")
	}
	for _, want := range []string{"Schriften und Lizenzen", webfonts.SansName, webfonts.MonoName, "Lizenz:"} {
		if !strings.Contains(col, want) {
			t.Errorf("colophon lacks %q", want)
		}
	}
	var v any
	if err := xml.Unmarshal([]byte(col), &v); err != nil {
		t.Errorf("colophon is not well-formed: %v", err)
	}
	if !strings.Contains(parts["OEBPS/content.opf"], `href="colophon.xhtml"`) {
		t.Errorf("the colophon is not in the manifest")
	}
}
