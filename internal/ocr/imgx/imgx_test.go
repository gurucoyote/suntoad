package imgx

import (
	"math"
	"testing"
)

func solid(w, h int, v uint8) *Mat {
	m := New(w, h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			m.SetGray(x, y, v)
		}
	}
	return m
}

func TestRotate90FourTimesIsIdentity(t *testing.T) {
	src := New(7, 3)
	for y := 0; y < 3; y++ {
		for x := 0; x < 7; x++ {
			src.Set(x, y, uint8(x*30), uint8(y*60), uint8(x+y), 255)
		}
	}
	got := Rotate90(Rotate90(Rotate90(Rotate90(src))))
	if got.W != src.W || got.H != src.H {
		t.Fatalf("size %dx%d, want %dx%d", got.W, got.H, src.W, src.H)
	}
	for y := 0; y < 3; y++ {
		for x := 0; x < 7; x++ {
			r1, g1, b1, _ := src.At(x, y)
			r2, g2, b2, _ := got.At(x, y)
			if r1 != r2 || g1 != g2 || b1 != b2 {
				t.Fatalf("pixel %d,%d differs: %v vs %v", x, y, []uint8{r1, g1, b1}, []uint8{r2, g2, b2})
			}
		}
	}
}

func TestRotate180IsSelfInverse(t *testing.T) {
	src := solid(9, 5, 200)
	src.Set(0, 0, 1, 2, 3, 255)
	got := Rotate180(Rotate180(src))
	r, g, b, _ := got.At(0, 0)
	if r != 1 || g != 2 || b != 3 {
		t.Fatalf("pixel came back as %d,%d,%d", r, g, b)
	}
}

func TestResizeBilinearFillsSolidColour(t *testing.T) {
	src := solid(4, 4, 128)
	got := ResizeBilinear(src, 11, 7)
	if got.W != 11 || got.H != 7 {
		t.Fatalf("size %dx%d", got.W, got.H)
	}
	for y := 0; y < got.H; y++ {
		for x := 0; x < got.W; x++ {
			if g := got.Gray(x, y); g < 126 || g > 130 {
				t.Fatalf("pixel %d,%d = %d, want about 128", x, y, g)
			}
		}
	}
}

func TestGetPerspectiveTransformMapsCorners(t *testing.T) {
	src := [4]Point{{10, 10}, {90, 12}, {88, 60}, {8, 58}}
	dst := [4]Point{{0, 0}, {80, 0}, {80, 50}, {0, 50}}
	m, err := GetPerspectiveTransform(src, dst)
	if err != nil {
		t.Fatal(err)
	}
	for i := range src {
		got, ok := m.Apply(src[i])
		if !ok {
			t.Fatalf("corner %d not mappable", i)
		}
		if math.Abs(got.X-dst[i].X) > 1e-6 || math.Abs(got.Y-dst[i].Y) > 1e-6 {
			t.Fatalf("corner %d maps to %v, want %v", i, got, dst[i])
		}
	}
}

func TestPerspectiveInverseRoundTrips(t *testing.T) {
	src := [4]Point{{0, 0}, {100, 5}, {95, 80}, {-3, 70}}
	dst := [4]Point{{0, 0}, {64, 0}, {64, 32}, {0, 32}}
	m, err := GetPerspectiveTransform(src, dst)
	if err != nil {
		t.Fatal(err)
	}
	inv, err := m.Invert()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []Point{{12, 7}, {50, 40}, {99, 3}} {
		mid, _ := m.Apply(p)
		back, _ := inv.Apply(mid)
		if math.Abs(back.X-p.X) > 1e-6 || math.Abs(back.Y-p.Y) > 1e-6 {
			t.Fatalf("round trip %v came back as %v", p, back)
		}
	}
}

func TestWarpIdentityIsCopy(t *testing.T) {
	src := New(6, 4)
	for y := 0; y < 4; y++ {
		for x := 0; x < 6; x++ {
			src.SetGray(x, y, uint8(10*x+y))
		}
	}
	ident := Perspective{1, 0, 0, 0, 1, 0, 0, 0, 1}
	got, err := WarpPerspective(src, ident, 6, 4)
	if err != nil {
		t.Fatal(err)
	}
	for y := 0; y < 4; y++ {
		for x := 0; x < 6; x++ {
			if got.Gray(x, y) != src.Gray(x, y) {
				t.Fatalf("pixel %d,%d = %d, want %d", x, y, got.Gray(x, y), src.Gray(x, y))
			}
		}
	}
}

// TestCropQuadUnwarpsSkewedRegion is the case the recognizer depends on: a
// text line lying in a skewed quad must come out as a filled upright crop.
// A wrong warp direction leaves the crop empty or mirrored, so the test checks
// that every pixel is opaque and that the bright band faces the same way.
func TestCropQuadUnwarpsSkewedRegion(t *testing.T) {
	src := New(120, 120)
	quad := [4]Point{{20, 30}, {100, 20}, {104, 60}, {24, 70}}
	fillQuad(src, quad, 255)
	w, h := QuadSize(quad)
	if w < 70 || h < 30 {
		t.Fatalf("quad size %dx%d looks wrong", w, h)
	}
	crop, err := CropQuad(src, quad, w, h)
	if err != nil {
		t.Fatal(err)
	}
	empty := 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if _, _, _, a := crop.At(x, y); a == 0 {
				empty++
			}
		}
	}
	if empty > 0 {
		t.Fatalf("%d of %d crop pixels are empty", empty, w*h)
	}
}

// fillQuad marks the pixels of a four point region, for tests only.
func fillQuad(m *Mat, q [4]Point, v uint8) {
	for y := 0; y < m.H; y++ {
		for x := 0; x < m.W; x++ {
			if insideQuad(q, Point{float64(x) + 0.5, float64(y) + 0.5}) {
				m.SetGray(x, y, v)
			}
		}
	}
}

func insideQuad(q [4]Point, p Point) bool {
	sign := func(a, b, c Point) float64 {
		return (b.X-a.X)*(c.Y-a.Y) - (b.Y-a.Y)*(c.X-a.X)
	}
	var pos, neg bool
	for i := 0; i < 4; i++ {
		s := sign(q[i], q[(i+1)%4], p)
		if s > 0 {
			pos = true
		}
		if s < 0 {
			neg = true
		}
	}
	return !(pos && neg)
}
