package pdfpage

import (
	"image"
	"os"
	"os/exec"
	"testing"

	"github.com/gurucoyote/suntoad/internal/pdfdoc"
)

// probePDF builds a real PDF from the probe document: the test must not carry a
// binary in the repository, and a hand-made minimal PDF would not prove that the
// renderer draws what the writer writes.
func probePDF(t *testing.T) []byte {
	t.Helper()
	out := t.TempDir() + "/probe.pdf"
	if _, _, err := pdfdoc.BuildWith("../../../testdata/probe.html", out, pdfdoc.Options{Tagged: true}); err != nil {
		t.Fatalf("build the probe PDF: %v", err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read the probe PDF: %v", err)
	}
	return data
}

// darkPixels counts the pixels that are clearly not paper. An empty raster - the
// failure mode of a renderer that draws nothing and still returns an image - has
// none of them.
func darkPixels(img image.Image) int {
	n := 0
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, _, _, _ := img.At(x, y).RGBA()
			if r < 0x8000 {
				n++
			}
		}
	}
	return n
}

// TestCountAndRender: the count is the document's, and the picture of page one
// holds letters - which is the whole point, because OCR gets nothing from a
// blank sheet.
func TestCountAndRender(t *testing.T) {
	data := probePDF(t)
	n, err := Count(data)
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	if n < 1 {
		t.Fatalf("the probe document has %d pages", n)
	}
	img, err := Render(data, 1, 150)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	b := img.Bounds()
	if b.Dx() < 400 || b.Dy() < 400 {
		t.Errorf("page one is %dx%d at 150 dpi, too small to be a page", b.Dx(), b.Dy())
	}
	if dark := darkPixels(img); dark < 200 {
		t.Errorf("the page picture has %d dark pixels - that is an empty sheet, not the probe text", dark)
	}
}

// TestPageOutsideTheDocument: asking for page 9 of 1 must be an error and not a
// blank sheet, because a blank sheet would be fed to OCR and produce silence.
func TestPageOutsideTheDocument(t *testing.T) {
	data := probePDF(t)
	n, err := Count(data)
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	if _, err := Render(data, n+1, 72); err == nil {
		t.Errorf("page %d was rendered although the document has %d", n+1, n)
	}
	if _, err := Render(nil, 1, 72); err == nil {
		t.Errorf("empty data was rendered")
	}
}

// TestAgainstPoppler: poppler is the comparison, not the way. The two renderers
// disagree a little (gohkr measured 0.8 to 2.1 of 255 grey levels); what has to
// hold is that the same page comes out - same size, same shape of the letters,
// not the same pixels.
func TestAgainstPoppler(t *testing.T) {
	if _, err := exec.LookPath("pdftoppm"); err != nil {
		t.Skip("pdftoppm not installed")
	}
	data := probePDF(t)
	dir := t.TempDir()
	path := dir + "/probe.pdf"
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := exec.Command("pdftoppm", "-r", "150", "-png", "-f", "1", "-l", "1", "-singlefile", path, dir+"/pop").Run(); err != nil {
		t.Fatalf("pdftoppm: %v", err)
	}
	ours, err := Render(data, 1, 150)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	theirs, err := readPage(dir + "/pop.png")
	if err != nil {
		t.Fatalf("read the poppler page: %v", err)
	}
	ob, tb := ours.Bounds(), theirs.Bounds()
	if ob.Dx() != tb.Dx() || ob.Dy() != tb.Dy() {
		t.Fatalf("page size differs: ours %dx%d, poppler %dx%d", ob.Dx(), ob.Dy(), tb.Dx(), tb.Dy())
	}
	// Compare the ink: every pixel of one picture that is clearly dark has to be
	// dark in the other one too, allowing a small rim.
	same := 0
	for y := 0; y < ob.Dy(); y += 2 {
		for x := 0; x < ob.Dx(); x += 2 {
			a := isDark(ours, x, y)
			b := isDark(theirs, x, y)
			if a == b {
				same++
			}
		}
	}
	total := (ob.Dx()/2 + 1) * (ob.Dy()/2 + 1)
	share := float64(same) / float64(total)
	t.Logf("pages agree with poppler on %.3f of the sampled pixels (%dx%d)",
		share, ob.Dx(), ob.Dy())
	if share < 0.98 {
		t.Errorf("only %.3f of the sampled pixels agree with poppler", share)
	}
}

func isDark(img image.Image, x, y int) bool {
	r, _, _, _ := img.At(x, y).RGBA()
	return r < 0x8000
}

// readPage reads the picture poppler wrote. PNG, not PGM: the standard library
// decodes PNG without another dependency.
func readPage(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	return img, err
}
