// Package textlayer turns a laid-out page into text with structure: the
// lines a screen reader would read, in reading order, grouped into blocks
// (headings with their level, paragraphs, list items, table cells), with the
// links and the places where a page may be cut.
//
// The engine offers no public way from a PageLayout to the lines and boxes
// inside it: PageLayout exports only Info, Links, Paint, Page and PaintVector,
// and the layout.Box that holds the lines stays unexported (measured
// 2026-11-19, docs/messungen.md). So this package does not read the layout —
// it watches it being painted. paint.Canvas is a public interface, and
// PageLayout.PaintVector calls StructuredCanvas.Mark for every DOM node and
// Canvas.Glyphs for every glyph run, in painting order, which for a page in
// normal flow is the reading order (paint/mark.go says so). A recorder that
// implements both gets the document's text and structure as a side effect of
// one paint.
//
// That keeps the engine foreign and untouched. If a later engine version
// exposes lines and blocks itself, this package is the one place to swap the
// source.
//
// What it does not know: the layout's own line boxes. A line's extent is
// estimated from its baseline and font size (see ascent/descent below), so a
// cut between pages is a candidate, not a measurement. Columns, floats and
// absolutely positioned boxes paint in an order that may differ from the
// reading order; none of that is measured yet.
package textlayer

import (
	"image"
	"strings"

	"github.com/go-webengine/engine"
	"github.com/go-webengine/engine/css"
	"github.com/go-webengine/engine/dom"
	"github.com/go-webengine/engine/paint"
)

// Line is one visual line of text, in reading order.
type Line struct {
	Text  string
	X     float64 // left edge of the first run, device px
	Y     float64 // baseline, device px from the page top
	Width float64 // from the first run's origin to the last glyph's origin
	Size  float64 // font size of the line's first run, px
	Node  *dom.Node
	Block int // index into Doc.Blocks
}

// Block is a run of lines that belong to the same element: a heading, a
// paragraph, a list item, a table cell.
type Block struct {
	Node  *dom.Node
	Role  string // the element's tag, e.g. "h1", "p", "li", "td"
	Level int    // heading level 1..6, 0 for everything else
	Text  string // its lines joined with a space
	Lines []int  // indices into Doc.Lines
}

// Link is an anchor with its target and the text that carries it.
type Link struct {
	Href string
	Text string
	Node *dom.Node  // the <a> element, for tying a PDF annotation to its tag
	Rect [4]float64 // x0, y0, x1, y1 in device px: the anchor's bounding box
}

// Doc is a laid-out page as text with structure.
type Doc struct {
	Lines  []Line
	Blocks []Block
	Links  []Link
	// Fields are the form controls on the page, in document order. Record
	// cannot fill them - it sees paint marks, and the engine paints controls
	// as artifacts - so whoever holds the live element index sets them
	// (fields.go: Fields).
	Fields []Field
	// Height is the content height the engine reports, device px.
	Height float64
}

// Record paints lay through a recorder once and returns what it saw. The
// PageLayout is painted, so a caller that only wants the text still pays one
// paint; that is the price of not touching the engine.
func Record(lay *engine.PageLayout) *Doc {
	r := &recorder{block: -1}
	lay.PaintVector(r)
	r.flushLine()
	d := &Doc{Lines: r.lines, Blocks: r.blocks, Height: float64(lay.Info().ContentHeight)}
	for _, l := range lay.Links() {
		link := Link{
			Href: l.Href,
			Node: l.Node,
			Rect: [4]float64{float64(l.Rect.Min.X), float64(l.Rect.Min.Y), float64(l.Rect.Max.X), float64(l.Rect.Max.Y)},
		}
		var sb strings.Builder
		for _, s := range r.spans {
			if s.node == nil || !inside(s.node, l.Node) {
				continue
			}
			if sb.Len() > 0 && s.space {
				sb.WriteByte(' ')
			}
			sb.WriteString(s.text)
		}
		link.Text = sb.String()
		d.Links = append(d.Links, link)
	}
	return d
}

