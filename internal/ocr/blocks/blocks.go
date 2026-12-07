// Package blocks is the part that makes ohkr ohkr: lines become blocks, each
// block's orientation is decided by reading it more than once, and duplicate
// blocks that the generous crop produced are dropped again.
package blocks

import (
	"image"
	"math"
	"sort"
	"strings"

	"github.com/gurucoyote/suntoad/internal/ocr/cv"
	"github.com/gurucoyote/suntoad/internal/ocr/engine"
	"github.com/gurucoyote/suntoad/internal/ocr/imgx"
)

// Line is one recognised line in page coordinates.
type Line struct {
	Text  string
	Score float64
	Box   [4]int // x0, y0, x1, y1
}

// Block is a group of lines that read together in one orientation.
type Block struct {
	Box      [4]int
	Rotation int
	Score    float64
	Lines    []string

	// boxes holds the position of each line on the page, parallel to Lines.
	// The output keeps the same order; the boxes are what the PDF text layer
	// needs to place a line exactly where the picture shows it.
	boxes [][4]int
}

// LineBoxes returns the position of each line on the page, parallel to Lines.
func (b Block) LineBoxes() [][4]int {
	if len(b.boxes) == len(b.Lines) {
		return b.boxes
	}
	return nil
}

// Text joins the block's lines.
func (b Block) Text() string { return strings.Join(b.Lines, "\n") }

// Options are the tunables. Defaults are the card settings.
type Options struct {
	Pad            int
	Rotations      []int
	JoinFactor     float64
	EarlyExit      float64
	FallbackBelow  float64
	FallbackMargin float64
	ReuseAbove     float64
	Reuse          bool
	// MinScore drops blocks the models were not sure about. Below this the
	// "text" is usually picture noise read as letters, which no reader wants.
	MinScore float64
}

// DefaultOptions returns the values the card runs used.
func DefaultOptions() Options {
	return Options{
		Pad:            8,
		Rotations:      []int{0, 180},
		JoinFactor:     0.9,
		EarlyExit:      0.90,
		FallbackBelow:  0.90,
		FallbackMargin: 0.02,
		ReuseAbove:     0.93,
		Reuse:          true,
		MinScore:       0.85,
	}
}

// ReadFunc recognises all text of an image. It is a function, not an interface,
// so tests can hand in a fake that answers per rotation.
type ReadFunc func(image.Image) ([]engine.Line, error)

// Analyse reads the page, groups lines into blocks and reads every block in
// its own orientation.
func Analyse(read ReadFunc, page *imgx.Mat, opts Options) ([]Block, error) {
	first, err := read(page.RGBAImage())
	if err != nil {
		return nil, err
	}
	lines, unread := splitLines(first)
	groups := group(lines, opts.JoinFactor)
	boxes := provisional(groups, page.W, page.H, opts.Pad)

	out := make([]Block, 0, len(groups))
	for i, lines := range groups {
		box := boxes[i]
		above, below := neighbours(boxes, i, box)
		// Grow by about one line height, never by half the block: a group that
		// contains one tall false detection would otherwise grow over the page.
		step := int(medianHeight(lines) * 1.5)
		if step < 1 {
			step = opts.Pad
		}
		box = grow(box, above, below, page.H, step)
		if box[2] <= box[0] || box[3] <= box[1] {
			continue
		}

		mean := meanScore(lines)
		if opts.Reuse && mean >= opts.ReuseAbove {
			out = append(out, Block{Box: box, Rotation: 0, Score: mean, Lines: texts(lines), boxes: boxesOf(lines)})
			continue
		}

		crop := page.Sub(imgx.Rect{X0: box[0], Y0: box[1], X1: box[2], Y1: box[3]})
		best, err := readBest(read, crop, opts)
		if err != nil {
			return nil, err
		}
		pageBoxes := toPageBoxes(best.rotation, crop.W, crop.H, best.boxes, box[0], box[1], 1)
		orderedLines, orderedBoxes := sortReadingOrder(best.rotation, best.lines, pageBoxes)
		out = append(out, Block{
			Box:      box,
			Rotation: best.rotation,
			Score:    best.score,
			Lines:    orderedLines,
			boxes:    orderedBoxes,
		})

	}

	out = append(out, readUnread(read, page, unread)...)
	out = mergeTwins(out)

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Box[1] != out[j].Box[1] {
			return out[i].Box[1] < out[j].Box[1]
		}
		return out[i].Box[0] < out[j].Box[0]
	})
	return dropWeak(dedupe(out), opts.MinScore), nil
}

