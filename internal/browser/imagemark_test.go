package browser

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"joshua/fetch"
)

// pngBytes is a 4x2 red picture, small enough to inline as a data URL.
func pngBytes(t *testing.T) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 40, 20))
	for x := 0; x < 40; x++ {
		for y := 0; y < 20; y++ {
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
		if strings.Contains(l, "[Bild:") {
			if at >= 0 {
				t.Fatalf("two image lines, one image has no alt:\n%s", strings.Join(lines, "\n"))
			}
			at = i
		}
	}
	if at < 0 {
		t.Fatalf("no image line:\n%s", strings.Join(lines, "\n"))
	}
	if got := lines[at]; got != "[Bild: Ein rotes Rechteck]" {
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
	for x := 0; x < 4; x++ {
		for y := 0; y < 2; y++ {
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
	if !strings.Contains(strings.Join(texts(p), "\n"), "[Bild: Blaues Feld]") {
		t.Errorf("the local image did not arrive:\n%s", strings.Join(texts(p), "\n"))
	}
}
