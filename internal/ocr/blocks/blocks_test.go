package blocks

import (
	"image"
	"testing"

	"github.com/gurucoyote/suntoad/internal/ocr/cv"
	"github.com/gurucoyote/suntoad/internal/ocr/engine"
	"github.com/gurucoyote/suntoad/internal/ocr/imgx"
)

// markerPage returns a white page with a black mark in the top-left corner, so
// a reader can tell upright from upside down.
func markerPage(w, h int) *imgx.Mat {
	m := imgx.New(w, h)
	for y := range h {
		for x := range w {
			m.SetGray(x, y, 255)
		}
	}
	for y := range 4 {
		for x := range 4 {
			m.SetGray(x, y, 0)
		}
	}
	return m
}

// orientationReader answers per orientation: upright gets a good score, turned
// around gets a mirrored line and a bad score, like the real recognizer.
func orientationReader(t *testing.T) ReadFunc {
	t.Helper()
	return func(img image.Image) ([]engine.Line, error) {
		r, _, _, _ := img.At(1, 1).RGBA()
		upright := r < 0x4000 // the dark mark sits top-left
		line := engine.Line{
			Text:  "Hallo Welt",
			Score: 0.95,
			Quad: [4]cv.Pt{
				{X: 5, Y: 5}, {X: 60, Y: 5}, {X: 60, Y: 20}, {X: 5, Y: 20},
			},
		}
		if !upright {
			line.Text = "tleW ollaH"
			line.Score = 0.6
		}
		return []engine.Line{line}, nil
	}
}

func TestGroupJoinsCloseLinesOnly(t *testing.T) {
	lines := []Line{
		{Text: "a", Box: [4]int{10, 10, 100, 30}},
		{Text: "b", Box: [4]int{10, 36, 100, 56}},
		{Text: "c", Box: [4]int{10, 300, 100, 320}},
	}
	groups := group(lines, 0.9)
	if len(groups) != 2 {
		t.Fatalf("got %d groups, want 2", len(groups))
	}
	if len(groups[0]) != 2 || len(groups[1]) != 1 {
		t.Fatalf("group sizes %d and %d, want 2 and 1", len(groups[0]), len(groups[1]))
	}
}

func TestAnalysePicksTheUprightRotation(t *testing.T) {
	page := markerPage(200, 120)
	// One big block so the whole page is the crop.
	read := func(img image.Image) ([]engine.Line, error) { return orientationReader(t)(img) }

	got, err := Analyse(read, page, DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d blocks, want 1", len(got))
	}
	// The crop is upright already, so 0 degrees wins and the text stays whole.
	if got[0].Score < 0.9 {
		t.Fatalf("score %v, want the good reading", got[0].Score)
	}
	if got[0].Lines[0] != "Hallo Welt" {
		t.Fatalf("text %q, want the upright line", got[0].Lines[0])
	}
}

// TestAnalyseWithoutRotationFails is the negative case: with only 0 degrees the
// upside down block must come back mirrored. A test that only proves the happy
// path cannot tell whether the orientation step does anything.
func TestAnalyseWithoutRotationFails(t *testing.T) {
	page := imgx.Rotate180(markerPage(200, 120))
	opts := DefaultOptions()
	opts.Rotations = []int{0}
	opts.Reuse = false
	opts.EarlyExit = 1.1 // never exit early, the single candidate decides
	opts.MinScore = 0    // keep the bad reading: this test is about rotation

	read := func(img image.Image) ([]engine.Line, error) { return orientationReader(t)(img) }
	got, err := Analyse(read, page, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d blocks, want 1", len(got))
	}
	if got[0].Score > 0.8 {
		t.Fatalf("score %v, want the mirrored bad reading", got[0].Score)
	}
}

