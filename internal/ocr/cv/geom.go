// Package cv holds the computer vision steps between a model's score map and a
// list of text boxes: connected components, the minimum area rectangle, the
// analytic unclip, and the scoring of a box against the probability map.
//
// The algorithms and their conventions (angle from the box edge, corner order,
// integer truncation of the rectangle sides) follow the Rust implementation in
// rusto-core, because the reference outputs in testdata were produced by it.
package cv

import (
	"errors"
	"math"
	"sort"
)

// Pt is a point in floating point image coordinates.
type Pt struct{ X, Y float64 }

// Rect is a rotated rectangle: centre, full width and height, angle in degrees.
type Rect struct {
	Center Pt
	W, H   float64
	Angle  float64
}

// ErrNoRect is returned when a point set cannot form a rectangle.
var ErrNoRect = errors.New("cv: cannot compute a minimum area rectangle")

// ConvexHull builds the hull with a Graham scan, starting at the lowest point.
func ConvexHull(points []Pt) []Pt {
	if len(points) <= 3 {
		return append([]Pt(nil), points...)
	}
	startIdx := 0
	for i, p := range points {
		if p.Y < points[startIdx].Y || (p.Y == points[startIdx].Y && p.X < points[startIdx].X) {
			startIdx = i
		}
	}
	start := points[startIdx]
	sorted := append([]Pt(nil), points...)
	sorted[0], sorted[startIdx] = sorted[startIdx], sorted[0]
	rest := sorted[1:]
	sort.SliceStable(rest, func(i, j int) bool {
		ai := math.Atan2(rest[i].Y-start.Y, rest[i].X-start.X)
		aj := math.Atan2(rest[j].Y-start.Y, rest[j].X-start.X)
		if ai != aj {
			return ai < aj
		}
		di := sq(rest[i].X-start.X) + sq(rest[i].Y-start.Y)
		dj := sq(rest[j].X-start.X) + sq(rest[j].Y-start.Y)
		return di < dj
	})

	hull := []Pt{sorted[0], rest[0]}
	for _, p := range rest[1:] {
		for len(hull) >= 2 {
			a, b := hull[len(hull)-2], hull[len(hull)-1]
			cross := (b.X-a.X)*(p.Y-a.Y) - (b.Y-a.Y)*(p.X-a.X)
			if cross <= 0 {
				hull = hull[:len(hull)-1]
				continue
			}
			break
		}
		hull = append(hull, p)
	}
	return hull
}

// MinAreaRect returns the smallest enclosing rotated rectangle. Sides are
// truncated to whole pixels like the Rust original, so the box points land on
// the same grid.
func MinAreaRect(contour []Pt) (Rect, error) {
	if len(contour) == 0 {
		return Rect{}, ErrNoRect
	}
	if len(contour) == 1 {
		return Rect{Center: contour[0]}, nil
	}
	if len(contour) == 2 {
		dx := contour[1].X - contour[0].X
		dy := contour[1].Y - contour[0].Y
		l := math.Sqrt(dx*dx + dy*dy)
		return Rect{
			Center: Pt{(contour[0].X + contour[1].X) / 2, (contour[0].Y + contour[1].Y) / 2},
			W:      math.Trunc(l),
			Angle:  math.Atan2(dy, dx) * 180 / math.Pi,
		}, nil
	}

	hull := ConvexHull(contour)
	if len(hull) < 3 {
		minX, maxX := math.Inf(1), math.Inf(-1)
		minY, maxY := math.Inf(1), math.Inf(-1)
		for _, p := range contour {
			minX, maxX = math.Min(minX, p.X), math.Max(maxX, p.X)
			minY, maxY = math.Min(minY, p.Y), math.Max(maxY, p.Y)
		}
		return Rect{
			Center: Pt{(minX + maxX) / 2, (minY + maxY) / 2},
			W:      math.Trunc(maxX - minX),
			H:      math.Trunc(maxY - minY),
		}, nil
	}

	minArea := math.Inf(1)
	var best Rect
	found := false
	n := len(hull)
	for i := 0; i < n; i++ {
		p1, p2 := hull[i], hull[(i+1)%n]
		ex, ey := p2.X-p1.X, p2.Y-p1.Y
		el := math.Sqrt(ex*ex + ey*ey)
		if el < 1e-6 {
			continue
		}
		ux, uy := ex/el, ey/el
		vx, vy := -uy, ux
		minU, maxU := math.Inf(1), math.Inf(-1)
		minV, maxV := math.Inf(1), math.Inf(-1)
		for _, p := range hull {
			u := p.X*ux + p.Y*uy
			v := p.X*vx + p.Y*vy
			minU, maxU = math.Min(minU, u), math.Max(maxU, u)
			minV, maxV = math.Min(minV, v), math.Max(maxV, v)
		}
		width, height := maxU-minU, maxV-minV
		if area := width * height; area < minArea {
			minArea = area
			cu := (minU + maxU) / 2
			cv := (minV + maxV) / 2
			best = Rect{
				Center: Pt{cu*ux + cv*vx, cu*uy + cv*vy},
				W:      math.Trunc(width),
				H:      math.Trunc(height),
				Angle:  math.Atan2(uy, ux) * 180 / math.Pi,
			}
			found = true
		}
	}
	if !found {
		return Rect{}, ErrNoRect
	}
	return best, nil
}

