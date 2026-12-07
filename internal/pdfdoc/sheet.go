package pdfdoc

import (
	"image"
	"math"

	"github.com/go-webengine/engine/css"
	"github.com/go-webengine/engine/paint"

	"github.com/gurucoyote/suntoad/textlayer"
)

// sheet draws one page of a laid-out document: every coordinate is shifted up
// by top, and whatever belongs to another page is dropped rather than drawn
// outside this page's box. Dropping matters for text: a PDF viewer clips
// everything outside the page, but the glyphs would still be in the content
// stream, so pdftotext would read the same paragraph on two pages.
//
// sheet exists because pdfcanvas.Canvas is one page and offers no offset.
// Nothing in the engine is changed for it.
//
// What a sheet keeps: a glyph run whose line fits on the page (its baseline
// at or below the top, its estimated bottom no lower than the page's), fills,
// images and vector images that overlap it, gradients shifted with it, and the
// structure marks. What it cannot know: a fill that crosses the page boundary
// is drawn whole on both pages (harmless, a box and not text), and
// lay.PaintVector's own page backdrop is shifted with the rest, so a page
// after the first shows only the part of it that falls inside that page. With
// the default white backdrop that is invisible; a coloured html/body
// background would not be repeated on every page.
type sheet struct {
	c      paint.StructuredCanvas // the page, see pdfcanvas.Canvas
	top    float64                // document y of this page's top edge, device px
	bottom float64                // document y of its bottom edge
	drawn  int                    // glyphs this sheet let through
	// pad is where the body starts on the page: the room the running title
	// takes at the top. Without it the first line would run under it.
	pad    float64
	width  float64 // page width in device px, for right-aligned chrome
	height float64 // page height in device px
}

// inside reports whether [y0,y1) overlaps the page, half-open at the bottom so
// a line on a page boundary is drawn on exactly one page.
func (s *sheet) inside(y0, y1 float64) bool { return y1 > s.top && y0 < s.bottom }

func (s *sheet) Save()    { s.c.Save() }
func (s *sheet) Restore() { s.c.Restore() }

func (s *sheet) Mark(m paint.Mark) { s.c.Mark(m) }

func (s *sheet) Clip(p *paint.Path, evenOdd bool) { s.c.Clip(s.shift(p), evenOdd) }

func (s *sheet) Fill(p *paint.Path, col css.Color, evenOdd bool) {
	if y0, y1, ok := pathBounds(p); ok && !s.inside(y0, y1) {
		return
	}
	s.c.Fill(s.shift(p), col, evenOdd)
}

// Shade shifts the gradient with the page and drops one that falls outside it.
func (s *sheet) Shade(sh paint.Shading) {
	y0, y1 := sh.Y0, sh.Y1
	if sh.Radial {
		y0, y1 = sh.CY-sh.RY, sh.CY+sh.RY
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if !s.inside(y0, y1) {
		return
	}
	sh.Y0 -= s.top - s.pad
	sh.Y1 -= s.top - s.pad
	sh.CY -= s.top - s.pad
	s.c.Shade(sh)
}

func (s *sheet) Image(img image.Image, dst paint.Rect) {
	if !s.inside(dst.Y, dst.Y+dst.H) {
		return
	}
	dst.Y -= s.top - s.pad
	s.c.Image(img, dst)
}

// Glyphs drops a run whose line belongs to another page and shifts the rest.
// The run is copied: the layout's own run is read again by later canvases.
//
// "Belongs" is decided the way textlayer.Breaks decides it: a line is on this
// page when its baseline is at or below the page's top and its estimated
// bottom reaches no further than the page's bottom. Testing the baseline alone
// would draw the line at a cut on two pages, and its text would be read twice.
func (s *sheet) Glyphs(run *paint.GlyphRun) {
	if run.Y < s.top || run.Y+textlayer.Descender*run.Size > s.bottom {
		return
	}
	cp := *run
	cp.Y -= s.top - s.pad
	s.drawn += len(run.Glyphs)
	s.c.Glyphs(&cp)
}

// VectorImage is paint.VectorCanvas: an SVG stays a vector on the page it
// belongs to. Returning true means "handled", so the painter does not fall
// back to drawing it as a bitmap.
func (s *sheet) VectorImage(v *paint.VectorImage, dst paint.Rect) bool {
	inner, ok := any(s.c).(paint.VectorCanvas)
	if !ok {
		return false
	}
	if !s.inside(dst.Y, dst.Y+dst.H) {
		return true
	}
	dst.Y -= s.top
	return inner.VectorImage(v, dst)
}

// VectorSupport is paint.VectorSupporter: the sheet supports what its canvas
// supports.
func (s *sheet) VectorSupport() paint.VectorSupport {
	if inner, ok := any(s.c).(paint.VectorSupporter); ok {
		return inner.VectorSupport()
	}
	return paint.VectorSupport{Clips: true, RadialGradients: true}
}

// shift returns p with every y moved up by the page's top.
func (s *sheet) shift(p *paint.Path) *paint.Path {
	if p == nil {
		return nil
	}
	out := &paint.Path{Ops: make([]paint.PathOp, len(p.Ops))}
	for i, op := range p.Ops {
		for j := range op.P {
			op.P[j].Y -= s.top - s.pad
		}
		out.Ops[i] = op
	}
	return out
}

// pathBounds is the y range a path covers, false for an empty path.
func pathBounds(p *paint.Path) (y0, y1 float64, ok bool) {
	if p == nil || len(p.Ops) == 0 {
		return 0, 0, false
	}
	y0, y1 = math.Inf(1), math.Inf(-1)
	for _, op := range p.Ops {
		for _, pt := range op.P {
			if pt.Y < y0 {
				y0 = pt.Y
			}
			if pt.Y > y1 {
				y1 = pt.Y
			}
		}
	}
	return y0, y1, true
}
