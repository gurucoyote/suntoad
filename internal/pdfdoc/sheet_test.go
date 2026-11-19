package pdfdoc

import (
	"image"
	"testing"

	"github.com/go-webengine/engine/css"
	"github.com/go-webengine/engine/paint"
)

// fakeCanvas keeps what a sheet lets through, without a PDF.
type fakeCanvas struct {
	glyphs []float64
	fills  []float64
	images []float64
}

func (f *fakeCanvas) Save()    {}
func (f *fakeCanvas) Restore() {}
func (f *fakeCanvas) Mark(paint.Mark) {
}
func (f *fakeCanvas) Clip(p *paint.Path, evenOdd bool) {
}
func (f *fakeCanvas) Fill(p *paint.Path, c css.Color, evenOdd bool) {
	if p != nil && len(p.Ops) > 0 {
		f.fills = append(f.fills, p.Ops[0].P[0].Y)
	}
}
func (f *fakeCanvas) Shade(s paint.Shading)                 {}
func (f *fakeCanvas) Image(img image.Image, dst paint.Rect) { f.images = append(f.images, dst.Y) }
func (f *fakeCanvas) Glyphs(run *paint.GlyphRun)            { f.glyphs = append(f.glyphs, run.Y) }

func glyphRun(y, size float64) *paint.GlyphRun {
	return &paint.GlyphRun{Y: y, Size: size, Glyphs: []paint.Glyph{{}, {}}}
}

// TestSheetKeepsOnlyItsPage is the lock on the page cut: a line above the page
// is dropped, a line that reaches past its bottom edge is dropped too (it
// belongs to the next page, and drawing it on both is how text gets read
// twice), and what stays is shifted to the page's own top.
func TestSheetKeepsOnlyItsPage(t *testing.T) {
	f := &fakeCanvas{}
	s := &sheet{c: f, top: 100, bottom: 200}
	for _, y := range []float64{
		90,  // above the page: the previous page's last line
		150, // on the page
		195, // baseline inside, but 195+4 = 199 does not reach past 200: on the page
		198, // 198+4 = 202 passes the bottom edge: the next page's line
		260, // below the page
	} {
		s.Glyphs(glyphRun(y, 16))
	}

	want := []float64{50, 95}
	if len(f.glyphs) != len(want) {
		t.Fatalf("kept %v, want %v", f.glyphs, want)
	}
	for i, w := range want {
		if f.glyphs[i] != w {
			t.Errorf("run %d: kept at y=%.1f, want %.1f", i, f.glyphs[i], w)
		}
	}
	if s.drawn != 4 {
		t.Errorf("drawn glyphs = %d, want 4 (two runs of two glyphs)", s.drawn)
	}
}

// TestSheetMovesFillsAndImages keeps the non-text drawings on their page.
func TestSheetMovesFillsAndImages(t *testing.T) {
	f := &fakeCanvas{}
	s := &sheet{c: f, top: 100, bottom: 200}

	var p paint.Path
	p.MoveTo(0, 120)
	p.LineTo(10, 180)
	s.Fill(&p, css.Color{}, false)

	s.Image(image.NewRGBA(image.Rect(0, 0, 1, 1)), paint.Rect{X: 0, Y: 150, W: 10, H: 10})
	s.Image(image.NewRGBA(image.Rect(0, 0, 1, 1)), paint.Rect{X: 0, Y: 400, W: 10, H: 10})

	if len(f.fills) != 1 || f.fills[0] != 20 {
		t.Errorf("fills kept at %v, want one at y=20", f.fills)
	}
	if len(f.images) != 1 || f.images[0] != 50 {
		t.Errorf("images kept at %v, want one at y=50", f.images)
	}
}
