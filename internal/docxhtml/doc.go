package docxhtml

// The document model: opening a package, walking the body, and the addresses
// used to point at one paragraph, one cell or one section.

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"strconv"
	"strings"
)

type doc struct {
	path     string
	zr       *zip.ReadCloser
	files    []*zip.File
	trees    map[string][]*node // parsed parts
	raw      map[string][]byte  // original bytes per part
	body     *node
	styles   []*node
	number   []*node
	settings []*node
	extra    map[string][]byte // new binary parts (pictures) keyed by part name
}

// addedMedia records bytes for a part that did not exist before.
func (d *doc) addedMedia(name string, data []byte) {
	if d.extra == nil {
		d.extra = map[string][]byte{}
	}
	d.extra[name] = data
}

// openDoc reads a document from a file.
func openDoc(path string) (*doc, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	d := &doc{path: path, zr: zr, files: zr.File}
	if err := d.readParts(); err != nil {
		zr.Close()
		return nil, err
	}
	return d, nil
}

// openBytes reads a document from the bytes a page brought: a browser has the
// answer, not a file, and a document read from a download is the same document.
func openBytes(data []byte) (*doc, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	d := &doc{files: zr.File}
	if err := d.readParts(); err != nil {
		return nil, err
	}
	return d, nil
}

// readParts parses the parts a document needs. A missing document.xml means the
// container is not a Word document; a missing style part is simply no style.
func (d *doc) readParts() error {
	d.trees = map[string][]*node{}
	d.raw = map[string][]byte{}
	for _, name := range []string{"word/document.xml", "word/styles.xml", "word/numbering.xml",
		"word/settings.xml", "word/comments.xml", "word/footnotes.xml", "word/endnotes.xml",
		"word/_rels/document.xml.rels", "[Content_Types].xml"} {
		b, err := d.partBytes(name)
		if err != nil {
			if name == "word/document.xml" {
				return fmt.Errorf("not a Word document: %v", err)
			}
			continue
		}
		t, err := scan(b)
		if err != nil {
			return fmt.Errorf("%s: %v", name, err)
		}
		d.trees[name] = t
		d.raw[name] = b
	}
	d.body = findBody(d.trees["word/document.xml"])
	if d.body == nil {
		return fmt.Errorf("document.xml has no body")
	}
	d.styles = d.trees["word/styles.xml"]
	d.number = d.trees["word/numbering.xml"]
	d.settings = d.trees["word/settings.xml"]
	return nil
}

func findBody(roots []*node) *node {
	for _, r := range roots {
		if r.isElement("w:document") {
			if b := r.child("w:body"); b != nil {
				return b
			}
		}
		if r.isElement("w:body") {
			return r
		}
	}
	return nil
}

func (d *doc) partBytes(name string) ([]byte, error) {
	for _, f := range d.files {
		if f.Name == name {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			return io.ReadAll(rc)
		}
	}
	return nil, fmt.Errorf("part %s not found", name)
}

// para is one paragraph of the body.
type para struct {
	Index int
	Node  *node
	Style string // style id as written in the file
	Name  string // style name from styles.xml
	Text  string
	Runs  []run
}

type run struct {
	Text   string
	Style  string // character style id, e.g. "CodeChar"
	Bold   bool
	Italic bool
	Under  bool
	Size   int    // points, 0 when unset
	Color  string // hex without the leading FF, empty when unset
	Font   string
}

type table struct {
	Index int
	Node  *node
	Rows  [][]string // cell text
	Grid  [][]*node  // cell nodes
}

// paragraphs returns the paragraphs that sit directly in the body, in order.
func (d *doc) paragraphs() []*para {
	var out []*para
	for _, c := range d.body.children {
		if c.isElement("w:p") {
			out = append(out, d.para(c, len(out)))
		}
	}
	return out
}

