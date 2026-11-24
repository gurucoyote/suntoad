// Package imgx is the pixel core of gohkr: a small RGBA matrix, resampling,
// rotation and perspective warping. It exists because the Go standard library
// decodes images but does not warp or rotate them, and because the OCR pipeline
// needs crops that follow a rotated box, not an axis aligned rectangle.
package imgx

import (
	"fmt"
	"image"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"
	"os"
)

// Mat is an 8-bit RGBA image, row major, stride in bytes. Keeping our own type
// (instead of image.Image) avoids an interface call per pixel in the hot loops.
type Mat struct {
	Pix    []uint8
	W, H   int
	Stride int
}

// New allocates a black image of the given size.
func New(w, h int) *Mat {
	return &Mat{Pix: make([]uint8, w*h*4), W: w, H: h, Stride: w * 4}
}

// Point is a sub-pixel position.
type Point struct{ X, Y float64 }

// Rect is an axis aligned region in pixels, x1/y1 exclusive.
type Rect struct{ X0, Y0, X1, Y1 int }

// Load reads a PNG or JPEG file into a Mat.
func Load(path string) (*Mat, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}
	return FromImage(img), nil
}

// FromImage converts any decoded image to RGBA.
func FromImage(img image.Image) *Mat {
	b := img.Bounds()
	m := New(b.Dx(), b.Dy())
	rgba := &image.RGBA{Pix: m.Pix, Stride: m.Stride, Rect: image.Rect(0, 0, m.W, m.H)}
	draw.Draw(rgba, rgba.Rect, img, b.Min, draw.Src)
	return m
}

// RGBAImage returns the matrix as a standard image, for libraries that take
// image.Image (the model runtime does).
func (m *Mat) RGBAImage() *image.RGBA {
	return &image.RGBA{Pix: m.Pix, Stride: m.Stride, Rect: image.Rect(0, 0, m.W, m.H)}
}

// At returns the pixel at x,y; out-of-range reads return transparent black.
func (m *Mat) At(x, y int) (r, g, b, a uint8) {
	if x < 0 || y < 0 || x >= m.W || y >= m.H {
		return 0, 0, 0, 0
	}
	i := y*m.Stride + x*4
	return m.Pix[i], m.Pix[i+1], m.Pix[i+2], m.Pix[i+3]
}

// Set writes a pixel; out-of-range writes are dropped.
func (m *Mat) Set(x, y int, r, g, b, a uint8) {
	if x < 0 || y < 0 || x >= m.W || y >= m.H {
		return
	}
	i := y*m.Stride + x*4
	m.Pix[i], m.Pix[i+1], m.Pix[i+2], m.Pix[i+3] = r, g, b, a
}

// SetGray writes a gray pixel with full opacity.
func (m *Mat) SetGray(x, y int, v uint8) { m.Set(x, y, v, v, v, 255) }

// Gray returns the luma of a pixel, 0..255.
func (m *Mat) Gray(x, y int) uint8 {
	r, g, b, _ := m.At(x, y)
	return uint8((299*int(r) + 587*int(g) + 114*int(b)) / 1000)
}

// Clone copies the matrix.
func (m *Mat) Clone() *Mat {
	c := New(m.W, m.H)
	copy(c.Pix, m.Pix)
	return c
}

// Sub returns a copy of the rectangle, clamped to the image.
func (m *Mat) Sub(r Rect) *Mat {
	if r.X0 < 0 {
		r.X0 = 0
	}
	if r.Y0 < 0 {
		r.Y0 = 0
	}
	if r.X1 > m.W {
		r.X1 = m.W
	}
	if r.Y1 > m.H {
		r.Y1 = m.H
	}
	w, h := r.X1-r.X0, r.Y1-r.Y0
	if w <= 0 || h <= 0 {
		return New(0, 0)
	}
	out := New(w, h)
	for y := 0; y < h; y++ {
		src := (r.Y0+y)*m.Stride + r.X0*4
		copy(out.Pix[y*out.Stride:y*out.Stride+w*4], m.Pix[src:src+w*4])
	}
	return out
}

// SampleBilinear reads a sub-pixel position with edge clamping.
func (m *Mat) SampleBilinear(x, y float64) (r, g, b, a uint8) {
	fx, fy := floor(x), floor(y)
	dx, dy := x-float64(fx), y-float64(fy)
	x0, y0 := clampInt(fx, m.W), clampInt(fy, m.H)
	x1, y1 := clampInt(fx+1, m.W), clampInt(fy+1, m.H)
	w00 := (1 - dx) * (1 - dy)
	w10 := dx * (1 - dy)
	w01 := (1 - dx) * dy
	w11 := dx * dy
	var c [4]float64
	for _, t := range [4]struct {
		x, y int
		w    float64
	}{{x0, y0, w00}, {x1, y0, w10}, {x0, y1, w01}, {x1, y1, w11}} {
		rr, gg, bb, aa := m.At(t.x, t.y)
		c[0] += float64(rr) * t.w
		c[1] += float64(gg) * t.w
		c[2] += float64(bb) * t.w
		c[3] += float64(aa) * t.w
	}
	return uint8(c[0] + 0.5), uint8(c[1] + 0.5), uint8(c[2] + 0.5), uint8(c[3] + 0.5)
}

func clampInt(v, max int) int {
	if v < 0 {
		return 0
	}
	if v >= max {
		return max - 1
	}
	return v
}

// String is for test failure messages.
func (m *Mat) String() string { return fmt.Sprintf("Mat(%dx%d)", m.W, m.H) }

func floor(v float64) int {
	i := int(v)
	if v < 0 && float64(i) != v {
		i--
	}
	return i
}