type candidate struct {
	score    float64
	rotation int
	lines    []string
	boxes    [][4]int // in the coordinate system of the rotated crop
}

// readBest tries the configured rotations, stops early on a good score, and
// only for tall narrow blocks also tries 90 and 270. Wide blocks are never
// turned sideways: a sideways crop scores high while it silently merges lines.
func readBest(read ReadFunc, crop *imgx.Mat, opts Options) (candidate, error) {
	var best candidate
	have := false
	for _, deg := range opts.Rotations {
		score, lines, boxes, err := readRotated(read, crop, deg)
		if err != nil {
			return candidate{}, err
		}
		if !have || better(score, lines, best) {
			best, have = candidate{score, deg, lines, boxes}, true
		}
		if score >= opts.EarlyExit {
			break
		}
	}

	w := crop.W
	h := crop.H
	if h > 3*w && (!have || best.score < opts.FallbackBelow) {
		current := 0.0
		if have {
			current = best.score
		}
		for _, deg := range []int{90, 270} {
			score, lines, boxes, err := readRotated(read, crop, deg)
			if err != nil {
				return candidate{}, err
			}
			if score > current+opts.FallbackMargin {
				best, have = candidate{score, deg, lines, boxes}, true
			}
		}
	}
	return best, nil
}

// better prefers a clearly higher score, and on a tie prefers more text,
// because a wrong crop merges lines and still scores high.
func better(score float64, lines []string, best candidate) bool {
	if score > best.score+0.02 {
		return true
	}
	if math.Abs(score-best.score) <= 0.02 && textLen(lines) > textLen(best.lines) {
		return true
	}
	return false
}

func readRotated(read ReadFunc, crop *imgx.Mat, deg int) (float64, []string, [][4]int, error) {
	var rotated *imgx.Mat
	switch deg {
	case 0:
		rotated = crop
	case 90:
		rotated = imgx.Rotate90(crop)
	case 180:
		rotated = imgx.Rotate180(crop)
	case 270:
		rotated = imgx.Rotate270(crop)
	default:
		rotated = imgx.Rotate(crop, float64(deg))
	}
	got, err := read(rotated.RGBAImage())
	if err != nil {
		return 0, nil, nil, err
	}
	lines, _ := splitLines(got)
	return meanScore(lines), texts(lines), boxesOf(lines), nil
}

// group puts lines into blocks by height similarity and the gap above them.
func group(lines []Line, joinFactor float64) [][]Line {
	sorted := append([]Line(nil), lines...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Box[1] < sorted[j].Box[1] })

	var blocks [][]Line
	for _, line := range sorted {
		height := math.Max(float64(line.Box[3]-line.Box[1]), 1)
		placed := false
		if n := len(blocks); n > 0 {
			last := blocks[n-1]
			prev := last[len(last)-1]
			prevHeight := math.Max(float64(prev.Box[3]-prev.Box[1]), 1)
			gap := float64(line.Box[1] - prev.Box[3])
			similar := math.Max(height/prevHeight, prevHeight/height) < 1.6
			near := gap < -prevHeight*0.5 || gap < prevHeight*joinFactor
			// Lines only belong together when they also sit above each other.
			// Without this test a false detection in the picture that happens to
			// be close in y joins the text column.
			if similar && near && overlapsX(line.Box, prev.Box) {
				blocks[n-1] = append(last, line)
				placed = true
			}
		}
		if !placed {
			blocks = append(blocks, []Line{line})
		}
	}
	return blocks
}

