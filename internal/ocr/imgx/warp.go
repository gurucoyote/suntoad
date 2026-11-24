package imgx

import (
	"fmt"
	"math"
)

// Perspective is a 3x3 homography in row major order.
type Perspective [9]float64

// GetPerspectiveTransform solves the homography that maps src onto dst. The
// four points must not be collinear, which is checked by the solver returning
// an error instead of a matrix with NaN entries hidden inside.
func GetPerspectiveTransform(src, dst [4]Point) (Perspective, error) {
	var a [8][9]float64
	for i := 0; i < 4; i++ {
		x, y := src[i].X, src[i].Y
		u, v := dst[i].X, dst[i].Y
		a[2*i] = [9]float64{x, y, 1, 0, 0, 0, -u * x, -u * y, u}
		a[2*i+1] = [9]float64{0, 0, 0, x, y, 1, -v * x, -v * y, v}
	}
	// Gaussian elimination with partial pivoting.
	for col := 0; col < 8; col++ {
		pivot := col
		for r := col + 1; r < 8; r++ {
			if abs(a[r][col]) > abs(a[pivot][col]) {
				pivot = r
			}
		}
		if abs(a[pivot][col]) < 1e-12 {
			return Perspective{}, fmt.Errorf("imgx: degenerate point set, cannot solve homography")
		}
		a[col], a[pivot] = a[pivot], a[col]
		inv := 1 / a[col][col]
		for c := col; c < 9; c++ {
			a[col][c] *= inv
		}
		for r := 0; r < 8; r++ {
			if r == col || a[r][col] == 0 {
				continue
			}
			f := a[r][col]
			for c := col; c < 9; c++ {
				a[r][c] -= f * a[col][c]
			}
		}
	}
	var m Perspective
	for i := 0; i < 8; i++ {
		m[i] = a[i][8]
	}
	m[8] = 1
	return m, nil
}

// Apply maps a point through the homography.
func (p Perspective) Apply(pt Point) (Point, bool) {
	den := p[6]*pt.X + p[7]*pt.Y + p[8]
	if abs(den) < 1e-12 {
		return Point{}, false
	}
	return Point{
		X: (p[0]*pt.X + p[1]*pt.Y + p[2]) / den,
		Y: (p[3]*pt.X + p[4]*pt.Y + p[5]) / den,
	}, true
}

// Invert returns the inverse homography, which warping needs to walk
// destination pixels.
func (p Perspective) Invert() (Perspective, error) {
	det := p[0]*(p[4]*p[8]-p[5]*p[7]) - p[1]*(p[3]*p[8]-p[5]*p[6]) + p[2]*(p[3]*p[7]-p[4]*p[6])
	if abs(det) < 1e-12 {
		return Perspective{}, fmt.Errorf("imgx: homography not invertible")
	}
	inv := 1 / det
	var q Perspective
	q[0] = (p[4]*p[8] - p[5]*p[7]) * inv
	q[1] = (p[2]*p[7] - p[1]*p[8]) * inv
	q[2] = (p[1]*p[5] - p[2]*p[4]) * inv
	q[3] = (p[5]*p[6] - p[3]*p[8]) * inv
	q[4] = (p[0]*p[8] - p[2]*p[6]) * inv
	q[5] = (p[2]*p[3] - p[0]*p[5]) * inv
	q[6] = (p[3]*p[7] - p[4]*p[6]) * inv
	q[7] = (p[1]*p[6] - p[0]*p[7]) * inv
	q[8] = (p[0]*p[4] - p[1]*p[3]) * inv
	return q, nil
}

// WarpPerspective renders src through m into a w x h canvas, sampling
// bilinearly. Pixels that fall outside the source stay transparent.
func WarpPerspective(src *Mat, m Perspective, w, h int) (*Mat, error) {
	inv, err := m.Invert()
	if err != nil {
		return nil, err
	}
	dst := New(w, h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			s, ok := inv.Apply(Point{X: float64(x), Y: float64(y)})
			if !ok || s.X < 0 || s.Y < 0 || s.X >= float64(src.W) || s.Y >= float64(src.H) {
				continue
			}
			r, g, b, a := src.SampleBilinear(s.X, s.Y)
			dst.Set(x, y, r, g, b, a)
		}
	}
	return dst, nil
}

// CropQuad cuts a four point region out of the page and returns it as an
// upright rectangle of the given width, the operation the OCR pipeline needs
// for every rotated detection box.
func CropQuad(src *Mat, quad [4]Point, w, h int) (*Mat, error) {
	dst := [4]Point{{0, 0}, {float64(w), 0}, {float64(w), float64(h)}, {0, float64(h)}}
	m, err := GetPerspectiveTransform(quad, dst)
	if err != nil {
		return nil, err
	}
	return WarpPerspective(src, m, w, h)
}

// QuadSize returns the average width and height of a four point box, which is
// what the crop canvas has to be so the text is not squeezed.
func QuadSize(q [4]Point) (w, h int) {
	dist := func(a, b Point) float64 {
		dx, dy := a.X-b.X, a.Y-b.Y
		return math.Sqrt(dx*dx + dy*dy)
	}
	wf := (dist(q[0], q[1]) + dist(q[3], q[2])) / 2
	hf := (dist(q[0], q[3]) + dist(q[1], q[2])) / 2
	return int(wf + 0.5), int(hf + 0.5)
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
