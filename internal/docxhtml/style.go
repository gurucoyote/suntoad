package docxhtml

// Styles: list them, show what a paragraph really looks like, apply a style,
// change one, create one, set the document's base font.
//
// A style change reaches every paragraph that uses the style - that is the whole
// point of a style, and the reason the output says so plainly. Direct formatting
// on one paragraph reaches only that paragraph.

import (
	"slices"
	"strconv"
	"strings"
)

// Order of children inside run properties and inside a style, from the schema.
// Word ignores elements in the wrong order without a word, so every insert goes
// through putOrdered.
var rPrOrder = []string{
	"w:rStyle", "w:rFonts", "w:b", "w:bCs", "w:i", "w:iCs", "w:caps", "w:smallCaps",
	"w:strike", "w:dstrike", "w:outline", "w:shadow", "w:emboss", "w:imprint",
	"w:noProof", "w:snapToGrid", "w:vanish", "w:webHidden", "w:color", "w:spacing",
	"w:w", "w:kern", "w:position", "w:sz", "w:szCs", "w:highlight", "w:u", "w:effect",
	"w:bdr", "w:shd", "w:fitText", "w:vertAlign", "w:rtl", "w:cs", "w:em", "w:lang",
	"w:eastAsianLayout", "w:specVanish", "w:oMath",
}

var styleOrder = []string{
	"w:name", "w:aliases", "w:basedOn", "w:next", "w:link", "w:autoRedefine",
	"w:hidden", "w:uiPriority", "w:semiHidden", "w:unhideWhenUsed", "w:qFormat",
	"w:locked", "w:personal", "w:personalCompose", "w:personalReply", "w:rsid",
	"w:pPr", "w:rPr", "w:tblPr", "w:trPr", "w:tcPr", "w:tblStylePr",
}

// styleInfo is one entry of styles.xml.
type styleInfo struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Type    string `json:"type"`
	BasedOn string `json:"basedOn,omitempty"`
	Default bool   `json:"default,omitempty"`
	Node    *node  `json:"-"`
}

func rank(order []string, name string) int {
	for i, v := range order {
		if v == name {
			return i
		}
	}
	return len(order)
}

// openUp turns a self-closing element into one with a body, keeping its
// attributes. Without this, a child added to <w:tcPr/> is silently dropped on
// the way out: the start tag still says "I am empty".
func openUp(n *node) {
	if n == nil || !n.selfClose {
		return
	}
	raw := strings.TrimSpace(n.raw)
	raw = strings.TrimSuffix(raw, "/>")
	raw = strings.TrimRight(raw, " ")
	n.raw = raw + ">"
	n.selfClose = false
}

// putOrdered replaces or inserts a child element so that the schema order holds.
func putOrdered(parent *node, name, raw string, order []string) *node {
	for _, c := range parent.children {
		if c.isElement(name) {
			c.raw = raw
			c.selfClose = strings.HasSuffix(strings.TrimSpace(raw), "/>")
			c.children = nil
			return c
		}
	}
	openUp(parent)
	n := &node{kind: kElement, raw: raw, name: name,
		selfClose: strings.HasSuffix(strings.TrimSpace(raw), "/>"), parent: parent}
	r := rank(order, name)
	at := len(parent.children)
	for i, c := range parent.children {
		if c.kind == kElement && rank(order, c.name) > r {
			at = i
			break
		}
	}
	parent.children = insertNodeAt(parent.children, n, at)
	return n
}

func dropChild(parent *node, name string) {
	out := parent.children[:0]
	for _, c := range parent.children {
		if !c.isElement(name) {
			out = append(out, c)
		}
	}
	parent.children = out
}

func (d *doc) stylesRoot() *node {
	for _, root := range d.styles {
		if root.isElement("w:styles") {
			return root
		}
	}
	return nil
}

func (d *doc) styleList() []styleInfo {
	root := d.stylesRoot()
	if root == nil {
		return nil
	}
	var out []styleInfo
	for _, s := range root.kids("w:style") {
		si := styleInfo{Node: s}
		si.ID, _ = s.attr("w:styleId")
		si.Type, _ = s.attr("w:type")
		if v, ok := s.attr("w:default"); ok {
			si.Default = v == "1" || v == "true" || v == "on"
		}
		if n := s.child("w:name"); n != nil {
			si.Name, _ = n.attr("w:val")
		}
		if b := s.child("w:basedOn"); b != nil {
			si.BasedOn, _ = b.attr("w:val")
		}
		out = append(out, si)
	}
	return out
}

func (d *doc) styleByID(id string) *styleInfo {
	for _, s := range d.styleList() {
		if strings.EqualFold(s.ID, id) {
			cp := s
			return &cp
		}
	}
	return nil
}

func (d *doc) styleByName(name string) *styleInfo {
	for _, s := range d.styleList() {
		if strings.EqualFold(s.Name, name) {
			cp := s
			return &cp
		}
	}
	return nil
}

// defaultStyle returns the style marked as the document default of that type.
func (d *doc) defaultStyle(typ string) *styleInfo {
	for _, s := range d.styleList() {
		if s.Type == typ && s.Default {
			cp := s
			return &cp
		}
	}
	return nil
}