func TestDedupeDropsTheShorterTwin(t *testing.T) {
	blocks := []Block{
		{Box: [4]int{0, 0, 100, 100}, Lines: []string{"Hallo Welt", "Zweite Zeile", "Dritte Zeile"}},
		{Box: [4]int{0, 0, 100, 60}, Lines: []string{"Hallo Welt", "Zweite Zeile"}},
	}
	got := dedupe(blocks)
	if len(got) != 1 {
		t.Fatalf("got %d blocks, want 1", len(got))
	}
	if len(got[0].Lines) != 3 {
		t.Fatalf("kept the shorter block: %v", got[0].Lines)
	}
}

func TestDedupeKeepsDisjointBlocks(t *testing.T) {
	blocks := []Block{
		{Box: [4]int{0, 0, 100, 50}, Lines: []string{"eins"}},
		{Box: [4]int{0, 60, 100, 100}, Lines: []string{"zwei"}},
	}
	if got := dedupe(blocks); len(got) != 2 {
		t.Fatalf("got %d blocks, want 2", len(got))
	}
}

// A block read twice comes back with different crops, so neither is a clean
// subset of the other. Partial overlap must still collapse into one block.
func TestDedupeCollapsesPartialTwins(t *testing.T) {
	blocks := []Block{
		{Box: [4]int{64, 1269, 1592, 1521}, Lines: []string{"Roof rack", "with 3.5% individual", "Parking Assist", "sound system"}},
		{Box: [4]int{64, 1307, 1600, 1528}, Lines: []string{"with 3.5% inividuole", "Parking Assist", "sound system"}},
	}
	if got := dedupe(blocks); len(got) != 1 {
		t.Fatalf("got %d blocks, want 1: %+v", len(got), got)
	}
}

// Neighbours that merely touch keep both: they carry their own lines.
func TestDedupeKeepsTouchingBlocksWithOwnLines(t *testing.T) {
	blocks := []Block{
		{Box: [4]int{0, 0, 300, 100}, Lines: []string{"linke spalte zeile eins", "zwei"}},
		{Box: [4]int{0, 90, 300, 200}, Lines: []string{"rechter absatz ganz anderer", "inhalt"}},
	}
	if got := dedupe(blocks); len(got) != 2 {
		t.Fatalf("got %d blocks, want 2", len(got))
	}
}

// Two shifted variants of one region must become one block that keeps every
// line exactly once, in page order. Dropping one would lose text, keeping both
// would count it twice.
func TestMergeTwinsKeepsEveryLineOnce(t *testing.T) {
	a := Block{
		Box: [4]int{0, 0, 400, 200}, Score: 0.97, Rotation: 0,
		Lines: []string{"erste zeile", "zweite zeile", "dritte zeile"},
		boxes: [][4]int{{0, 10, 100, 30}, {0, 40, 100, 60}, {0, 70, 100, 90}},
	}
	b := Block{
		Box: [4]int{10, 15, 400, 210}, Score: 0.95, Rotation: 0,
		Lines: []string{"zweite zeile", "dritte zeile", "vierte zeile"},
		boxes: [][4]int{{0, 45, 100, 65}, {0, 75, 100, 95}, {0, 105, 100, 125}},
	}
	got := mergeTwins([]Block{a, b})
	if len(got) != 1 {
		t.Fatalf("got %d blocks, want 1", len(got))
	}
	want := []string{"erste zeile", "zweite zeile", "dritte zeile", "vierte zeile"}
	if len(got[0].Lines) != len(want) {
		t.Fatalf("lines %v, want %v", got[0].Lines, want)
	}
	for i := range want {
		if got[0].Lines[i] != want[i] {
			t.Fatalf("line %d is %q, want %q (order matters)", i, got[0].Lines[i], want[i])
		}
	}
}

// Unrelated blocks in different places must not be merged.
func TestMergeTwinsKeepsSeparateRegions(t *testing.T) {
	a := Block{Box: [4]int{0, 0, 200, 100}, Lines: []string{"oben links"}}
	b := Block{Box: [4]int{0, 400, 200, 500}, Lines: []string{"unten links"}}
	if got := mergeTwins([]Block{a, b}); len(got) != 2 {
		t.Fatalf("got %d blocks, want 2", len(got))
	}
}
