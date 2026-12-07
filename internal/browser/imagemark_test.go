package browser

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gurucoyote/suntoad/fetch"
)

// pngBytes is a 4x2 red picture, small enough to inline as a data URL.
func pngBytes(t *testing.T) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 40, 20))
	for x := range 40 {
		for y := range 20 {
			img.Set(x, y, color.RGBA{R: 200, A: 255})
		}
	}
	// One buffer, then one encoding: png writes in chunks, and encoding each
	// chunk on its own would break the base64 alignment.
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png: %v", err)
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

// TestImageShowsItsAltText is the acceptance of Martin's request of
// 2026-11-19: at the terminal, where the picture stands, the page's own
// description is read out instead of silence.
func TestImageShowsItsAltText(t *testing.T) {
	data := "data:image/png;base64," + string(pngBytes(t))
	page := `<!doctype html><html lang="de"><body><h1>Mit Bild</h1>
<p>Vor dem Bild.</p>
<img src="` + data + `" alt="Ein rotes Rechteck">
<p>Nach dem Bild.</p>
<img src="` + data + `" alt="">
</body></html>`
	p := loadPage(t, page)
	lines := texts(p)

	at := -1
	for i, l := range lines {
		if strings.Contains(l, "[Image:") {
			if at >= 0 {
				t.Fatalf("two image lines, one image has no alt:\n%s", strings.Join(lines, "\n"))
			}
			at = i
		}
	}
	if at < 0 {
		t.Fatalf("no image line:\n%s", strings.Join(lines, "\n"))
	}
	if got := lines[at]; got != "[Image: Ein rotes Rechteck]" {
		t.Errorf("image line = %q", got)
	}
	// It has to stand where the image stands, not at the top or the bottom.
	if at == 0 || !strings.Contains(lines[at-1], "Vor dem Bild") {
		var before string
		if at > 0 {
			before = lines[at-1]
		}
		t.Errorf("image line sits after %q, want right after the text before it", before)
	}
	if at+1 >= len(lines) || !strings.Contains(lines[at+1], "Nach dem Bild") {
		var after string
		if at+1 < len(lines) {
			after = lines[at+1]
		}
		t.Errorf("image line is followed by %q, want the text after it", after)
	}
}

// TestLocalPageLoadsItsOwnImage guards the file root: without it the engine
// cannot resolve "bild.png" next to a local page, the image never loads and the
// reader gets no line for it (measured before the fix: no img box at all).
func TestLocalPageLoadsItsOwnImage(t *testing.T) {
	dir := t.TempDir()
	img := image.NewRGBA(image.Rect(0, 0, 4, 2))
	for x := range 4 {
		for y := range 2 {
			img.Set(x, y, color.RGBA{B: 200, A: 255})
		}
	}
	f, err := os.Create(filepath.Join(dir, "bild.png"))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode: %v", err)
	}
	f.Close()
	page := `<!doctype html><html><body><p>Text.</p><img src="bild.png" alt="Blaues Feld"></body></html>`
	if err := os.WriteFile(filepath.Join(dir, "seite.html"), []byte(page), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := Load(ctx, fetch.New(), filepath.Join(dir, "seite.html"), 70)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !strings.Contains(strings.Join(texts(p), "\n"), "[Image: Blaues Feld]") {
		t.Errorf("the local image did not arrive:\n%s", strings.Join(texts(p), "\n"))
	}
}

// TestImageLineKeepsTheAddress is what :saveImage needs (suntoad-lnv.2): the
// image line carries the picture's absolute address, so the command can fetch
// it without asking the engine and without knowing the page. A relative src is
// resolved against the page's base, a data URL stays what it is.
func TestImageLineKeepsTheAddress(t *testing.T) {
	page := `<!doctype html><html lang="de"><body><h1>Bild</h1>
<img src="bilder/sonne.png" alt="Sonne" width="40" height="20">
</body></html>`
	p := loadPageFromServer(t, page)
	found := false
	for _, l := range p.Lines {
		if l.Image == "" {
			continue
		}
		found = true
		if !strings.HasSuffix(l.Image, "/artikel/bilder/sonne.png") || !strings.HasPrefix(l.Image, "http://") {
			t.Errorf("Line.Image = %q, want the absolute address ending in /artikel/bilder/sonne.png", l.Image)
		}
	}
	if !found {
		t.Fatal("no line carries an image address")
	}

	data := "data:image/png;base64," + string(pngBytes(t))
	p = loadPage(t, `<!doctype html><html lang="de"><body><img src="`+data+`" alt="Rechteck"></body></html>`)
	for _, l := range p.Lines {
		if l.Image != "" && !strings.HasPrefix(l.Image, "data:image/png;base64,") {
			t.Errorf("a data URL was rewritten to %q", l.Image)
		}
	}
}

// loadPageFromServer serves the page from a real HTTP address, so a relative
// src has a base to resolve against.
func loadPageFromServer(t *testing.T, html string) *Page {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/bilder/sonne.png") {
			w.Header().Set("Content-Type", "image/png")
			w.Write([]byte{0x89, 0x50, 0x4E, 0x47})
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(html))
	}))
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := Load(ctx, fetch.New(), srv.URL+"/artikel/seite.html", 70)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return p
}
