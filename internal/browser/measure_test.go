package browser

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gurucoyote/suntoad/fetch"
)

// lineShape counts how a page breaks into lines: lines, words, and lines that
// carry a single word. One word per line is what a screenreader reads as words
// instead of sentences (suntoad-cp4).
type lineShape struct {
	Lines, Words, OneWord int
}

func (s lineShape) Share() float64 {
	if s.Lines == 0 {
		return 0
	}
	return 100 * float64(s.OneWord) / float64(s.Lines)
}

func (s lineShape) String() string {
	return fmt.Sprintf("%d Zeilen, %d Woerter, %d Ein-Wort-Zeilen (%.0f Prozent)",
		s.Lines, s.Words, s.OneWord, s.Share())
}

func shapeOf(p *Page) lineShape {
	var s lineShape
	for _, line := range p.Runes() {
		text := strings.TrimSpace(string(line))
		if text == "" {
			continue
		}
		s.Lines++
		n := len(strings.Fields(text))
		s.Words += n
		if n == 1 {
			s.OneWord++
		}
	}
	return s
}

// TestMeasureLineShape counts the shape of a page. It is a measurement, not a
// check: it passes whatever the numbers are. A test that failed on the shape
// would refuse to measure the very pages it is meant to report on.
//
//	SUNTOAD_MEASURE_URL=https://vuejs.org/ go test ./internal/browser -run LineShape -v
func TestMeasureLineShape(t *testing.T) {
	target := os.Getenv("SUNTOAD_MEASURE_URL")
	if target == "" {
		t.Skip("set SUNTOAD_MEASURE_URL to measure a page")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	p, err := Load(ctx, fetch.New(), target, 100) // 100 columns is an A4 page at 794 px
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	t.Logf("%s: %s", target, shapeOf(p))
}

// TestMeasureLineShapeFromFile is the same count for a local file, so the
// measurement can be repeated without the network.
func TestMeasureLineShapeFromFile(t *testing.T) {
	path := os.Getenv("SUNTOAD_MEASURE_FILE")
	if path == "" {
		t.Skip("set SUNTOAD_MEASURE_FILE to measure a file")
	}
	p, err := Load(context.Background(), fetch.New(), path, 100)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	t.Logf("%s: %s", path, shapeOf(p))
}
