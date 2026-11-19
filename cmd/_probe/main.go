// Throwaway probe: does a recording paint.Canvas see enough of the layout to
// rebuild text lines and their order, without any engine change?
package main

import (
	"context"
	"fmt"
	"image"
	"os"
	"strings"
	"time"

	"github.com/go-webengine/engine"
	"github.com/go-webengine/engine/css"
	"github.com/go-webengine/engine/paint"
)

type rec struct {
	out     []string
	node    string
	glyphs  int
	lines   int
	lastY   float64
	started bool
}

func nodeName(n interface{ }) string { return "" }

func tag(m paint.Mark) string {
	if m.Artifact {
		return "(artifact)"
	}
	if m.Label {
		return "(label)"
	}
	if m.Node == nil {
		return "(nil)"
	}
	return m.Node.Tag
}

func (r *rec) Mark(m paint.Mark) { r.node = tag(m) }

func (r *rec) Save()    {}
func (r *rec) Restore() {}
func (r *rec) Clip(p *paint.Path, evenOdd bool) {
}
func (r *rec) Fill(p *paint.Path, c css.Color, evenOdd bool) {}
func (r *rec) Shade(s paint.Shading)                        {}
func (r *rec) Image(img image.Image, dst paint.Rect)        {}

func (r *rec) Glyphs(run *paint.GlyphRun) {
	if run.Invisible {
		return
	}
	var sb strings.Builder
	for _, g := range run.Glyphs {
		sb.WriteString(g.Text)
	}
	txt := strings.TrimSpace(sb.String())
	if txt == "" {
		return
	}
	r.glyphs++
	if !r.started || run.Y != r.lastY {
		r.lines++
		r.started = true
		r.lastY = run.Y
		r.out = append(r.out, fmt.Sprintf("LINE y=%7.2f | %-10s | %s", run.Y, r.node, txt))
		return
	}
	r.out = append(r.out, fmt.Sprintf("     y=%7.2f | %-10s | %s", run.Y, r.node, txt))
}

func main() {
	src, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	var (
		scale        = 72.0 / 96.0
		pageW, pageH = 595.0, 842.0
	)
	viewport := image.Rect(0, 0, int(pageW/scale), int(pageH/scale))
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	e := engine.New()
	lay, err := e.LayoutHTML(ctx, string(src), "file:///root/joshua/testdata/", viewport)
	if err != nil {
		panic(err)
	}
	r := &rec{}
	lay.PaintVector(r)
	fmt.Printf("glyph runs: %d, distinct baselines: %d, content height: %d px\n\n",
		r.glyphs, r.lines, lay.Info().ContentHeight)
	for _, l := range r.out {
		fmt.Println(l)
	}
	fmt.Printf("\nlinks: %d\n", len(lay.Links()))
}
