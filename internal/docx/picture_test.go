package docx

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/png"
	"sort"
	"strings"
	"testing"
)

// pngData is a 60x30 red picture, base64, ready for a data: URL.
func pngData(t *testing.T) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 60, 30))
	for x := 0; x < 60; x++ {
		for y := 0; y < 30; y++ {
			img.Set(x, y, color.RGBA{R: 200, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png: %v", err)
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func partNames(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// TestImagesAreEmbedded is the acceptance: a picture on the page arrives in the
// .docx as a picture, with its own part in the package, a relationship, a
// content type and a size - not as a description instead.
func TestImagesAreEmbedded(t *testing.T) {
	data := "data:image/png;base64," + pngData(t)
	page := `<html><body><h1>Bild</h1><p>Text.</p>
<img src="` + data + `" alt="Ein rotes Rechteck"></body></html>`
	load := func(u string) ([]byte, error) {
		_, b64, ok := strings.Cut(u, ",")
		if !ok || !strings.HasPrefix(u, "data:image/png;base64,") {
			return nil, errors.New("unerwartete Adresse: " + u)
		}
		return base64.StdEncoding.DecodeString(b64)
	}
	var buf bytes.Buffer
	if err := FromHTMLImages(&buf, []byte(page), "", load); err != nil {
		t.Fatalf("FromHTMLImages: %v", err)
	}
	p := parts(t, buf.Bytes())

	if _, ok := p["word/media/bild1.png"]; !ok {
		t.Fatalf("the picture is not in the package: %v", partNames(p))
	}
	doc := p["word/document.xml"]
	if n := strings.Count(doc, "<w:drawing>"); n != 1 {
		t.Errorf("drawings: %d, want 1", n)
	}
	// A drawing inside an open paragraph is a nested paragraph, and the picture
	// disappears from the page (measured 2026-11-19 with LibreOffice).
	if strings.Contains(doc, "<w:p><w:p>") {
		t.Errorf("nested paragraph around the drawing:\n%s", doc)
	}
	if !strings.Contains(doc, `descr="Ein rotes Rechteck"`) {
		t.Errorf("the alt text did not reach the picture")
	}
	// 60x30 CSS pixels at 9525 EMU each.
	if !strings.Contains(doc, `cx="571500" cy="285750"`) {
		t.Errorf("picture size wrong:\n%s", doc)
	}
	if !strings.Contains(p["[Content_Types].xml"], `Extension="png" ContentType="image/png"`) {
		t.Errorf("content types lack the picture's default:\n%s", p["[Content_Types].xml"])
	}
	rels := p["word/_rels/document.xml.rels"]
	if !strings.Contains(rels, `relationships/image" Target="media/bild1.png"`) {
		t.Errorf("relationship to the picture missing:\n%s", rels)
	}
	for _, id := range relIDs(doc) {
		if !strings.Contains(rels, `Id="`+id+`"`) {
			t.Errorf("body uses %s, the relationship part does not define it", id)
		}
	}
}

// TestUnreachableImageKeepsItsDescription: when the bytes cannot be had, the
// reader still learns what stood there instead of facing a hole.
func TestUnreachableImageKeepsItsDescription(t *testing.T) {
	page := `<html><body><img src="https://example.com/x.png" alt="Nicht erreichbar"></body></html>`
	load := func(string) ([]byte, error) { return nil, errors.New("kein Netz") }
	var buf bytes.Buffer
	if err := FromHTMLImages(&buf, []byte(page), "https://example.com/", load); err != nil {
		t.Fatalf("FromHTMLImages: %v", err)
	}
	p := parts(t, buf.Bytes())
	if hasMedia(p) {
		t.Errorf("a picture part was written although none loaded: %v", partNames(p))
	}
	if !strings.Contains(p["word/document.xml"], "[Nicht erreichbar]") {
		t.Errorf("description missing:\n%s", p["word/document.xml"])
	}
}

// TestUndecodableImageKeepsItsDescription: bytes that are no picture Word knows
// are not embedded under a wrong extension.
func TestUndecodableImageKeepsItsDescription(t *testing.T) {
	page := `<html><body><img src="bild.svg" alt="Ein Kreis"></body></html>`
	load := func(string) ([]byte, error) { return []byte("<svg/>"), nil }
	var buf bytes.Buffer
	if err := FromHTMLImages(&buf, []byte(page), "https://example.com/", load); err != nil {
		t.Fatalf("FromHTMLImages: %v", err)
	}
	p := parts(t, buf.Bytes())
	if hasMedia(p) {
		t.Errorf("a non-picture became a part: %v", partNames(p))
	}
	if !strings.Contains(p["word/document.xml"], "[Ein Kreis]") {
		t.Errorf("description missing")
	}
}

// TestPictureWidthIsCapped keeps a wide photo inside the page: its width is
// clamped to the text area, the height follows, so the aspect ratio holds.
func TestPictureWidthIsCapped(t *testing.T) {
	// 3000x1000 pixels is three times the page's text width.
	img := image.NewRGBA(image.Rect(0, 0, 3000, 1000))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png: %v", err)
	}
	d := New()
	if !d.Drawing(buf.Bytes(), "") {
		t.Fatalf("Drawing refused a valid png")
	}
	doc := d.body.String()
	want := `cx="` + itoa(contentWidthEMU) + `"`
	if !strings.Contains(doc, want) {
		t.Errorf("width not capped to %s:\n%s", want, doc)
	}
	// Height must be a third of the width: 3000x1000 stays 3:1.
	if !strings.Contains(doc, `cy="`+itoa(contentWidthEMU/3)+`"`) {
		t.Errorf("height does not follow the aspect ratio:\n%s", doc)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

// hasMedia reports whether the package carries a picture part.
func hasMedia(p map[string]string) bool {
	for name := range p {
		if strings.HasPrefix(name, "word/media/") {
			return true
		}
	}
	return false
}
