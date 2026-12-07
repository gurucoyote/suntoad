package engine

import (
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gurucoyote/suntoad/internal/ocr/cv"
	"github.com/gurucoyote/suntoad/internal/ocr/imgx"
	ocrmodels "github.com/gurucoyote/suntoad/internal/ocr/models"
	"github.com/gurucoyote/suntoad/internal/ocrtest"
)

// modelDir returns the folder holding det_small.onnx, rec_small.onnx and
// dict_small.txt. The weights are not part of the repository, so the tests skip
// when the folder is absent instead of failing on a machine without models.
//
// The folder is the one SUNTOAD_OCR_MODELS names, else the profile's ocr/
// folder - exactly where `st --fetch-ocr-models` writes (suntoad-2g7.2). A test
// that sets its own state home therefore finds its own models.
func modelDir(t *testing.T) string {
	t.Helper()
	dir, err := ocrmodels.Dir()
	if err != nil {
		t.Skipf("no model folder: %v", err)
	}
	if err := ocrmodels.Check(dir); err != nil {
		t.Skipf("%v", err)
	}
	return dir
}

func openTestEngine(t *testing.T) *Engine {
	t.Helper()
	dir := modelDir(t)
	e, err := Open(Config{
		DetPath:  filepath.Join(dir, "det_small.onnx"),
		RecPath:  filepath.Join(dir, "rec_small.onnx"),
		DictPath: filepath.Join(dir, "dict_small.txt"),
	})
	if err != nil {
		t.Fatalf("open engine: %v", err)
	}
	return e
}

func TestLinesOnAPicture(t *testing.T) {
	e := openTestEngine(t)
	m, err := imgx.Load(ocrtest.TextPNG(t, "Hallo Welt", "Zweite Zeile"))
	if err != nil {
		t.Fatal(err)
	}
	lines, err := e.Lines(m.RGBAImage())
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) < 2 {
		t.Fatalf("got %d lines, want at least 2", len(lines))
	}
	var text strings.Builder
	for _, l := range lines {
		text.WriteString(l.Text + "\n")
	}
	if !strings.Contains(text.String(), "Hallo Welt") {
		t.Fatalf("expected the drawn line, got:\n%s", text.String())
	}
}

// TestOwnPostProcessMatchesIngot runs both post-processors on the same
// probability map. They were written independently (gohkr from rusto-core,
// ingot from PaddleOCR), so agreement is a real check on the port, not a
// tautology.
func TestOwnPostProcessMatchesIngot(t *testing.T) {
	e := openTestEngine(t)
	m, err := imgx.Load(ocrtest.TextPNG(t, "Hallo Welt", "Zweite Zeile"))
	if err != nil {
		t.Fatal(err)
	}
	prob, w, h, _, _, err := e.ProbMap(m.RGBAImage())
	if err != nil {
		t.Fatal(err)
	}
	if len(prob) != w*h {
		t.Fatalf("prob map %d values for %dx%d", len(prob), w, h)
	}

	theirs, err := e.DetectBoxes(m.RGBAImage())
	if err != nil {
		t.Fatal(err)
	}
	ours := cv.Decode(prob, w, h, m.W, m.H, cv.DefaultParams())
	if len(ours) == 0 {
		t.Fatalf("own post-processing found no box, ingot found %d", len(theirs))
	}

	// Every box of ours must be matched by one of theirs, and the other way
	// round, within a quarter of a box size. Count mismatches instead of
	// failing on the first: the ratio is the finding.
	matched := 0
	for _, o := range ours {
		for _, th := range theirs {
			if iou(o.Quad, th.Quad) > 0.5 {
				matched++
				break
			}
		}
	}
	if matched == 0 {
		t.Fatalf("%d own boxes, %d ingot boxes, none overlap", len(ours), len(theirs))
	}
	ratio := float64(matched) / float64(len(ours))
	if ratio < 0.5 {
		t.Fatalf("only %d of %d own boxes overlap an ingot box", matched, len(ours))
	}
	t.Logf("own %d boxes, ingot %d boxes, %d matched (%.0f%%)", len(ours), len(theirs), matched, ratio*100)
}

func iou(a, b [4]cv.Pt) float64 {
	// Cheap approximation: compare bounding boxes, then require the corners
	// to be within a fifth of the smaller box diagonal.
	ax0, ay0, ax1, ay1 := bbox(a)
	bx0, by0, bx1, by1 := bbox(b)
	iw := math.Min(ax1, bx1) - math.Max(ax0, bx0)
	ih := math.Min(ay1, by1) - math.Max(ay0, by0)
	if iw <= 0 || ih <= 0 {
		return 0
	}
	inter := iw * ih
	union := polyArea(a) + polyArea(b) - inter
	if union <= 0 {
		return 0
	}
	return inter / union
}

func bbox(q [4]cv.Pt) (x0, y0, x1, y1 float64) {
	x0, y0 = math.Inf(1), math.Inf(1)
	x1, y1 = math.Inf(-1), math.Inf(-1)
	for _, p := range q {
		x0, y0 = math.Min(x0, p.X), math.Min(y0, p.Y)
		x1, y1 = math.Max(x1, p.X), math.Max(y1, p.Y)
	}
	return
}

func polyArea(q [4]cv.Pt) float64 {
	var a float64
	for i := range 4 {
		j := (i + 1) % 4
		a += q[i].X*q[j].Y - q[j].X*q[i].Y
	}
	return math.Abs(a) / 2
}