// Text returns every line's text, one line per line, joined by newlines.
func (d *Doc) Text() string {
	var sb strings.Builder
	for i, l := range d.Lines {
		if i > 0 {
			sb.WriteByte('\n')
		}
		sb.WriteString(l.Text)
	}
	return sb.String()
}

// Heading is a block that is a heading: h1 to h6, or an element whose ARIA
// role is heading (aria-level gives the level).
func (b Block) Heading() bool { return b.Level > 0 }

// The line box is estimated from the font size, because the layout's own line
// boxes are not reachable: Ascender above the baseline, Descender below it.
// Both are the fractions Inter (the probe's font) uses, rounded outward so a
// page is never overfilled by the estimate. A page painter must use the same
// Descender: a line that reaches past a page's bottom edge belongs to the next
// page, and drawing it on both duplicates its text.
const (
	Ascender  = 0.80
	Descender = 0.25
)

// Top is the estimated top edge of the line, device px.
func (l Line) Top() float64 { return l.Y - Ascender*l.Size }

// Bottom is the estimated bottom edge of the line, device px.
func (l Line) Bottom() float64 { return l.Y + Descender*l.Size }

// Breaks returns the baseline of the first line of every page after the
// first if the document is cut into pages usable up to pageHeight device px:
// each page takes as many lines as fit, and a line taller than a page gets a
// page of its own rather than being dropped. The cut is between lines, never
// inside one, and it never falls inside a line's estimate.
//
// A paragraph is allowed to span two pages; that is stated by Breaks, not
// prevented. What the cut does not honour: CSS break-before/after,
// break-inside: avoid, orphans and widows — the engine's paginate does, but
// it needs a layout.Box this package cannot reach.
func (d *Doc) Breaks(pageHeight float64) []float64 {
	if pageHeight <= 0 || len(d.Lines) == 0 {
		return nil
	}
	var out []float64
	pageTop := 0.0
	for _, l := range d.Lines {
		if l.Bottom()-pageTop <= pageHeight {
			continue
		}
		if l.Y <= pageTop {
			// The first line on this page already overflows: let it, and
			// cut after it, exactly as paginate does.
			pageTop = l.Bottom()
			continue
		}
		out = append(out, l.Y)
		pageTop = l.Top()
	}
	return out
}

// span is one painted run: the text, the element it belongs to, and whether
// it starts after a gap (a space the layout inserted).
type span struct {
	node  *dom.Node
	text  string
	space bool
}

// recorder implements paint.Canvas and paint.StructuredCanvas and keeps what
// it is told, drawing nothing.
type recorder struct {
	lines  []Line
	blocks []Block
	spans  []span

	node     *dom.Node
	raw      *dom.Node // the node the mark named, text node included
	artifact bool

	cur       *line
	block     int // index of the open block, -1 before the first
	lastY     float64
	lastRight float64
	lastRaw   *dom.Node          // node of the previous run, for the space rule
	lastText  string             // text of the previous run
	lastSpace bool               // whether that node's own text holds a space
	spaceText map[*dom.Node]bool // cached answers for the space rule
}

type line struct {
	text    strings.Builder
	x, y    float64
	right   float64
	size    float64
	node    *dom.Node
	block   int
	space   bool
	started bool
}

// Mark records what the drawings that follow stand for. Artifacts — page
// backgrounds, borders, ::before text, aria-hidden content — are not text a
// reader needs, so they are dropped. A mark may name a text node; blocks are
// elements, so it is resolved to the nearest element that holds it.
func (r *recorder) Mark(m paint.Mark) {
	r.node = elementOf(m.Node)
	r.raw = m.Node
	r.artifact = m.Artifact
}

// elementOf returns the nearest element at or above n.
func elementOf(n *dom.Node) *dom.Node {
	for a := n; a != nil; a = a.Parent {
		if a.Type == dom.Element {
			return a
		}
	}
	return nil
}

func (r *recorder) Save()    {}
func (r *recorder) Restore() {}
func (r *recorder) Clip(p *paint.Path, evenOdd bool) {
}
func (r *recorder) Fill(p *paint.Path, c css.Color, even bool) {}
func (r *recorder) Shade(s paint.Shading)                      {}
func (r *recorder) Image(img image.Image, dst paint.Rect)      {}

