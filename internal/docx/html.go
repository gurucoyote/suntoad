package docx

import (
	"io"
	"net/url"
	"strings"

	"github.com/go-webengine/engine/dom"

	"suntoad/internal/webfonts"
)

// FromHTML writes the .docx of an HTML document. This is the main path: a page
// of the browser is HTML, a Markdown file becomes HTML before it is laid out,
// so one walker serves both.
//
// The input is the page's own source, parsed with the engine's own parser, so
// the document that goes into the .docx is the one that was on screen and not
// a second reading with a different idea of the markup.
func FromHTML(w io.Writer, source []byte, baseURL string) error {
	return FromHTMLImages(w, source, baseURL, nil)
}

// FromHTMLImages writes the .docx and embeds the page's pictures, loading each
// one through load. A picture that cannot be loaded or decoded leaves its
// description in the text, so nothing goes silently missing.
func FromHTMLImages(w io.Writer, source []byte, baseURL string, load ImageLoader) error {
	return FromHTMLFonts(w, source, baseURL, load, nil)
}

// FromHTMLFonts writes the .docx with the given fonts; an empty list means the
// bundled set. The caller decides, because fetching a page's own family costs a
// network round trip and may fail.
func FromHTMLFonts(w io.Writer, source []byte, baseURL string, load ImageLoader, fonts []webfonts.Family) error {
	d := New()
	d.EmbedFonts(fonts...)
	d.load = load
	if err := d.HTML(source, baseURL); err != nil {
		return err
	}
	return d.Save(w)
}

// HTML fills the document from HTML source.
func (d *Doc) HTML(source []byte, baseURL string) error {
	root, err := dom.Parse(string(source))
	if err != nil {
		return err
	}
	h := &htmlWriter{doc: d, base: baseURL}
	h.blocks(root)
	return nil
}

// htmlWriter walks a DOM tree and writes into a Doc.
type htmlWriter struct {
	doc  *Doc
	base string
	// listDepth tracks how deep the current list is nested; numID is the
	// numbering instance of every list on that level, so a new list starts at
	// one again instead of continuing the last one.
	listDepth int
	numIDs    []int
	// space says a space is owed before the next word, start says nothing has
	// been written in this paragraph yet. Together they keep the source's
	// newlines and indentation out of the document without gluing two words.
	space bool
	start bool
}

// skipped elements contain nothing a reader wants in a document.
var skipped = map[string]bool{
	"head": true, "script": true, "style": true, "noscript": true,
	"template": true, "svg": true, "iframe": true, "object": true,
	"select": true, "textarea": true, "canvas": true, "audio": true,
	"video": true, "map": true, "meta": true, "link": true,
}

// blockTags are the elements that start a new paragraph in Word. Everything
// else with only inline children is one paragraph of its own.
var blockTags = map[string]bool{
	"p": true, "div": true, "section": true, "article": true, "header": true,
	"footer": true, "main": true, "nav": true, "aside": true, "figure": true,
	"figcaption": true, "form": true, "fieldset": true, "details": true,
	"summary": true, "dl": true, "dd": true, "dt": true, "address": true,
	"center": true, "body": true, "html": true, "blockquote": true, "pre": true,
	"table": true, "ul": true, "ol": true, "li": true, "hr": true, "br": true,
	"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
}

// blocks writes the block children of a node.
func (h *htmlWriter) blocks(n *dom.Node) {
	for _, c := range n.Children {
		h.block(c)
	}
}

func (h *htmlWriter) block(n *dom.Node) {
	if n.Type == dom.Text {
		// Text hanging directly in a block container still belongs in the
		// document; it becomes a paragraph.
		if strings.TrimSpace(n.Text) != "" {
			h.para("", func() { h.run(n.Text, RunProps{}) })
		}
		return
	}
	if n.Type != dom.Element || skipped[n.Tag] {
		return
	}
	switch n.Tag {
	case "h1", "h2", "h3", "h4", "h5", "h6":
		level := int(n.Tag[1] - '0')
		h.heading(level, func() { h.inline(n) })
	case "p":
		h.para("", func() { h.inline(n) })
	case "pre":
		h.code(n)
	case "ul", "ol":
		h.list(n, n.Tag == "ol")
	case "table":
		h.table(n)
	case "hr":
		h.doc.Rule()
	case "img":
		h.picture(n, true)
	case "br":
		// A break between blocks has no meaning.
	default:
		if h.hasBlocks(n) {
			h.blocks(n)
			return
		}
		if h.hasText(n) {
			h.para("", func() { h.inline(n) })
		}
	}
}

