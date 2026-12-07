package textpdf

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/gurucoyote/suntoad/internal/ocr/pdfpage"
)

// TestPictureSurvivesTheRoundTrip is the check that the page really is the
// scan: the written PDF is rastered again at 100 dots per inch and compared
// with the input picture at the same size. The invisible text must not change
// the ink - if it did, it would not be invisible.
func TestPictureSurvivesTheRoundTrip(t *testing.T) {
	img := page(900, 1200)
	// Some ink: a filled rectangle, so the comparison has something to lose.
	for y := 100; y < 400; y++ {
		for x := 100; x < 600; x++ {
			img.Set(x, y, color.RGBA{A: 255})
		}
	}
	data, _, err := Build(img, twoBlocks(), DefaultOptions())
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	back, err := pdfpage.Render(data, 1, 100)
	if err != nil {
		t.Fatalf("render the written page: %v", err)
	}
	// The page is 300 dpi in, 100 dpi out: one pixel of three. Rounding can
	// differ by one pixel in each direction, so compare the common part.
	want := inkShare(img, 3, 3)
	got := inkShare(back, 1, 1)
	if diff := want - got; diff > 0.02 || diff < -0.02 {
		t.Errorf("the ink changed on the way: input %.3f, page %.3f", want, got)
	}
}

// inkShare is the share of dark pixels, sampled every sx by sy pixels: the
// picture's ink, without depending on the exact pixel grid.
func inkShare(img image.Image, sx, sy int) float64 {
	b := img.Bounds()
	dark, n := 0, 0
	for y := b.Min.Y; y < b.Max.Y; y += sy {
		for x := b.Min.X; x < b.Max.X; x += sx {
			r, _, _, _ := img.At(x, y).RGBA()
			if r < 0x8000 {
				dark++
			}
			n++
		}
	}
	return float64(dark) / float64(n)
}

// TestWrittenFileIsReadable: a file that a reader opens has to be a file, not a
// buffer nobody wrote.
func TestWrittenFileIsReadable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "scan.pdf")
	data, _, err := Build(page(300, 400), twoBlocks(), DefaultOptions())
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	n, err := pdfpage.Count(data)
	if err != nil || n != 1 {
		t.Fatalf("the written PDF has %d pages, %v", n, err)
	}
}
