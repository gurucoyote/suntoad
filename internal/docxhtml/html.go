package docxhtml

// Reading a document as HTML.
//
// A .docx knows more about its own structure than a text conversion keeps:
// which paragraph is a heading and on what level, which run is bold or italic,
// which paragraph belongs to a list and which label it carries, where a picture
// stands. Markdown can say part of that; HTML can say all of it, and a browser
// shows it.

import (
	"strconv"
	"strings"
)

// htmlPage renders the whole document as one HTML page.
func (d *doc) htmlPage() string {
	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html lang=\"de\">\n<head>\n<meta charset=\"UTF-8\"/>\n")
	if t := d.htmlTitle(); t != "" {
		b.WriteString("<title>" + htmlEsc(t) + "</title>\n")
	}
	b.WriteString("</head>\n<body>\n")
	d.htmlBlocks(&b)
	b.WriteString("</body>\n</html>\n")
	return b.String()
}

// htmlTitle is the text of the first heading, or else the title in the package.
func (d *doc) htmlTitle() string {
	if core := d.coreTitle(); core != "" {
		return core
	}
	for _, p := range d.paragraphs() {
		if headingLevel(p.Name) > 0 && strings.TrimSpace(p.Text) != "" {
			return strings.TrimSpace(p.Text)
		}
	}
	return ""
}

// coreTitle reads dc:title out of docProps/core.xml, if the package has one.
func (d *doc) coreTitle() string {
	raw, err := d.partBytes("docProps/core.xml")
	if err != nil {
		return ""
	}
	s := string(raw)
	start := strings.Index(s, "<dc:title>")
	if start < 0 {
		return ""
	}
	start += len("<dc:title>")
	end := strings.Index(s[start:], "</dc:title>")
	if end < 0 {
		return ""
	}
	return strings.TrimSpace(s[start : start+end])
}

// htmlBlocks walks the body in document order: paragraphs, tables, and the list
// runs between them.
func (d *doc) htmlBlocks(b *strings.Builder) {
	labels := d.labels()
	index := 0
	var stack []string // open lists, outer first: "ul" or "ol"
	closeTo := func(n int) {
		for len(stack) > n {
			b.WriteString("</li></" + stack[len(stack)-1] + ">\n")
			stack = stack[:len(stack)-1]
		}
	}
	for _, c := range d.body.children {
		switch {
		case c.isElement("w:p"):
			p := d.para(c, index)
			index++
			tag, depth := "", 0
			if _, ilvl, ok := paraNumbering(p); ok {
				tag = listTagFor(labels[p.Index])
				depth = ilvl
			}
			if tag == "" {
				closeTo(0)
				d.htmlParagraph(b, p)
				continue
			}
			// A deeper item opens a list inside the current item; a shallower
			// one closes back down to its level.
			if depth >= len(stack) {
				for len(stack) < depth {
					b.WriteString("<" + stack[len(stack)-1] + ">\n")
					stack = append(stack, stack[len(stack)-1])
				}
				// The parent item stays open: the list belongs inside it.
				b.WriteString("<" + tag + ">\n")
				stack = append(stack, tag)
			} else {
				closeTo(depth + 1)
				b.WriteString("</li>\n")
			}
			b.WriteString("<li>")
			d.htmlRuns(b, p.Runs)
		case c.isElement("w:tbl"):
			closeTo(0)
			d.htmlTable(b, c)
		}
	}
	closeTo(0)
}

// listTagFor decides between a bullet list and an ordered one from the label
// Word renders: "1." and "1.2." count, a bullet glyph does not.
func listTagFor(label string) string {
	trimmed := strings.TrimSpace(label)
	if trimmed == "" {
		// A list paragraph whose label cannot be computed is still an item.
		return "ul"
	}
	if strings.ContainsAny(trimmed, "0123456789") {
		last := trimmed[len(trimmed)-1]
		if last == '.' || last == ')' {
			return "ol"
		}
	}
	return "ul"
}

// htmlParagraph writes one paragraph, a heading as a heading.
func (d *doc) htmlParagraph(b *strings.Builder, p *para) {
	// An empty paragraph is spacing, not content; a paragraph that only holds a
	// picture is content and must stay.
	if strings.TrimSpace(p.Text) == "" && !strings.Contains(p.Text, "[image]") {
		return
	}
	if level := headingLevel(p.Name); level > 0 {
		tag := "h" + strconv.Itoa(level)
		b.WriteString("<" + tag + ">")
		d.htmlRuns(b, p.Runs)
		b.WriteString("</" + tag + ">\n")
		return
	}
	if p.Name == "Quote" || p.Name == "Intense Quote" {
		b.WriteString("<blockquote><p>")
		d.htmlRuns(b, p.Runs)
		b.WriteString("</p></blockquote>\n")
		return
	}
	b.WriteString("<p>")
	d.htmlRuns(b, p.Runs)
	b.WriteString("</p>\n")
}