// hasBlocks reports whether a node contains block-level children.
func (h *htmlWriter) hasBlocks(n *dom.Node) bool {
	for _, c := range n.Children {
		if c.Type == dom.Element && blockTags[c.Tag] {
			return true
		}
	}
	return false
}

// hasText reports whether anything readable hangs under a node.
func (h *htmlWriter) hasText(n *dom.Node) bool {
	if n.Type == dom.Text {
		return strings.TrimSpace(n.Text) != ""
	}
	if n.Type == dom.Element && skipped[n.Tag] {
		return false
	}
	if n.Type == dom.Element && n.Tag == "img" {
		return n.Attr["alt"] != ""
	}
	for _, c := range n.Children {
		if h.hasText(c) {
			return true
		}
	}
	return false
}

// list writes a list, its items on the level they belong to.
func (h *htmlWriter) list(n *dom.Node, ordered bool) {
	numID := 2 // the one bullet list; bullets have no counter to continue
	if ordered {
		numID = h.doc.NumberedList()
	}
	level := h.listDepth
	h.listDepth++
	for _, item := range n.Children {
		if item.Type != dom.Element || item.Tag != "li" {
			continue
		}
		first := true
		for _, c := range item.Children {
			if c.Type == dom.Element && (c.Tag == "ul" || c.Tag == "ol") {
				h.list(c, c.Tag == "ol")
				continue
			}
			if c.Type == dom.Element && blockTags[c.Tag] && c.Tag != "li" {
				// A paragraph inside an item: the item's own line, so the
				// number stays in front of the text.
				h.item(numID, level, func() { h.inline(c) })
				first = false
				continue
			}
			h.item(numID, level, func() { h.runNode(c) })
			first = false
		}
		if first {
			// An item without content: keep it, or the numbering of the
			// following items shifts.
			h.item(numID, level, func() {})
		}
	}
	h.listDepth--
}

// code writes a pre block: one paragraph per line, in the Code style.
func (h *htmlWriter) code(n *dom.Node) {
	text := h.plainText(n)
	text = strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(text, "\n")
	for len(lines) > 1 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	for len(lines) > 1 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	for _, line := range lines {
		h.doc.CodeLine(line)
	}
}

// plainText is the text of a subtree, whitespace left as it is: a code block
// keeps its indentation, which is why it does not go through inline.
func (h *htmlWriter) plainText(n *dom.Node) string {
	var b strings.Builder
	var walk func(*dom.Node)
	walk = func(c *dom.Node) {
		switch {
		case c.Type == dom.Text:
			b.WriteString(c.Text)
		case c.Type == dom.Element && c.Tag == "br":
			b.WriteString("\n")
		case c.Type == dom.Element && skipped[c.Tag]:
		default:
			for _, k := range c.Children {
				walk(k)
			}
		}
	}
	walk(n)
	return b.String()
}

