package cv

import (
	"math"
	"sort"
)

// Box is one detected text region in original page coordinates.
type Box struct {
	Quad  [4]Pt
	Score float64
}

// Params are the DBNet post-processing knobs. Defaults are the ones the card
// runs used.
type Params struct {
	Thresh        float64 // binarising the probability map
	BoxThresh     float64 // minimum mean probability inside a box
	MaxCandidates int
	UnclipRatio   float64
	UseDilation   bool
}

// DefaultParams returns the values derived from the detection config.
func DefaultParams() Params {
	return Params{Thresh: 0.3, BoxThresh: 0.6, MaxCandidates: 1000, UnclipRatio: 1.5, UseDilation: true}
}

// Decode turns a probability map of w by h into text boxes, scaled to the
// original page size. It is the port of DBPostProcess::process.
func Decode(prob []float32, w, h int, oriW, oriH int, p Params) []Box {
	if w == 0 || h == 0 || len(prob) < w*h {
		return nil
	}
	mask := make([]uint8, w*h)
	for i, v := range prob {
		if i >= w*h {
			break
		}
		if float64(v) > p.Thresh {
			mask[i] = 255
		}
	}
	if p.UseDilation {
		mask = Dilate2x2(mask, w, h)
	}

	contours := FindContours(mask, w, h)
	sort.SliceStable(contours, func(i, j int) bool { return contours[i].Area > contours[j].Area })

	max := p.MaxCandidates
	if max <= 0 || max > len(contours) {
		max = len(contours)
	}

	var boxes []Box
	for _, c := range contours[:max] {
		if len(c.Points) < 4 {
			continue
		}
		rect, err := MinAreaRect(c.Points)
		if err != nil {
			continue
		}
		quad := BoxPoints(rect)
		if math.Min(rect.W, rect.H) < 3 {
			continue
		}
		score := boxScore(prob, w, h, quad)
		if score < p.BoxThresh {
			continue
		}

		unclipped := Unclip(quad, p.UnclipRatio)
		rect2, err := MinAreaRect(unclipped[:])
		if err != nil {
			continue
		}
		quad2 := BoxPoints(rect2)
		if math.Min(rect2.W, rect2.H) < 3 {
			continue
		}

		var final [4]Pt
		for i, pt := range quad2 {
			final[i] = Pt{
				X: pt.X * float64(oriW) / float64(w),
				Y: pt.Y * float64(oriH) / float64(h),
			}
		}
		final = OrderClockwise(final)
		final = Clip(final, oriW, oriH)

		rectW := math.Hypot(final[0].X-final[1].X, final[0].Y-final[1].Y)
		rectH := math.Hypot(final[0].X-final[3].X, final[0].Y-final[3].Y)
		if rectW <= 3 || rectH <= 3 {
			continue
		}
		boxes = append(boxes, Box{Quad: final, Score: score})
	}
	return boxes
}

// boxScore is the mean probability inside the box, sampled on pixel centres.
func boxScore(prob []float32, w, h int, quad [4]Pt) float64 {
	xmin, xmax := math.Inf(1), math.Inf(-1)
	ymin, ymax := math.Inf(1), math.Inf(-1)
	for _, p := range quad {
		xmin, xmax = math.Min(xmin, p.X), math.Max(xmax, p.X)
		ymin, ymax = math.Min(ymin, p.Y), math.Max(ymax, p.Y)
	}
	x0 := clampInt(int(math.Floor(xmin)), 0, w-1)
	x1 := clampInt(int(math.Ceil(xmax)), 0, w-1)
	y0 := clampInt(int(math.Floor(ymin)), 0, h-1)
	y1 := clampInt(int(math.Ceil(ymax)), 0, h-1)
	if x0 >= x1 || y0 >= y1 {
		return 0
	}
	var sum float64
	var count int
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			if PointInPolygon(float64(x)+0.5, float64(y)+0.5, quad) {
				sum += float64(prob[y*w+x])
				count++
			}
		}
	}
	if count == 0 {
		return 0
	}
	return sum / float64(count)
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