// Glyphs appends one run to the open line, opening a new line when the
// baseline moves or the run belongs to another block.
func (r *recorder) Glyphs(run *paint.GlyphRun) {
	if r.artifact || run.Invisible || run.Font == nil {
		return
	}
	var sb strings.Builder
	for _, g := range run.Glyphs {
		sb.WriteString(g.Text)
	}
	text := sb.String()
	if strings.TrimSpace(text) == "" {
		return
	}
	blk := r.blockFor(r.node)
	if r.cur == nil || r.cur.block != blk || !sameBaseline(r.cur.y, run.Y) {
		r.flushLine()
		r.cur = &line{x: run.X, y: run.Y, right: run.X, size: run.Size, node: r.node, block: blk}
		r.lastY, r.lastRight = run.Y, run.X
	}
	if r.cur.started {
		// The previous run ended at lastRight, its last glyph's advance
		// included; a gap beyond that is the space the layout inserted.
		// Without one the runs are one word split by the shaper - unless the
		// run comes from another node: a page that puts every word in its own
		// span (measured on vuejs.org: 0.2 px between words, no space run at
		// all) then needs the space back, or the text reads
		// "andversatileframeworkforbuildingwebuserinterfaces".
		if run.X-r.lastRight > 0.1*run.Size || wordGap(r.lastSpace, r.lastText, text, run.Size, run.X-r.lastRight) {
			r.cur.text.WriteByte(' ')
			r.cur.space = true
		}
	}
	r.cur.text.WriteString(text)
	r.cur.started = true
	r.lastRaw, r.lastText = r.raw, text
	r.lastSpace = r.nodeHasSpace(r.node)
	r.lastRight = runRight(run)
	r.cur.right = r.lastRight
	r.spans = append(r.spans, span{node: r.node, text: text, space: r.cur.space})
}

// runRight is the x of the run's right edge: its origin plus every glyph's
// offset, plus the last glyph's advance.
func runRight(run *paint.GlyphRun) float64 {
	if len(run.Glyphs) == 0 {
		return run.X
	}
	last := run.Glyphs[len(run.Glyphs)-1]
	adv := 0.0
	if run.Font != nil && run.Font.UnitsPerEm() > 0 {
		adv = float64(run.Font.GlyphAdvance(last.ID)) / float64(run.Font.UnitsPerEm()) * run.Size
	}
	return run.X + last.X + adv
}

// wordGap decides whether two runs that sit on top of each other are two
// words rather than one. They are, when they come from different nodes and
// both sides look like the end and the start of a word: no punctuation where
// they meet. A negative gap means the runs overlap, which only happens with
// neighbouring boxes, never inside a word.
func wordGap(prevNodeHasSpace bool, lastText, text string, size, gap float64) bool {
	// Two runs that touch are two words when the element the previous run
	// came from writes its text with spaces (measured on vuejs.org: the h1
	// holds "The Progressive JavaScript Framework", the accent span only
	// "Progressive"), and one word when it does not ("<span>Hallo</span>
	// <span>Welt</span>" without whitespace is "HalloWelt").
	if !prevNodeHasSpace {
		return false
	}
	if gap < -0.5*size {
		return false
	}
	prev := []rune(lastText)
	next := []rune(text)
	if len(prev) == 0 || len(next) == 0 {
		return false
	}
	if strings.ContainsRune(" 	(", prev[len(prev)-1]) {
		return false
	}
	if strings.ContainsRune(" .,;:!?)]}%\u00b0\u2013\u2014-'\u2019\"", next[0]) {
		return false
	}
	return true
}

// nodeHasSpace says whether an element's own text contains whitespace, which
// is how the page tells us its words apart. The answer is cached: a page has
// a few hundred elements and thousands of runs.
func (r *recorder) nodeHasSpace(n *dom.Node) bool {
	if n == nil {
		return false
	}
	if r.spaceText == nil {
		r.spaceText = map[*dom.Node]bool{}
	}
	if v, ok := r.spaceText[n]; ok {
		return v
	}
	v := false
	var walk func(*dom.Node)
	walk = func(x *dom.Node) {
		if v || x == nil {
			return
		}
		if x.Type == dom.Text {
			if strings.ContainsAny(x.Text, " \t\n\r") {
				v = true
			}
			return
		}
		for _, c := range x.Children {
			walk(c)
		}
	}
	walk(n)
	r.spaceText[n] = v
	return v
}

