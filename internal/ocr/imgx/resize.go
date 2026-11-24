package imgx

// ResizeBilinear scales the image to w x h. OpenCV's INTER_LINEAR maps pixel
// centres, so the sample position is derived from the centre offset; using
// corner alignment instead shifts small crops by half a pixel per axis, which
// on a 10 pixel high text line is visible in the crop.
func ResizeBilinear(src *Mat, w, h int) *Mat {
	if w <= 0 || h <= 0 {
		return New(0, 0)
	}
	dst := New(w, h)
	sx := float64(src.W) / float64(w)
	sy := float64(src.H) / float64(h)
	for y := 0; y < h; y++ {
		fy := (float64(y)+0.5)*sy - 0.5
		for x := 0; x < w; x++ {
			fx := (float64(x)+0.5)*sx - 0.5
			r, g, b, a := src.SampleBilinear(fx, fy)
			dst.Set(x, y, r, g, b, a)
		}
	}
	return dst
}

// ResizeNearest scales with nearest neighbour, for labels and masks where
// interpolation would invent values.
func ResizeNearest(src *Mat, w, h int) *Mat {
	if w <= 0 || h <= 0 {
		return New(0, 0)
	}
	dst := New(w, h)
	for y := 0; y < h; y++ {
		sy := y * src.H / h
		for x := 0; x < w; x++ {
			sx := x * src.W / w
			r, g, b, a := src.At(sx, sy)
			dst.Set(x, y, r, g, b, a)
		}
	}
	return dst
}
