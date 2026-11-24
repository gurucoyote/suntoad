package cv

import (
	"math"
	"testing"
)

func TestMinAreaRectOfRotatedRectangle(t *testing.T) {
	want := Rect{Center: Pt{100, 80}, W: 60, H: 20, Angle: 20}
	pts := BoxPoints(want)
	// Dense sample along the edges, like boundary pixels would be.
	var contour []Pt
	for i := 0; i < 4; i++ {
		a, b := pts[i], pts[(i+1)%4]
		for s := 0.0; s < 1; s += 0.05 {
			contour = append(contour, Pt{a.X + (b.X-a.X)*s, a.Y + (b.Y-a.Y)*s})
		}
	}
	got, err := MinAreaRect(contour)
	if err != nil {
		t.Fatal(err)
	}
	if math.Hypot(got.Center.X-want.Center.X, got.Center.Y-want.Center.Y) > 1.5 {
		t.Fatalf("centre %v, want %v", got.Center, want.Center)
	}
	if math.Abs(got.W-want.W) > 2 && math.Abs(got.W-want.H) > 2 {
		t.Fatalf("size %vx%v, want %vx%v (either order)", got.W, got.H, want.W, want.H)
	}
	if math.Abs(got.H-want.H) > 2 && math.Abs(got.H-want.W) > 2 {
		t.Fatalf("size %vx%v, want %vx%v (either order)", got.W, got.H, want.W, want.H)
	}
	if d := math.Abs(got.Angle - want.Angle); d > 2 && math.Abs(d-90) > 2 {
		t.Fatalf("angle %v, want %v", got.Angle, want.Angle)
	}
}

func TestUnclipGrowsTheArea(t *testing.T) {
	box := BoxPoints(Rect{Center: Pt{50, 50}, W: 40, H: 10})
	area := func(q [4]Pt) float64 {
		var a float64
		for i := 0; i < 4; i++ {
			j := (i + 1) % 4
			a += q[i].X*q[j].Y - q[j].X*q[i].Y
		}
		return math.Abs(a) / 2
	}
	before := area(box)
	after := area(Unclip(box, 1.5))
	if after <= before {
		t.Fatalf("unclip shrank the box: %v -> %v", before, after)
	}
	if after > before*3 {
		t.Fatalf("unclip blew up the box: %v -> %v", before, after)
	}
}

func TestPointInPolygon(t *testing.T) {
	box := BoxPoints(Rect{Center: Pt{10, 10}, W: 8, H: 4})
	if !PointInPolygon(10, 10, box) {
		t.Fatal("centre not inside")
	}
	if PointInPolygon(0, 0, box) {
		t.Fatal("corner of the page reported inside")
	}
}

func TestFindContoursSeparatesTwoRegions(t *testing.T) {
	w, h := 40, 20
	mask := make([]uint8, w*h)
	fill := func(x0, y0, x1, y1 int) {
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				mask[y*w+x] = 255
			}
		}
	}
	fill(2, 2, 12, 8)
	fill(25, 10, 38, 18)
	got := FindContours(mask, w, h)
	if len(got) != 2 {
		t.Fatalf("found %d contours, want 2", len(got))
	}
	if got[0].Area != 60 || got[1].Area != 104 {
		t.Fatalf("areas %d and %d, want 60 and 104", got[0].Area, got[1].Area)
	}
}

func TestDecodeFindsOneTextLine(t *testing.T) {
	w, h := 120, 60
	prob := make([]float32, w*h)
	for y := 20; y < 34; y++ {
		for x := 15; x < 100; x++ {
			prob[y*w+x] = 0.92
		}
	}
	boxes := Decode(prob, w, h, w, h, DefaultParams())
	if len(boxes) != 1 {
		t.Fatalf("got %d boxes, want 1", len(boxes))
	}
	b := boxes[0]
	if b.Score < 0.85 {
		t.Fatalf("score %v, want above 0.85", b.Score)
	}
	minX, maxX := math.Inf(1), math.Inf(-1)
	minY, maxY := math.Inf(1), math.Inf(-1)
	for _, p := range b.Quad {
		minX, maxX = math.Min(minX, p.X), math.Max(maxX, p.X)
		minY, maxY = math.Min(minY, p.Y), math.Max(maxY, p.Y)
	}
	// Unclip ratio 1.5 grows a 85x14 region; the box must cover it but not the page.
	if minX > 15 || maxX < 100 || minY > 20 || maxY < 34 {
		t.Fatalf("box %.0f..%.0f x %.0f..%.0f does not cover the line", minX, maxX, minY, maxY)
	}
	if minX < 5 || maxY > 45 {
		t.Fatalf("box %.0f..%.0f x %.0f..%.0f grew too far", minX, maxX, minY, maxY)
	}
}

func TestDecodeKeepsRotatedLineRotated(t *testing.T) {
	w, h := 200, 120
	prob := make([]float32, w*h)
	line := BoxPoints(Rect{Center: Pt{100, 60}, W: 120, H: 16, Angle: 25})
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if PointInPolygon(float64(x)+0.5, float64(y)+0.5, line) {
				prob[y*w+x] = 0.95
			}
		}
	}
	boxes := Decode(prob, w, h, w, h, DefaultParams())
	if len(boxes) != 1 {
		t.Fatalf("got %d boxes, want 1", len(boxes))
	}
	got, err := MinAreaRect(boxes[0].Quad[:])
	if err != nil {
		t.Fatal(err)
	}
	if d := math.Abs(got.Angle - 25); d > 4 && math.Abs(d-90) > 4 {
		t.Fatalf("angle %v, want about 25", got.Angle)
	}
	// Unclip ratio 1.5 on a 120x16 line grows it by about 21 pixels per side:
	// the reference does the same, boxes are deliberately generous.
	if got.W < 135 || got.H < 30 || got.H > 45 {
		t.Fatalf("size %vx%v does not match a 120x16 line grown by unclip", got.W, got.H)
	}
}