// styleUsage counts how many paragraphs and runs carry a style id.
func (d *doc) styleUsage() map[string]int {
	counts := map[string]int{}
	def := d.defaultStyle("paragraph")
	for _, p := range d.paragraphs() {
		id := ""
		if pPr := p.Node.child("w:pPr"); pPr != nil {
			if ps := pPr.child("w:pStyle"); ps != nil {
				id, _ = ps.attr("w:val")
			}
		}
		if id == "" {
			if def != nil {
				counts[def.ID]++
			}
			continue
		}
		counts[id]++
	}
	for _, p := range d.paragraphs() {
		for _, r := range p.Runs {
			_ = r
		}
	}
	for _, root := range d.trees {
		walk(root[0], func(x *node) bool {
			if x.isElement("w:rStyle") {
				if v, ok := x.attr("w:val"); ok {
					counts[v]++
				}
			}
			return true
		})
	}
	return counts
}

// props is a resolved set of character properties.
type props struct {
	Bold   bool
	Italic bool
	Size   int
	Color  string
	Font   string
	source map[string]string
	seen   map[string]bool
}

func newProps() *props {
	return &props{source: map[string]string{}, seen: map[string]bool{}}
}

// apply reads a w:rPr and remembers which style set each property.
func (p *props) apply(rPr *node, source string) {
	if rPr == nil {
		return
	}
	take := func(key string) {
		p.seen[key] = true
		p.source[key] = source
	}
	if b := rPr.child("w:b"); b != nil {
		p.Bold = toggleOn(b)
		take("bold")
	}
	if i := rPr.child("w:i"); i != nil {
		p.Italic = toggleOn(i)
		take("italic")
	}
	if sz := rPr.child("w:sz"); sz != nil {
		if v, ok := sz.attr("w:val"); ok {
			if n, err := strconv.Atoi(v); err == nil {
				p.Size = n / 2
				take("size")
			}
		}
	}
	if c := rPr.child("w:color"); c != nil {
		if v, ok := c.attr("w:val"); ok {
			p.Color = strings.ToUpper(v)
			take("color")
		}
	}
	if f := rPr.child("w:rFonts"); f != nil {
		for _, key := range []string{"w:ascii", "w:hAnsi", "w:cs"} {
			if v, ok := f.attr(key); ok && v != "" {
				p.Font = v
				take("font")
				break
			}
		}
	}
}

// effectiveStyle resolves the formatting a paragraph gets from its style chain,
// starting at the document defaults.
func (d *doc) effectiveStyle(st *styleInfo) *props {
	p := newProps()
	if root := d.stylesRoot(); root != nil {
		if dd := root.child("w:docDefaults"); dd != nil {
			if rd := dd.child("w:rPrDefault"); rd != nil {
				p.apply(rd.child("w:rPr"), "document default")
			}
		}
	}
	// walk the basedOn chain from the root down, so the closest style wins
	var chain []*styleInfo
	seen := map[string]bool{}
	for cur := st; cur != nil && !seen[strings.ToLower(cur.ID)]; {
		seen[strings.ToLower(cur.ID)] = true
		chain = append(chain, cur)
		if cur.BasedOn == "" {
			break
		}
		cur = d.styleByID(cur.BasedOn)
	}
	for _, c := range slices.Backward(chain) {
		p.apply(c.Node.child("w:rPr"), c.ID)
	}
	return p
}

// ensureRPr returns the w:rPr of a style, creating it in schema order.
func ensureRPr(st *node) *node {
	if rPr := st.child("w:rPr"); rPr != nil {
		return rPr
	}
	return putOrdered(st, "w:rPr", "<w:rPr>", styleOrder)
}

func ensurePPr(st *node) *node {
	if pPr := st.child("w:pPr"); pPr != nil {
		return pPr
	}
	return putOrdered(st, "w:pPr", "<w:pPr>", styleOrder)
}

// setStyleProps writes the named properties into a style's run properties.
func setStyleProps(st *node, bold, nobold, italic, noitalic *bool, color, font *string, size *int) {
	rPr := ensureRPr(st)
	if bold != nil && *bold {
		putOrdered(rPr, "w:b", "<w:b/>", rPrOrder)
	}
	if nobold != nil && *nobold {
		dropChild(rPr, "w:b")
		dropChild(rPr, "w:bCs")
	}
	if italic != nil && *italic {
		putOrdered(rPr, "w:i", "<w:i/>", rPrOrder)
	}
	if noitalic != nil && *noitalic {
		dropChild(rPr, "w:i")
		dropChild(rPr, "w:iCs")
	}
	if color != nil && *color != "" {
		c := strings.TrimPrefix(*color, "#")
		putOrdered(rPr, "w:color", `<w:color w:val="`+c+`"/>`, rPrOrder)
	}
	if size != nil && *size != 0 {
		putOrdered(rPr, "w:sz", `<w:sz w:val="`+strconv.Itoa(*size*2)+`"/>`, rPrOrder)
		putOrdered(rPr, "w:szCs", `<w:szCs w:val="`+strconv.Itoa(*size*2)+`"/>`, rPrOrder)
	}
	if font != nil && *font != "" {
		f := escape(*font)
		putOrdered(rPr, "w:rFonts", `<w:rFonts w:ascii="`+f+`" w:hAnsi="`+f+`"/>`, rPrOrder)
	}
}