// provisional cuts each group by line height, not by a fixed pixel pad.
func provisional(groups [][]Line, w, h, pad int) [][4]int {
	boxes := make([][4]int, len(groups))
	for i, lines := range groups {
		heights := make([]float64, len(lines))
		for k, l := range lines {
			heights[k] = float64(l.Box[3] - l.Box[1])
		}
		sort.Float64s(heights)
		median := math.Max(heights[len(heights)/2], 1)
		padX := int(math.Max(float64(pad), median*1.2))
		padY := int(math.Max(float64(pad), median*1.0))

		x0, y0 := math.MaxInt32, math.MaxInt32
		x1, y1 := math.MinInt32, math.MinInt32
		for _, l := range lines {
			x0 = min(x0, l.Box[0])
			y0 = min(y0, l.Box[1])
			x1 = max(x1, l.Box[2])
			y1 = max(y1, l.Box[3])
		}
		boxes[i] = [4]int{
			max(x0-padX, 0), max(y0-padY, 0),
			min(x1+padX, w), min(y1+padY, h),
		}
	}
	return boxes
}

// neighbours finds the blocks directly above and below in the same column.
func neighbours(boxes [][4]int, i int, box [4]int) (above, below int) {
	above, below = -1, -1
	for j, b := range boxes {
		if j == i || !(b[0] < box[2] && box[0] < b[2]) {
			continue
		}
		if b[3] <= box[1] && (above < 0 || b[3] > above) {
			above = b[3]
		}
		if b[1] >= box[3] && (below < 0 || b[1] < below) {
			below = b[1]
		}
	}
	return above, below
}

// grow lets a block into its own whitespace, up to the neighbour or the page
// edge. An upside down field is often detected short, so the growth matters.
func grow(box [4]int, above, below, pageH, step int) [4]int {
	x0, y0, x1, y1 := box[0], box[1], box[2], box[3]
	if above >= 0 {
		y0 = max(y0-step, above+2)
	} else {
		y0 = max(y0-step, 0)
	}
	if below >= 0 {
		y1 = min(y1+step, max(below-2, 0))
	} else {
		y1 = min(y1+step, pageH)
	}
	return [4]int{x0, y0, x1, y1}
}

// dedupe drops a block whose lines all appear in a longer overlapping block.
func dedupe(blocks []Block) []Block {
	var keep []Block
	for i, block := range blocks {
		own := normalised(block.Lines)
		drop := false
		for j, other := range blocks {
			if i == j || !overlaps(block.Box, other.Box) || len(own) == 0 {
				continue
			}
			// A block read twice does not come back as a clean subset of the
			// other: the crops differ, so each holds lines the other lacks. Drop
			// the smaller one when most of its lines are also in the larger and
			// the two boxes cover the same area.
			otherLines := normalised(other.Lines)
			shared := 0
			for _, line := range own {
				if containsLine(otherLines, line) {
					shared++
				}
			}
			mostlyShared := float64(shared) >= 0.5*float64(len(own))
			sameArea := overlapRatio(block.Box, other.Box) > 0.6
			if mostlyShared && sameArea && len(other.Text()) > len(block.Text()) {
				drop = true
				break
			}
		}
		if !drop {
			keep = append(keep, block)
		}
	}
	return keep
}