func (d *doc) para(n *node, index int) *para {
	p := &para{Index: index, Node: n}
	if pPr := n.child("w:pPr"); pPr != nil {
		if ps := pPr.child("w:pStyle"); ps != nil {
			if v, ok := ps.attr("w:val"); ok {
				p.Style = v
				p.Name = d.styleName(v)
			}
		}
	}
	var text strings.Builder
	for _, c := range n.children {
		if c.isElement("w:r") {
			r := d.run(c)
			p.Runs = append(p.Runs, r)
			text.WriteString(r.Text)
			continue
		}
		if c.isElement("w:ins") {
			for _, rc := range c.kids("w:r") {
				r := d.run(rc)
				p.Runs = append(p.Runs, r)
				text.WriteString(r.Text)
			}
			continue
		}
		if c.isElement("w:hyperlink") {
			for _, rc := range c.kids("w:r") {
				r := d.run(rc)
				p.Runs = append(p.Runs, r)
				text.WriteString(r.Text)
			}
		}
	}
	p.Text = text.String()
	return p
}

func (d *doc) run(n *node) run {
	r := run{}
	var b strings.Builder
	var rPr *node
	if c := n.child("w:rPr"); c != nil {
		rPr = c
	}
	if rPr != nil {
		if rs := rPr.child("w:rStyle"); rs != nil {
			if v, ok := rs.attr("w:val"); ok {
				r.Style = v
			}
		}
		r.Bold = toggleOn(rPr.child("w:b"))
		r.Italic = toggleOn(rPr.child("w:i"))
		if u := rPr.child("w:u"); u != nil {
			if v, ok := u.attr("w:val"); !ok || v != "none" {
				r.Under = true
			}
		}
		if sz := rPr.child("w:sz"); sz != nil {
			if v, ok := sz.attr("w:val"); ok {
				if n, err := strconv.Atoi(v); err == nil {
					r.Size = n / 2
				}
			}
		}
		if col := rPr.child("w:color"); col != nil {
			if v, ok := col.attr("w:val"); ok && v != "auto" {
				r.Color = strings.TrimPrefix(strings.ToUpper(v), "FF")
				if len(r.Color) > 6 {
					r.Color = r.Color[len(r.Color)-6:]
				}
			}
		}
		if f := rPr.child("w:rFonts"); f != nil {
			if v, ok := f.attr("w:ascii"); ok {
				r.Font = v
			}
		}
	}
	for _, c := range n.children {
		switch {
		case c.isElement("w:t"):
			b.WriteString(unescape(c.text()))
		case c.isElement("w:delText"):
			// deleted text is not part of what the reader sees
		case c.isElement("w:tab"):
			b.WriteString("\t")
		case c.isElement("w:br"), c.isElement("w:cr"):
			b.WriteString("\n")
		case c.isElement("w:drawing"), c.isElement("w:pict"):
			b.WriteString("[image]")
		case c.isElement("w:fldSimple"):
			b.WriteString(c.text())
		}
	}
	r.Text = b.String()
	return r
}

// toggleOn reads a Word boolean element: present means on unless w:val says 0.
func toggleOn(n *node) bool {
	if n == nil {
		return false
	}
	if v, ok := n.attr("w:val"); ok {
		return v != "0" && v != "false" && v != "off"
	}
	return true
}

func (d *doc) styleName(id string) string {
	for _, root := range d.styles {
		if !root.isElement("w:styles") {
			continue
		}
		for _, s := range root.kids("w:style") {
			if v, ok := s.attr("w:styleId"); !ok || v != id {
				continue
			}
			if n := s.child("w:name"); n != nil {
				if v, ok := n.attr("w:val"); ok {
					return v
				}
			}
		}
	}
	return ""
}

func (d *doc) tables() []*table {
	var out []*table
	for _, c := range d.body.children {
		if !c.isElement("w:tbl") {
			continue
		}
		t := &table{Index: len(out), Node: c}
		for _, tr := range c.kids("w:tr") {
			var rowText []string
			var rowNode []*node
			for _, tc := range tr.kids("w:tc") {
				rowText = append(rowText, d.cellText(tc))
				rowNode = append(rowNode, tc)
			}
			t.Rows = append(t.Rows, rowText)
			t.Grid = append(t.Grid, rowNode)
		}
		out = append(out, t)
	}
	return out
}

