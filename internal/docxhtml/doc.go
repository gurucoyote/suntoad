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
	zr       *zip.ReadCloser
	files    []*zip.File
	trees    map[string][]*node // parsed parts
	raw      map[string][]byte  // original bytes per part
	body     *node
	styles   []*node
	number   []*node
	settings []*node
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