func normalised(lines []string) []string {
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		var b strings.Builder
		for _, r := range strings.ToLower(line) {
			if isAlnum(r) || r == ' ' {
				b.WriteRune(r)
			}
		}
		if s := strings.Join(strings.Fields(b.String()), " "); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func isAlnum(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r > 127 && strings.ToLower(string(r)) != strings.ToUpper(string(r))
}

// overlapRatio is the share of the smaller box that the two boxes share.
func overlapRatio(a, b [4]int) float64 {
	w := minInt(a[2], b[2]) - maxInt(a[0], b[0])
	h := minInt(a[3], b[3]) - maxInt(a[1], b[1])
	if w <= 0 || h <= 0 {
		return 0
	}
	smaller := minInt((a[2]-a[0])*(a[3]-a[1]), (b[2]-b[0])*(b[3]-b[1]))
	if smaller <= 0 {
		return 0
	}
	return float64(w*h) / float64(smaller)
}

func maxInt(a, b int) int {
	if b > a {
		return b
	}
	return a
}

// overlapsX reports whether two boxes share horizontal space, at least a third
// of the narrower one.
func overlapsX(a, b [4]int) bool {
	share := minInt(a[2], b[2]) - maxInt(a[0], b[0])
	smaller := minInt(a[2]-a[0], b[2]-b[0])
	if share <= 0 || smaller <= 0 {
		return false
	}
	return float64(share) >= 0.3*float64(smaller)
}

func overlaps(a, b [4]int) bool {
	return a[0] < b[2] && b[0] < a[2] && a[1] < b[3] && b[1] < a[3]
}

// containsLine matches with tolerance: the same block read twice comes back
// slightly different ("Assist Hands-On" against "Assist Hands On"), and exact
// comparison would keep both copies.
func containsLine(list []string, s string) bool {
	for _, v := range list {
		if v == s || similarText(v, s) {
			return true
		}
	}
	return false
}

func similarText(a, b string) bool {
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	ra, rb := []rune(a), []rune(b)
	longest := max(len(rb), len(ra))
	if float64(absInt(len(ra)-len(rb)))/float64(longest) > 0.3 {
		return false
	}
	return float64(longest-editDistance(ra, rb))/float64(longest) >= 0.85
}

func editDistance(a, b []rune) int {
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = minInt(cur[j-1]+1, minInt(prev[j]+1, prev[j-1]+cost))
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}

func minInt(a, b int) int {
	if b < a {
		return b
	}
	return a
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// splitLines separates lines that were read from detections that produced no
// text. The empty ones are not garbage: a sideways column is detected as a tall
// narrow box and the recognizer, which reads left to right, returns nothing.
func splitLines(in []engine.Line) (read, unread []Line) {
	for _, l := range in {
		x0, y0, x1, y1 := quadBox(l.Quad)
		line := Line{Text: l.Text, Score: l.Score, Box: [4]int{x0, y0, x1, y1}}
		// Sideways text comes back as a tall narrow box. Even when the
		// recognizer returns a character for it, that reading is junk ("z" for
		// a whole column), and such a line would chain the page into one block.
		// A reading the models are not sure about is usually picture noise read
		// as letters. Kept, such a line chains unrelated groups together.
		// Weak readings stay in: a line the models are unsure about is often a
		// field the block pass reads correctly later, so filtering by score here
		// cost eleven points of recall when it was tried.
		if strings.TrimSpace(l.Text) == "" || y1-y0 >= 3*(x1-x0) {
			unread = append(unread, line)
			continue
		}
		read = append(read, line)
	}
	return read, unread
}

// readUnread turns text-less detections into blocks by trying every rotation.
// Only the shape a sideways field has is tried (tall and narrow); everything
// else stays out, because a wrong rotation can produce confident nonsense.
func readUnread(read ReadFunc, page *imgx.Mat, unread []Line) []Block {
	var out []Block
	for _, u := range unread {
		w := u.Box[2] - u.Box[0]
		h := u.Box[3] - u.Box[1]
		if w < 8 || h < 8 || h < 2*w {
			continue
		}
		crop := page.Sub(imgx.Rect{X0: u.Box[0], Y0: u.Box[1], X1: u.Box[2], Y1: u.Box[3]})
		// A sideways column is only as tall as the type is wide, often under
		// 30 pixels. Upscaling it to the recognizer's 48 pixel input height
		// gives it real pixels instead of interpolated mush.
		scale := 1.0
		if min(w, h) < 48 {
			scale = 2
			crop = imgx.ResizeBilinear(crop, int(float64(crop.W)*scale), int(float64(crop.H)*scale))
		}
		var best candidate
		have := false
		for _, deg := range []int{90, 270, 0, 180} {
			score, lines, boxes, err := readRotated(read, crop, deg)
			if err != nil {
				continue
			}
			if len(lines) == 0 || score < 0.5 {
				continue
			}
			if !have || better(score, lines, best) {
				best, have = candidate{score, deg, lines, boxes}, true
			}
		}
		if have {
			pageBoxes := toPageBoxes(best.rotation, crop.W, crop.H, best.boxes, u.Box[0], u.Box[1], scale)
			orderedLines, orderedBoxes := sortReadingOrder(best.rotation, best.lines, pageBoxes)
			out = append(out, Block{
				Box:      u.Box,
				Rotation: best.rotation,
				Score:    best.score,
				Lines:    orderedLines,
				boxes:    orderedBoxes,
			})
		}
	}
	return out
}

// quadBox is the axis aligned frame of a quad, like rusto's frame field.
func quadBox(q [4]cv.Pt) (x0, y0, x1, y1 int) {
	fx0, fy0 := math.Inf(1), math.Inf(1)
	fx1, fy1 := math.Inf(-1), math.Inf(-1)
	for _, p := range q {
		fx0, fy0 = math.Min(fx0, p.X), math.Min(fy0, p.Y)
		fx1, fy1 = math.Max(fx1, p.X), math.Max(fy1, p.Y)
	}
	return int(math.Max(fx0, 0)), int(math.Max(fy0, 0)), int(math.Max(fx1, 0)), int(math.Max(fy1, 0))
}

func meanScore(lines []Line) float64 {
	if len(lines) == 0 {
		return 0
	}
	var sum float64
	for _, l := range lines {
		sum += l.Score
	}
	return sum / float64(len(lines))
}

// dropWeak removes blocks below the confidence floor.
func dropWeak(blocks []Block, minScore float64) []Block {
	if minScore <= 0 {
		return blocks
	}
	out := blocks[:0]
	for _, b := range blocks {
		if b.Score < minScore {
			continue
		}
		out = append(out, b)
	}
	return out
}

// medianHeight is the typical line height of a group, which is the natural unit
// for growing a block into its own whitespace.
func medianHeight(lines []Line) float64 {
	if len(lines) == 0 {
		return 0
	}
	heights := make([]float64, len(lines))
	for i, l := range lines {
		heights[i] = float64(l.Box[3] - l.Box[1])
	}
	sort.Float64s(heights)
	return math.Max(heights[len(heights)/2], 1)
}

func boxesOf(lines []Line) [][4]int {
	out := make([][4]int, len(lines))
	for i, l := range lines {
		out[i] = l.Box
	}
	return out
}

// sortReadingOrder orders the lines of a block by the position of their boxes,
// because the order the recognizer returns them in is not reliable: for a field
// that was read upside down it comes back bottom to top.
func sortReadingOrder(rotation int, lines []string, boxes [][4]int) ([]string, [][4]int) {
	if len(lines) != len(boxes) || len(lines) < 2 {
		return lines, boxes
	}
	idx := make([]int, len(lines))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool {
		ia, ib := idx[a], idx[b]
		ya, yb := boxes[ia][1], boxes[ib][1]
		if ya != yb {
			if rotation == 180 {
				return ya > yb
			}
			return ya < yb
		}
		xa, xb := boxes[ia][0], boxes[ib][0]
		if rotation == 180 {
			return xa > xb
		}
		return xa < xb
	})
	outLines := make([]string, len(lines))
	outBoxes := make([][4]int, len(boxes))
	for i, from := range idx {
		outLines[i] = lines[from]
		outBoxes[i] = boxes[from]
	}
	return outLines, outBoxes
}

// toPageBoxes maps line boxes from a rotated crop back onto the page. The
// rotations are the ones imgx applies: clockwise 90, half turn, clockwise 270.
func toPageBoxes(deg, cropW, cropH int, boxes [][4]int, offX, offY int, scale float64) [][4]int {
	out := make([][4]int, len(boxes))
	for i, b := range boxes {
		var m [4]int
		switch deg {
		case 90:
			m = [4]int{b[1], cropH - 1 - b[2], b[3], cropH - 1 - b[0]}
		case 180:
			m = [4]int{cropW - 1 - b[2], cropH - 1 - b[3], cropW - 1 - b[0], cropH - 1 - b[1]}
		case 270:
			m = [4]int{cropW - 1 - b[3], b[0], cropW - 1 - b[1], b[2]}
		default:
			m = b
		}
		out[i] = [4]int{
			offX + int(float64(m[0])/scale), offY + int(float64(m[1])/scale),
			offX + int(float64(m[2])/scale), offY + int(float64(m[3])/scale),
		}
	}
	return out
}

func texts(lines []Line) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = l.Text
	}
	return out
}

func textLen(lines []string) int {
	n := 0
	for _, l := range lines {
		n += len(l)
	}
	return n
}
