package cv

// Contour is a connected component of the binarised score map: its boundary
// pixels and its pixel area.
type Contour struct {
	Points []Pt
	Area   int
}

// FindContours labels the connected bright regions of a mask (255 = text) with
// four-connectivity and keeps the boundary pixels of each region. Regions with
// fewer than three boundary pixels are dropped, as in the reference.
func FindContours(mask []uint8, w, h int) []Contour {
	labels := make([]int32, w*h)
	var out []Contour
	var label int32
	stack := make([]int, 0, 256)

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			if mask[idx] <= 127 || labels[idx] != 0 {
				continue
			}
			label++
			area := 0
			stack = stack[:0]
			stack = append(stack, idx)
			for len(stack) > 0 {
				cur := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				if labels[cur] != 0 || mask[cur] <= 127 {
					continue
				}
				labels[cur] = label
				area++
				cx, cy := cur%w, cur/w
				if cx+1 < w {
					stack = append(stack, cur+1)
				}
				if cx > 0 {
					stack = append(stack, cur-1)
				}
				if cy+1 < h {
					stack = append(stack, cur+w)
				}
				if cy > 0 {
					stack = append(stack, cur-w)
				}
			}
			if area == 0 {
				continue
			}
			points := make([]Pt, 0, 64)
			for yy := 0; yy < h; yy++ {
				for xx := 0; xx < w; xx++ {
					i := yy*w + xx
					if labels[i] != label || !isBoundary(labels, xx, yy, label, w, h) {
						continue
					}
					points = append(points, Pt{float64(xx), float64(yy)})
				}
			}
			if len(points) >= 3 {
				out = append(out, Contour{Points: points, Area: area})
			}
		}
	}
	return out
}

// Dilate2x2 grows the mask by one pixel to the right and down, which closes
// one pixel gaps between letter fragments before the components are built.
func Dilate2x2(mask []uint8, w, h int) []uint8 {
	out := make([]uint8, len(mask))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			if mask[idx] > 127 {
				out[idx] = 255
				if x+1 < w {
					out[idx+1] = 255
				}
				if y+1 < h {
					out[idx+w] = 255
				}
				if x+1 < w && y+1 < h {
					out[idx+w+1] = 255
				}
			}
		}
	}
	return out
}

func isBoundary(labels []int32, x, y int, label int32, w, h int) bool {
	for _, d := range [4][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}} {
		nx, ny := x+d[0], y+d[1]
		if nx < 0 || ny < 0 || nx >= w || ny >= h {
			return true
		}
		if labels[ny*w+nx] != label {
			return true
		}
	}
	return false
}