func (d *doc) cellText(tc *node) string {
	var parts []string
	for _, p := range tc.kids("w:p") {
		parts = append(parts, d.para(p, 0).Text)
	}
	return strings.Join(parts, "\n")
}

// section is one set of page properties and the paragraphs it applies to.
type section struct {
	Node  *node
	First int // first paragraph index
	Last  int // last paragraph index
}

// sections returns the section properties in document order, each with the
// paragraphs it covers. Word stores a section's properties in the last
// paragraph of that section; only the final one sits directly in the body.
func (d *doc) sections() []section {
	var out []section
	prevEnd := -1
	idx := 0
	for _, c := range d.body.children {
		if !c.isElement("w:p") {
			continue
		}
		if pPr := c.child("w:pPr"); pPr != nil {
			if s := pPr.child("w:sectPr"); s != nil {
				out = append(out, section{Node: s, First: prevEnd + 1, Last: idx})
				prevEnd = idx
			}
		}
		idx++
	}
	if s := d.body.child("w:sectPr"); s != nil {
		out = append(out, section{Node: s, First: prevEnd + 1, Last: idx - 1})
	}
	return out
}

// textBoxes returns the contents of every text box in document order.
func (d *doc) textBoxes() []*node {
	var out []*node
	for _, c := range d.body.children {
		walk(c, func(x *node) bool {
			if x.isElement("w:txbxContent") {
				out = append(out, x)
				return false
			}
			return true
		})
	}
	return out
}

// boxParagraphs returns the paragraphs inside one text box, in order.
func (d *doc) boxParagraphs(box *node) []*para {
	var out []*para
	for _, c := range box.children {
		if c.isElement("w:p") {
			out = append(out, d.para(c, len(out)))
		}
	}
	return out
}

// cellParagraphs returns the paragraphs inside one table cell.
func (d *doc) cellParagraphs(cell *node) []*para {
	var out []*para
	for _, c := range cell.children {
		if c.isElement("w:p") {
			out = append(out, d.para(c, len(out)))
		}
	}
	return out
}

// paragraphAt returns the paragraph an address points into and the range inside
// it, if the address names one.
func (d *doc) paragraphAt(a address) (*para, error) {
	switch a.Kind {
	case 'p':
		paras := d.paragraphs()
		if a.Index < 0 || a.Index >= len(paras) {
			return nil, fmt.Errorf("p%d is outside the document (p0..p%d)", a.Index, len(paras)-1)
		}
		return paras[a.Index], nil
	case 'x':
		boxes := d.textBoxes()
		if a.Box < 0 || a.Box >= len(boxes) {
			return nil, fmt.Errorf("tbx%d is outside the document (tbx0..tbx%d)", a.Box, len(boxes)-1)
		}
		bp := d.boxParagraphs(boxes[a.Box])
		if a.Para < 0 || a.Para >= len(bp) {
			return nil, fmt.Errorf("tbx%d:p%d is outside the box (%d paragraphs)", a.Box, a.Para, len(bp))
		}
		return bp[a.Para], nil
	case 't':
		tables := d.tables()
		if a.Index < 0 || a.Index >= len(tables) {
			return nil, fmt.Errorf("t%d is outside the document (t0..t%d)", a.Index, len(tables)-1)
		}
		tb := tables[a.Index]
		if a.Row < 0 || a.Row >= len(tb.Grid) || a.Col < 0 || a.Col >= len(tb.Grid[a.Row]) {
			return nil, fmt.Errorf("r%dc%d is outside t%d (%d rows)", a.Row, a.Col, a.Index, len(tb.Grid))
		}
		cell := tb.Grid[a.Row][a.Col]
		cps := d.cellParagraphs(cell)
		if a.CellP < 0 || a.CellP >= len(cps) {
			return nil, fmt.Errorf("cell r%dc%d holds %d paragraphs, %s is outside",
				a.Row, a.Col, len(cps), a)
		}
		return cps[a.CellP], nil
	}
	return nil, fmt.Errorf("address %s does not point into a paragraph", a)
}

