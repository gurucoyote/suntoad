// Command _probe is a throwaway: which nodes do the runs of a span-per-word
// page carry, and what text sits in them?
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
	"github.com/go-webengine/engine/dom"
	"github.com/go-webengine/engine/paint"

	"github.com/gurucoyote/suntoad/fetch"
)

type probe struct {
	n     int
	last  float64
	node  *dom.Node
	raw   *dom.Node
	limit int
}

func (p *probe) Mark(m paint.Mark) {
	p.raw = m.Node
	for a := m.Node; a != nil; a = a.Parent {
		if a.Type == dom.Element {
			p.node = a
			break
		}
	}
}
func (p *probe) Save()                                         {}
func (p *probe) Restore()                                      {}
func (p *probe) Clip(path *paint.Path, evenOdd bool)           {}
func (p *probe) Fill(path *paint.Path, c css.Color, even bool) {}
func (p *probe) Shade(s paint.Shading)                         {}
func (p *probe) Image(img image.Image, dst paint.Rect)         {}

func (p *probe) Glyphs(run *paint.GlyphRun) {
	var sb strings.Builder
	for _, g := range run.Glyphs {
		sb.WriteString(g.Text)
	}
	text := sb.String()
	right := run.X
	if len(run.Glyphs) > 0 {
		last := run.Glyphs[len(run.Glyphs)-1]
		adv := 0.0
		if run.Font != nil && run.Font.UnitsPerEm() > 0 {
			adv = float64(run.Font.GlyphAdvance(last.ID)) / float64(run.Font.UnitsPerEm()) * run.Size
		}
		right = run.X + last.X + adv
	}
	if p.n < p.limit {
		tag, class, rawType, rawText := "", "", "", ""
		if p.node != nil {
			tag, class = p.node.Tag, p.node.Attr["class"]
		}
		if p.raw != nil {
			rawType = "elem"
			if p.raw.Type == dom.Text {
				rawType = "text"
				rawText = p.raw.Text
				if len(rawText) > 40 {
					rawText = rawText[:40]
				}
			}
		}
		fmt.Printf("  %2d y=%7.2f x=%7.2f gap=%6.2f size=%4.1f %-14q node=<%s class=%q> raw=%s %q\n",
			p.n, run.Y, run.X, run.X-p.last, run.Size, text, tag, class, rawType, rawText)
	}
	p.n++
	p.last = right
}

func main() {
	target := os.Args[1]
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()
	s := fetch.New()
	doc, err := s.Get(ctx, target)
	if err != nil {
		panic(err)
	}
	root, err := dom.Parse(doc.HTML)
	if err != nil {
		panic(err)
	}
	e := s.Engine()
	d := &engine.Document{URL: doc.URL, Title: doc.Title, Root: root, HTML: doc.HTML}
	lay := e.LayoutDocument(ctx, d, image.Rect(0, 0, 640, 20000))
	p := &probe{last: -1, limit: 200}
	lay.PaintVector(p)
	fmt.Printf("runs=%d\n", p.n)
}