// htmlRuns writes the runs of a paragraph, their formatting as markup.
func (d *doc) htmlRuns(b *strings.Builder, runs []run) {
	for _, r := range runs {
		text := r.Text
		if text == "" {
			continue
		}
		// A picture has no text of its own in the model; the run says "[image]".
		if before, after, found := strings.Cut(text, "[image]"); found {
			if before != "" {
				b.WriteString(htmlTextWithBreaks(before))
			}
			b.WriteString(`<img alt="Bild"/>`)
			if strings.TrimSpace(after) != "" {
				b.WriteString(htmlTextWithBreaks(after))
			}
			continue
		}
		open, close := "", ""
		if isCodeRun(r) {
			open, close = "<code>"+open, close+"</code>"
		}
		if r.Bold {
			open, close = "<strong>"+open, close+"</strong>"
		}
		if r.Italic {
			open, close = "<em>"+open, close+"</em>"
		}
		if r.Under {
			open, close = "<u>"+open, close+"</u>"
		}
		b.WriteString(open + htmlTextWithBreaks(text) + close)
	}
}

// isCodeRun says whether a run is code: a character style that says so, or a
// monospace font. A writer may set one, the other, or both.
func isCodeRun(r run) bool {
	if s := strings.ToLower(r.Style); s != "" {
		for _, name := range []string{"code", "verbatim", "mono", "source", "pre"} {
			if strings.Contains(s, name) {
				return true
			}
		}
	}
	return isMonoFont(r.Font)
}

// isMonoFont names the fonts that mean "this is code".
func isMonoFont(font string) bool {
	f := strings.ToLower(font)
	for _, name := range []string{"courier", "consolas", "menlo", "mono", "inconsolata", "fira code"} {
		if strings.Contains(f, name) {
			return true
		}
	}
	return false
}

// htmlTable writes a table; the first row of a table with more than one row is
// its head, the way Word's own table styles show it.
func (d *doc) htmlTable(b *strings.Builder, tbl *node) {
	var rows []*node
	for _, c := range tbl.children {
		if c.isElement("w:tr") {
			rows = append(rows, c)
		}
	}
	if len(rows) == 0 {
		return
	}
	b.WriteString("<table>\n")
	for i, r := range rows {
		if i == 0 && len(rows) > 1 {
			b.WriteString("<thead>\n")
		}
		if i == 1 {
			b.WriteString("<tbody>\n")
		}
		b.WriteString("<tr>")
		tag := "td"
		if i == 0 && len(rows) > 1 {
			tag = "th"
		}
		for _, c := range r.children {
			if !c.isElement("w:tc") {
				continue
			}
			b.WriteString("<" + tag + ">")
			for j, cp := range d.cellParagraphs(c) {
				if j > 0 {
					b.WriteString("<br/>")
				}
				d.htmlRuns(b, cp.Runs)
			}
			b.WriteString("</" + tag + ">")
		}
		b.WriteString("</tr>\n")
		if i == 0 && len(rows) > 1 {
			b.WriteString("</thead>\n")
		}
	}
	if len(rows) > 1 {
		b.WriteString("</tbody>\n")
	}
	b.WriteString("</table>\n")
}

// htmlTextWithBreaks keeps a line break and a tab inside a run.
func htmlTextWithBreaks(s string) string {
	s = htmlEsc(s)
	s = strings.ReplaceAll(s, "\n", "<br/>")
	s = strings.ReplaceAll(s, "\t", "&#9;")
	return s
}

// htmlEsc makes text and attribute content safe.
func htmlEsc(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}

const htmlUsage = `usage: notker html FILE [--out FILE.html]

Prints the document as one HTML page, or writes it with --out.

What the document knows about itself is used: a heading becomes h1 to h6, a run
keeps bold, italic, underline and its monospace font (as code), a list paragraph
becomes a list item in a bulleted or numbered list depending on the label Word
renders, a table becomes a table with its first row as the head row, and a
picture stands as an image with the description "Bild".

Limits, plainly: pictures are not written as data, so the page names them without
bytes; a hyperlink keeps its text but not its target (the target lives in the
package's relationships); colours, sizes and text boxes are not part of the page.
HTML is for structure and for reading, not for reproducing the layout.
`

// runHTML is the command line of "notker html".