// address points at a paragraph, a character range inside it, a table cell or a
// section. Numbering starts at 0, the same as docx-cli, so both can be compared.
type address struct {
	Kind  byte // 'p', 't', 's' or 'x' for a text box
	Index int
	From  int // character range inside a paragraph, -1 when unset
	To    int
	Row   int
	Col   int
	Box   int // text box number, for Kind 'x'
	Para  int // paragraph inside the box, for Kind 'x'
	CellP int // paragraph inside a table cell, for Kind 't'
}

func (a address) String() string {
	switch a.Kind {
	case 'p':
		if a.From >= 0 {
			return fmt.Sprintf("p%d:%d-%d", a.Index, a.From, a.To)
		}
		return fmt.Sprintf("p%d", a.Index)
	case 't':
		base := fmt.Sprintf("t%d:r%dc%d", a.Index, a.Row, a.Col)
		if a.CellP != 0 {
			base = fmt.Sprintf("%s@p%d", base, a.CellP)
		}
		if a.From >= 0 {
			return fmt.Sprintf("%s:%d-%d", base, a.From, a.To)
		}
		return base
	case 'T':
		return fmt.Sprintf("t%d", a.Index)
	case 'r':
		return fmt.Sprintf("t%d:r%d", a.Index, a.Row)
	case 'C':
		return fmt.Sprintf("t%d:c%d", a.Index, a.Col)
	case 's':
		return fmt.Sprintf("s%d", a.Index)
	case 'x':
		base := fmt.Sprintf("tbx%d:p%d", a.Box, a.Para)
		if a.From >= 0 {
			return fmt.Sprintf("%s:%d-%d", base, a.From, a.To)
		}
		return base
	}
	return "?"
}

