// Package ocrtest builds the pictures the OCR tests read.
//
// The tests used to read scans of a card game that does not belong to this
// repository; they were removed on 2026-12-07 (Martin's decision) so that
// nothing foreign is published. A picture the test draws itself is enough: the
// path under test is "a picture with words on it becomes text", and the words
// are known because the test wrote them.
//
// The picture is drawn small and scaled up by an integer factor: the OCR
// detector wants letters that are clearly taller than a few pixels, and a
// nearest-neighbour blow-up keeps the strokes crisp.
package ocrtest

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

// Scale is how much the drawn text is enlarged.
const Scale = 4

// TextPNG draws the lines on a white picture and writes it into the test's
// temporary directory. It returns the file name.
func TextPNG(tb testing.TB, lines ...string) string {
	tb.Helper()
	if len(lines) == 0 {
		lines = []string{"Hallo Welt"}
	}
	face := basicfont.Face7x13
	const pad = 12
	const gap = 18 // empty rows between two lines, so the detector sees two

	width := 0
	for _, l := range lines {
		if w := font.MeasureString(face, l).Ceil(); w > width {
			width = w
		}
	}
	height := pad + len(lines)*(face.Metrics().Height.Ceil()+gap)
	small := image.NewRGBA(image.Rect(0, 0, width+2*pad, height))
	xdraw.Draw(small, small.Bounds(), image.White, image.Point{}, xdraw.Src)

	d := &font.Drawer{Dst: small, Src: image.Black, Face: face}
	y := pad + face.Metrics().Ascent.Ceil()
	for _, l := range lines {
		d.Dot = fixed.P(pad, y)
		d.DrawString(l)
		y += face.Metrics().Height.Ceil() + gap
	}

	big := image.NewRGBA(image.Rect(0, 0, small.Bounds().Dx()*Scale, small.Bounds().Dy()*Scale))
	xdraw.NearestNeighbor.Scale(big, big.Bounds(), small, small.Bounds(), xdraw.Src, nil)

	name := filepath.Join(tb.TempDir(), "text.png")
	f, err := os.Create(name)
	if err != nil {
		tb.Fatalf("create picture: %v", err)
	}
	defer f.Close()
	if err := png.Encode(f, big); err != nil {
		tb.Fatalf("encode picture: %v", err)
	}
	return name
}
