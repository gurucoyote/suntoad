package imgx

import "math"

// Rotate90 turns the image clockwise by 90 degrees.
func Rotate90(src *Mat) *Mat {
	dst := New(src.H, src.W)
	for y := 0; y < src.H; y++ {
		for x := 0; x < src.W; x++ {
			r, g, b, a := src.At(x, y)
			dst.Set(src.H-1-y, x, r, g, b, a)
		}
	}
	return dst
}

// Rotate180 turns the image half around.
func Rotate180(src *Mat) *Mat {
	dst := New(src.W, src.H)
	for y := 0; y < src.H; y++ {
		for x := 0; x < src.W; x++ {
			r, g, b, a := src.At(x, y)
			dst.Set(src.W-1-x, src.H-1-y, r, g, b, a)
		}
	}
	return dst
}

// Rotate270 turns the image counter clockwise by 90 degrees.
func Rotate270(src *Mat) *Mat {
	dst := New(src.H, src.W)
	for y := 0; y < src.H; y++ {
		for x := 0; x < src.W; x++ {
			r, g, b, a := src.At(x, y)
			dst.Set(y, src.W-1-x, r, g, b, a)
		}
	}
	return dst
}

// Rotate turns the image by the given angle in degrees, clockwise, growing the
// canvas so nothing is cut off. Pixels without a source stay transparent.
func Rotate(src *Mat, deg float64) *Mat {
	if deg == 0 {
		return src.Clone()
	}
	rad := deg * math.Pi / 180
	cos, sin := math.Cos(rad), math.Sin(rad)
	w := int(math.Ceil(math.Abs(float64(src.W)*cos) + math.Abs(float64(src.H)*sin)))
	h := int(math.Ceil(math.Abs(float64(src.W)*sin) + math.Abs(float64(src.H)*cos)))
	dst := New(w, h)
	cx, cy := float64(src.W)/2, float64(src.H)/2
	dx, dy := float64(w)/2, float64(h)/2
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			// Inverse rotation around the centre.
			px := float64(x) - dx
			py := float64(y) - dy
			sx := px*cos + py*sin + cx
			sy := -px*sin + py*cos + cy
			if sx < -1 || sy < -1 || sx > float64(src.W) || sy > float64(src.H) {
				continue
			}
			r, g, b, a := src.SampleBilinear(sx, sy)
			dst.Set(x, y, r, g, b, a)
		}
	}
	return dst
}
