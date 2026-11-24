package blocks

// mergeTwins joins blocks that cover the same area. On dense multi column pages
// the crop step produces several slightly shifted variants of one region: each
// holds lines the others lack, so dropping one loses text and keeping both
// doubles it. Merging keeps every line exactly once.
func mergeTwins(blocks []Block) []Block {
	merged := append([]Block(nil), blocks...)
	for {
		joined := false
		for i := 0; i < len(merged) && !joined; i++ {
			for j := i + 1; j < len(merged); j++ {
				if !sameRegion(merged[i], merged[j]) {
					continue
				}
				merged[i] = joinBlocks(merged[i], merged[j])
				merged = append(merged[:j], merged[j+1:]...)
				joined = true
				break
			}
		}
		if !joined {
			return merged
		}
	}
}

// sameRegion says whether two blocks describe the same area of the page: their
// boxes overlap strongly and they share a fair share of their lines.
func sameRegion(a, b Block) bool {
	// Blocks read in different orientations are different content that happens
	// to overlap (a sideways stamp across a field), never one region read twice.
	if a.Rotation != b.Rotation {
		return false
	}
	if overlapRatio(a.Box, b.Box) < 0.7 {
		return false
	}
	// One region read twice produces two boxes of similar size. A huge
	// difference in area means a false detection on top of real text.
	if areaRatio(a.Box, b.Box) > 2.5 {
		return false
	}
	small := minInt(len(a.Lines), len(b.Lines))
	if small == 0 {
		return false
	}
	shared := 0
	other := normalised(b.Lines)
	if len(b.Lines) < len(a.Lines) {
		other = normalised(a.Lines)
	}
	for _, line := range a.Lines {
		if containsLine(other, normaliseLine(line)) {
			shared++
		}
	}
	if len(b.Lines) < len(a.Lines) {
		shared = 0
		for _, line := range b.Lines {
			if containsLine(normalised(a.Lines), normaliseLine(line)) {
				shared++
			}
		}
	}
	return float64(shared) >= 0.5*float64(small)
}

// joinBlocks returns one block covering both, with every line once and in the
// order the lines had on the page.
func joinBlocks(a, b Block) Block {
	keep, add := a, b
	if len(b.Lines) > len(a.Lines) {
		keep, add = b, a
	}
	known := normalised(keep.Lines)
	lines := append([]string(nil), keep.Lines...)
	boxes := append([][4]int(nil), keep.boxes...)
	for i, line := range add.Lines {
		if containsLine(known, normaliseLine(line)) {
			continue
		}
		lines = append(lines, line)
		if i < len(add.boxes) {
			boxes = append(boxes, add.boxes[i])
		} else {
			boxes = append(boxes, [4]int{0, int(^uint(0) >> 1), 0, int(^uint(0) >> 1)})
		}
	}

	score := keep.Score
	if add.Score > score {
		score = add.Score
	}
	return Block{
		Box: [4]int{
			minInt(a.Box[0], b.Box[0]), minInt(a.Box[1], b.Box[1]),
			maxInt(a.Box[2], b.Box[2]), maxInt(a.Box[3], b.Box[3]),
		},
		Rotation: keep.Rotation,
		Score:    score,
		Lines:    lines,
		boxes:    boxes,
	}
}

// areaRatio is the larger area divided by the smaller one.
func areaRatio(a, b [4]int) float64 {
	aa := float64((a[2] - a[0]) * (a[3] - a[1]))
	ab := float64((b[2] - b[0]) * (b[3] - b[1]))
	if aa <= 0 || ab <= 0 {
		return 1e9
	}
	if ab > aa {
		aa, ab = ab, aa
	}
	return aa / ab
}

func normaliseLine(line string) string {
	n := normalised([]string{line})
	if len(n) == 0 {
		return ""
	}
	return n[0]
}