// BoxPoints returns the four corners of a rectangle, in the order
// top-left, top-right, bottom-right, bottom-left of its own frame.
func BoxPoints(r Rect) [4]Pt {
	rad := r.Angle * math.Pi / 180
	c, s := math.Cos(rad), math.Sin(rad)
	hw, hh := r.W/2, r.H/2
	corners := [4]Pt{{-hw, -hh}, {hw, -hh}, {hw, hh}, {-hw, hh}}
	var out [4]Pt
	for i, d := range corners {
		out[i] = Pt{r.Center.X + d.X*c - d.Y*s, r.Center.Y + d.X*s + d.Y*c}
	}
	return out
}

// Unclip expands a four point box outwards by the ratio PaddleOCR uses,
// keeping the shape. The offset is the area times the ratio divided by the
// perimeter, with the corners pushed along the angle bisectors.
func Unclip(box [4]Pt, ratio float64) [4]Pt {
	var signedArea, length float64
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		dx, dy := box[j].X-box[i].X, box[j].Y-box[i].Y
		signedArea += box[i].X*box[j].Y - box[j].X*box[i].Y
		length += math.Sqrt(dx*dx + dy*dy)
	}
	area := math.Abs(signedArea) / 2
	dist := area * ratio / math.Max(length, 1e-6)
	sign := 1.0
	if signedArea < 0 {
		sign = -1
	}

	var normals [4]Pt
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		dx, dy := box[j].X-box[i].X, box[j].Y-box[i].Y
		edge := math.Max(math.Sqrt(dx*dx+dy*dy), 1e-6)
		normals[i] = Pt{sign * dy / edge, -sign * dx / edge}
	}

	var out [4]Pt
	for i := 0; i < 4; i++ {
		prev := (i + 3) % 4
		dot := normals[prev].X*normals[i].X + normals[prev].Y*normals[i].Y
		denom := math.Max(1+dot, 1e-4)
		mx := (normals[prev].X + normals[i].X) / denom
		my := (normals[prev].Y + normals[i].Y) / denom
		out[i] = Pt{box[i].X + dist*mx, box[i].Y + dist*my}
	}
	return out
}

// PointInPolygon reports whether a point lies inside the four point box.
func PointInPolygon(x, y float64, box [4]Pt) bool {
	inside := false
	j := 3
	for i := 0; i < 4; i++ {
		xi, yi := box[i].X, box[i].Y
		xj, yj := box[j].X, box[j].Y
		if (yi > y) != (yj > y) && x < (xj-xi)*(y-yi)/(yj-yi)+xi {
			inside = !inside
		}
		j = i
	}
	return inside
}

// OrderClockwise sorts four points into top-left, top-right, bottom-right,
// bottom-left.
func OrderClockwise(pts [4]Pt) [4]Pt {
	v := pts[:]
	sort.SliceStable(v, func(i, j int) bool { return v[i].X < v[j].X })
	tl, bl := v[0], v[1]
	if tl.Y > bl.Y {
		tl, bl = bl, tl
	}
	tr, br := v[2], v[3]
	if tr.Y > br.Y {
		tr, br = br, tr
	}
	return [4]Pt{tl, tr, br, bl}
}

// Clip clamps the corners into the image.
func Clip(box [4]Pt, w, h int) [4]Pt {
	for i := range box {
		box[i].X = math.Max(0, math.Min(box[i].X, float64(w)))
		box[i].Y = math.Max(0, math.Min(box[i].Y, float64(h)))
	}
	return box
}

func sq(v float64) float64 { return v * v }