func parseAddress(s string) (address, error) {
	a := address{From: -1, To: -1}
	if s == "" {
		return a, fmt.Errorf("empty address")
	}
	if strings.HasPrefix(s, "tbx") {
		rest := s[3:]
		colon := strings.IndexByte(rest, ':')
		if colon < 0 {
			return a, fmt.Errorf("want tbxN:pN in %q", s)
		}
		tail := rest[colon+1:]
		if !strings.HasPrefix(tail, "p") {
			return a, fmt.Errorf("want tbxN:pN in %q", s)
		}
		paraTxt := tail[1:]
		rngTxt := ""
		if i := strings.IndexByte(paraTxt, ':'); i >= 0 {
			paraTxt, rngTxt = paraTxt[:i], paraTxt[i+1:]
		}
		box, err1 := strconv.Atoi(rest[:colon])
		para, err2 := strconv.Atoi(paraTxt)
		if err1 != nil || err2 != nil {
			return a, fmt.Errorf("bad text box address %q", s)
		}
		a.Kind, a.Box, a.Para, a.Index = 'x', box, para, box
		if rngTxt != "" {
			rng := rngTxt
			dash := strings.IndexByte(rng, '-')
			if dash < 0 {
				return a, fmt.Errorf("want a range like 5-20 after the paragraph in %q", s)
			}
			from, err1 := strconv.Atoi(rng[:dash])
			to, err2 := strconv.Atoi(rng[dash+1:])
			if err1 != nil || err2 != nil || from < 0 || to < from {
				return a, fmt.Errorf("bad range in %q", s)
			}
			a.From, a.To = from, to
		}
		return a, nil
	}
	switch s[0] {
	case 'p':
		rest := s[1:]
		if i := strings.IndexByte(rest, ':'); i >= 0 {
			head, tail := rest[:i], rest[i+1:]
			n, err := strconv.Atoi(head)
			if err != nil {
				return a, fmt.Errorf("bad paragraph number in %q", s)
			}
			dash := strings.IndexByte(tail, '-')
			if dash < 0 {
				return a, fmt.Errorf("want a range like 5-20 in %q", s)
			}
			from, err1 := strconv.Atoi(tail[:dash])
			to, err2 := strconv.Atoi(tail[dash+1:])
			if err1 != nil || err2 != nil || from < 0 || to < from {
				return a, fmt.Errorf("bad range in %q", s)
			}
			a.Kind, a.Index, a.From, a.To = 'p', n, from, to
			return a, nil
		}
		n, err := strconv.Atoi(rest)
		if err != nil {
			return a, fmt.Errorf("bad paragraph number in %q", s)
		}
		a.Kind, a.Index = 'p', n
		return a, nil
	case 't':
		rest := s[1:]
		colon := strings.IndexByte(rest, ':')
		if colon < 0 {
			// the whole table: t0
			n, err := strconv.Atoi(rest)
			if err != nil || n < 0 {
				return a, fmt.Errorf("bad table number in %q", s)
			}
			a.Kind, a.Index = 'T', n
			return a, nil
		}
		n, err := strconv.Atoi(rest[:colon])
		if err != nil {
			return a, fmt.Errorf("bad table number in %q", s)
		}
		cell := rest[colon+1:]
		if strings.HasPrefix(cell, "c") {
			// a column address: t0:c2
			cn, err := strconv.Atoi(cell[1:])
			if err != nil || cn < 0 {
				return a, fmt.Errorf("want cN in %q", s)
			}
			a.Kind, a.Index, a.Col = 'C', n, cn
			return a, nil
		}
		if !strings.HasPrefix(cell, "r") {
			return a, fmt.Errorf("want rNcN in %q", s)
		}
		c := strings.IndexByte(cell, 'c')
		if c < 0 {
			// a row address: t0:r2
			rn, err := strconv.Atoi(cell[1:])
			if err != nil || rn < 0 {
				return a, fmt.Errorf("want rN or rNcN in %q", s)
			}
			a.Kind, a.Index, a.Row = 'r', n, rn
			return a, nil
		}
		colTxt := cell[c+1:]
		rngTxt := ""
		if i := strings.IndexByte(colTxt, ':'); i >= 0 {
			colTxt, rngTxt = colTxt[:i], colTxt[i+1:]
		}
		if i := strings.IndexByte(colTxt, '@'); i >= 0 {
			sel := colTxt[i+1:]
			colTxt = colTxt[:i]
			if !strings.HasPrefix(sel, "p") {
				return a, fmt.Errorf("want @pN after the cell in %q", s)
			}
			n, err := strconv.Atoi(sel[1:])
			if err != nil || n < 0 {
				return a, fmt.Errorf("bad paragraph number in %q", s)
			}
			a.CellP = n
		}
		row, err1 := strconv.Atoi(cell[1:c])
		col, err2 := strconv.Atoi(colTxt)
		if err1 != nil || err2 != nil {
			return a, fmt.Errorf("bad cell in %q", s)
		}
		a.Kind, a.Index, a.Row, a.Col = 't', n, row, col
		if rngTxt != "" {
			rng := rngTxt
			dash := strings.IndexByte(rng, '-')
			if dash < 0 {
				return a, fmt.Errorf("want a range like 5-20 after the cell in %q", s)
			}
			from, err1 := strconv.Atoi(rng[:dash])
			to, err2 := strconv.Atoi(rng[dash+1:])
			if err1 != nil || err2 != nil || from < 0 || to < from {
				return a, fmt.Errorf("bad range in %q", s)
			}
			a.From, a.To = from, to
		}
		return a, nil
	case 's':
		n, err := strconv.Atoi(s[1:])
		if err != nil {
			return a, fmt.Errorf("bad section number in %q", s)
		}
		a.Kind, a.Index = 's', n
		return a, nil
	}
	return a, fmt.Errorf("unknown address %q", s)
}