func sameBaseline(a, b float64) bool {
	d := a - b
	return d < 0.01 && d > -0.01
}

// blockFor returns the block the node belongs to: the open block when the
// node is inside the block's element (a span or an anchor in a paragraph), a
// new block otherwise.
func (r *recorder) blockFor(n *dom.Node) int {
	if n == nil {
		return r.block
	}
	n = blockNodeFor(n)
	if r.block >= 0 && inside(n, r.blocks[r.block].Node) {
		return r.block
	}
	r.blocks = append(r.blocks, Block{Node: n, Role: roleOf(n), Level: levelOf(n)})
	r.block = len(r.blocks) - 1
	return r.block
}

// inlineFormatting names the elements that carry formatting only, never a
// block of their own. A heading whose whole text sits in <strong> used to be
// accounted to the <strong> - and then it was no heading any more, neither in
// the text view nor in the jump index (suntoad-2uh). The same holds for <a>:
// a link inside a sentence is part of the sentence, not a block.
var inlineFormatting = map[string]bool{
	"a": true, "abbr": true, "b": true, "bdi": true, "bdo": true, "big": true,
	"cite": true, "code": true, "data": true, "dfn": true, "em": true,
	"font": true, "i": true, "kbd": true, "mark": true, "nobr": true, "q": true,
	"s": true, "samp": true, "small": true, "span": true, "strong": true,
	"sub": true, "sup": true, "time": true, "tt": true, "u": true, "var": true,
	"wbr": true,
}

// blockNodeFor walks out of the formatting elements: the block is the nearest
// ancestor that can hold one.
func blockNodeFor(n *dom.Node) *dom.Node {
	for a := n; a != nil && a.Type == dom.Element; a = a.Parent {
		if role := roleOf(a); !inlineFormatting[role] {
			return a
		}
	}
	return n
}

// inside reports whether n is the element itself or one of its descendants.
func inside(n, root *dom.Node) bool {
	if root == nil {
		return false
	}
	for a := n; a != nil; a = a.Parent {
		if a == root {
			return true
		}
	}
	return false
}

// roleOf is the tag an element paints as, or its ARIA role when it carries
// one — the same rule the tagged PDF follows.
func roleOf(n *dom.Node) string {
	if r, ok := n.Attr["role"]; ok && r != "" {
		return r
	}
	return n.Tag
}

// levelOf is a heading's level: from the h1..h6 tag, or from an explicit
// aria-level on role="heading".
func levelOf(n *dom.Node) int {
	if len(n.Tag) == 2 && n.Tag[0] == 'h' && n.Tag[1] >= '1' && n.Tag[1] <= '6' {
		return int(n.Tag[1] - '0')
	}
	if n.Attr["role"] == "heading" {
		if a, ok := n.Attr["aria-level"]; ok && len(a) == 1 && a[0] >= '1' && a[0] <= '6' {
			return int(a[0] - '0')
		}
		return 2
	}
	return 0
}

// flushLine closes the open line and files it under its block.
func (r *recorder) flushLine() {
	if r.cur == nil {
		return
	}
	text := strings.TrimSpace(r.cur.text.String())
	if text != "" {
		i := len(r.lines)
		r.lines = append(r.lines, Line{
			Text:  text,
			X:     r.cur.x,
			Y:     r.cur.y,
			Width: r.cur.right - r.cur.x,
			Size:  r.cur.size,
			Node:  r.cur.node,
			Block: r.cur.block,
		})
		b := &r.blocks[r.cur.block]
		b.Lines = append(b.Lines, i)
		if b.Text == "" {
			b.Text = text
		} else {
			b.Text += " " + text
		}
	}
	r.cur = nil
}