// table writes a table as a Word table. The first row is the header, and a
// table cell holds paragraphs, not runs.
func (h *htmlWriter) table(n *dom.Node) {
	var rows []*dom.Node
	var collect func(*dom.Node)
	collect = func(c *dom.Node) {
		if c.Type != dom.Element {
			return
		}
		switch c.Tag {
		case "tr":
			rows = append(rows, c)
		case "thead", "tbody", "tfoot", "table":
			for _, k := range c.Children {
				collect(k)
			}
		}
	}
	collect(n)
	if len(rows) == 0 {
		return
	}
	cols := 0
	for _, r := range rows {
		if c := h.cells(r); c > cols {
			cols = c
		}
	}
	out := &h.doc.body
	out.WriteString(`<w:tbl><w:tblPr><w:tblStyle w:val="TableGrid"/><w:tblW w:w="0" w:type="auto"/>` +
		`<w:tblBorders><w:top w:val="single" w:sz="4" w:space="0" w:color="auto"/>` +
		`<w:left w:val="single" w:sz="4" w:space="0" w:color="auto"/>` +
		`<w:bottom w:val="single" w:sz="4" w:space="0" w:color="auto"/>` +
		`<w:right w:val="single" w:sz="4" w:space="0" w:color="auto"/>` +
		`<w:insideH w:val="single" w:sz="4" w:space="0" w:color="auto"/>` +
		`<w:insideV w:val="single" w:sz="4" w:space="0" w:color="auto"/></w:tblBorders></w:tblPr><w:tblGrid>`)
	for i := 0; i < cols; i++ {
		out.WriteString(`<w:gridCol/>`)
	}
	out.WriteString(`</w:tblGrid>`)
	for ri, r := range rows {
		out.WriteString("<w:tr>")
		if ri == 0 {
			out.WriteString("<w:trPr><w:tblHeader/></w:trPr>")
		}
		for _, c := range r.Children {
			if c.Type != dom.Element || (c.Tag != "td" && c.Tag != "th") {
				continue
			}
			out.WriteString("<w:tc><w:tcPr/>")
			style := ""
			if ri == 0 || c.Tag == "th" {
				style = "TableHeader"
			}
			h.para(style, func() { h.inline(c) })
			out.WriteString("</w:tc>")
		}
		out.WriteString("</w:tr>")
	}
	out.WriteString("</w:tbl>")
	h.doc.Blank()
}

// cells counts the cells of a row.
func (h *htmlWriter) cells(row *dom.Node) int {
	n := 0
	for _, c := range row.Children {
		if c.Type == dom.Element && (c.Tag == "td" || c.Tag == "th") {
			n++
		}
	}
	return n
}

// inline writes the runs of a block: text with bold, italic and monospace, and
// a link as a clickable hyperlink.
func (h *htmlWriter) inline(n *dom.Node) {
	for _, c := range n.Children {
		h.runNode(c)
	}
}

// runNode writes one child of an inline context.
func (h *htmlWriter) runNode(n *dom.Node) {
	if n.Type == dom.Text {
		h.run(n.Text, RunProps{})
		return
	}
	if n.Type != dom.Element || skipped[n.Tag] {
		return
	}
	switch n.Tag {
	case "strong", "b":
		h.prop(n, RunProps{Bold: true})
	case "em", "i":
		h.prop(n, RunProps{Italic: true})
	case "del", "s", "strike":
		h.prop(n, RunProps{Strike: true})
	case "code", "kbd", "samp", "tt":
		h.prop(n, RunProps{Code: true})
	case "a":
		// The address goes into the relationship, the text stays visible: this
		// is what makes the link clickable in Word.
		h.flushSpace()
		h.doc.Link(h.href(n.Attr["href"]), func() { h.inline(n) })
	case "img":
		h.picture(n, false)
	case "br":
		h.doc.Break()
		h.space, h.start = false, true
	default:
		if blockTags[n.Tag] {
			// A block inside an inline context (a list in a paragraph): start
			// a new paragraph so its text is not glued to the previous one.
			h.doc.Break()
			h.inline(n)
			return
		}
		h.inline(n)
	}
}

// picture embeds an image, or writes its description when the bytes are out of
// reach: an .docx with a hole where a photo was is worse than one that says
// what stood there.
func (h *htmlWriter) picture(n *dom.Node, block bool) {
	alt := strings.TrimSpace(n.Attr["alt"])
	if block {
		drew := false
		h.para("", func() { drew = h.draw(n) })
		if !drew && alt != "" {
			h.para("", func() { h.doc.Run("["+alt+"]", RunProps{}) })
		}
		return
	}
	if h.draw(n) {
		h.start, h.space = false, false
		return
	}
	if alt != "" {
		h.run("["+alt+"]", RunProps{})
	}
}

// draw writes the image as a run inside the paragraph that is open.
func (h *htmlWriter) draw(n *dom.Node) bool {
	src := strings.TrimSpace(n.Attr["src"])
	if h.doc.load == nil || src == "" {
		return false
	}
	data, err := h.doc.load(h.href(src))
	if err != nil {
		return false
	}
	return h.doc.Drawing(data, strings.TrimSpace(n.Attr["alt"]))
}

// prop writes the children of a node with extra run properties.
func (h *htmlWriter) prop(n *dom.Node, p RunProps) {
	h.flushSpace()
	for _, c := range n.Children {
		if c.Type == dom.Text {
			h.run(c.Text, p)
			continue
		}
		if c.Type != dom.Element || skipped[c.Tag] {
			continue
		}
		inner := p
		switch c.Tag {
		case "strong", "b":
			inner.Bold = true
		case "em", "i":
			inner.Italic = true
		case "code", "kbd", "samp", "tt":
			inner.Code = true
		case "a":
			h.doc.Link(h.href(c.Attr["href"]), func() { h.prop(c, p) })
			continue
		case "br":
			h.doc.Break()
			continue
		}
		h.prop(c, inner)
	}
}

// begin starts a paragraph for the whitespace bookkeeping: no space is owed at
// its beginning, and nothing is written yet.
func (h *htmlWriter) begin() { h.space, h.start = false, true }

// para, heading, item and quote start a paragraph of their kind.
func (h *htmlWriter) para(style string, fn func()) { h.begin(); h.doc.Paragraph(style, fn) }
func (h *htmlWriter) heading(level int, fn func()) { h.begin(); h.doc.Heading(level, fn) }
func (h *htmlWriter) item(numID, level int, fn func()) {
	h.begin()
	h.doc.ListItem(numID, level, fn)
}

// run writes text with the page's whitespace folded to one space: the source is
// full of newlines and indentation, and a Word paragraph should not be. A space
// at the end of a text node is not written but owed, so the next word still
// arrives separated and a paragraph does not end with one.
func (h *htmlWriter) run(s string, p RunProps) {
	// The edges have to be read before folding: fold drops a leading space,
	// because it has no word in front of it yet.
	leading := startsWithSpace(s)
	trailing := endsWithSpace(s)
	s = fold(s)
	if s == "" {
		h.space = h.space || leading
		return
	}
	s = strings.TrimSpace(s)
	if s == "" {
		h.space = h.space || leading
		return
	}
	if (leading || h.space) && !h.start {
		s = " " + s
	}
	h.doc.Run(s, p)
	h.start = false
	h.space = trailing
}

// startsWithSpace and endsWithSpace tell whether a text node begins or ends
// with whitespace, which is where the source puts its line breaks.
func startsWithSpace(s string) bool {
	return s != "" && (s[0] == ' ' || s[0] == '\t' || s[0] == '\n' || s[0] == '\r' || s[0] == '\f')
}

func endsWithSpace(s string) bool {
	if s == "" {
		return false
	}
	c := s[len(s)-1]
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f'
}

// flushSpace writes an owed space before a change of run style, so the space
// does not end up inside the code span or the link text.
func (h *htmlWriter) flushSpace() {
	if h.space && !h.start {
		h.doc.Run(" ", RunProps{})
		h.space = false
	}
}

// fold turns every run of whitespace into a single space.
func fold(s string) string {
	var b strings.Builder
	space := false
	for _, r := range s {
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\f' {
			space = true
			continue
		}
		if space && b.Len() > 0 {
			b.WriteByte(' ')
		}
		space = false
		b.WriteRune(r)
	}
	if space && b.Len() > 0 {
		b.WriteByte(' ')
	}
	return b.String()
}

// href makes an address absolute against the page it came from. A fragment or
// an empty href stays as it is; the writer turns those into plain text.
func (h *htmlWriter) href(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.HasPrefix(raw, "#") {
		return raw
	}
	base, err := url.Parse(h.base)
	if err != nil || h.base == "" {
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	if u.IsAbs() {
		return raw
	}
	return base.ResolveReference(u).String()
}
