package mailnotes

import (
	"fmt"
	stdhtml "html"
	"net/url"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/gurucoyote/suntoad/internal/doc"
	xhtml "golang.org/x/net/html"
)

// MaxNoteHTMLBytes is the upper bound for the generated note HTML. Larger
// documents are refused with a clear message instead of being silently cut.
const MaxNoteHTMLBytes = 1 << 20

// DocumentNote is a document converted into what a new Apple note carries.
// Tables and Images count what was adapted or flattened, so a caller can
// mention it before writing.
type DocumentNote struct {
	Title            string
	HTML             string
	Tables           int
	Images           int
	UsedTextFallback bool
}

// FromDocument converts a document state from st into note content. The HTML
// is walked as a DOM; only simple note HTML survives, tables become readable
// rows, images become their alternative text and address, and scripts, styles
// and form controls disappear while their visible text stays. text is the
// visible text st already has, used as the fallback when HTML is missing,
// broken or would lose text. filename is the fallback for a missing title.
func FromDocument(d doc.Document, text, filename string) (DocumentNote, error) {
	markup := string(d.HTML)
	root, parseErr := xhtml.Parse(strings.NewReader(markup))
	broken := parseErr != nil || looksTruncatedHTML(markup)
	if strings.TrimSpace(markup) == "" || broken {
		return documentFallback(d, text, root, filename)
	}
	body := findBody(root)
	if body == nil {
		return documentFallback(d, text, root, filename)
	}
	c := &documentConverter{base: d.Base}
	c.renderChildren(body)

	title, err := pickDocumentTitle(d.Title, root, filename)
	if err != nil {
		return DocumentNote{}, err
	}
	sourceText := c.nodeText(body)
	convertedText := c.plain.String()
	if strings.TrimSpace(convertedText) == "" || textWouldBeLost(sourceText, convertedText) {
		return documentFallbackWithTitle(d, text, sourceText, title)
	}
	fragment := c.out.String()
	full := noteHTMLWrapper(fragment)
	if len(full) > MaxNoteHTMLBytes {
		return DocumentNote{}, fmt.Errorf("mailnotes: document too large for a note: %d bytes exceeds limit %d", len(full), MaxNoteHTMLBytes)
	}
	return DocumentNote{
		Title:  title,
		HTML:   full,
		Tables: c.tables,
		Images: c.images,
	}, nil
}

func documentFallback(d doc.Document, text string, root *xhtml.Node, filename string) (DocumentNote, error) {
	title, err := pickDocumentTitle(d.Title, root, filename)
	if err != nil {
		return DocumentNote{}, err
	}
	sourceText := ""
	if root != nil {
		c := &documentConverter{base: d.Base}
		if body := findBody(root); body != nil {
			sourceText = c.nodeText(body)
		}
	}
	return documentFallbackWithTitle(d, text, sourceText, title)
}

func documentFallbackWithTitle(d doc.Document, text, sourceText, title string) (DocumentNote, error) {
	fallback := strings.TrimSpace(text)
	if fallback == "" {
		fallback = strings.TrimSpace(sourceText)
	}
	if fallback == "" {
		return DocumentNote{}, fmt.Errorf("mailnotes: document has no text to put into a note")
	}
	fragment := paragraphsFromText(fallback)
	full := noteHTMLWrapper(fragment)
	if len(full) > MaxNoteHTMLBytes {
		return DocumentNote{}, fmt.Errorf("mailnotes: document too large for a note: %d bytes exceeds limit %d", len(full), MaxNoteHTMLBytes)
	}
	return DocumentNote{
		Title:            title,
		HTML:             full,
		UsedTextFallback: true,
	}, nil
}

func pickDocumentTitle(docTitle string, root *xhtml.Node, filename string) (string, error) {
	title := foldSpace(docTitle)
	if title == "" && root != nil {
		title = firstHeading(root)
	}
	if title == "" {
		filename = strings.TrimSpace(filename)
		if filename != "" {
			title = foldSpace(filepath.Base(filename))
		}
	}
	if title == "" {
		return "", fmt.Errorf("mailnotes: document title is empty")
	}
	if err := validateTitle(title); err != nil {
		return "", err
	}
	return title, nil
}

func firstHeading(root *xhtml.Node) string {
	var found string
	var walk func(*xhtml.Node)
	walk = func(n *xhtml.Node) {
		if found != "" {
			return
		}
		if n.Type == xhtml.ElementNode {
			switch n.Data {
			case "script", "style", "head", "noscript", "template":
				return
			case "h1", "h2", "h3", "h4", "h5", "h6":
				text := plainNodeText(n)
				if text != "" {
					found = foldSpace(text)
					return
				}
			}
		}
		for c := n.FirstChild; c != nil && found == ""; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return found
}

func paragraphsFromText(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	var b strings.Builder
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		b.WriteString("<p>")
		b.WriteString(stdhtml.EscapeString(line))
		b.WriteString("</p>")
	}
	return b.String()
}

func noteHTMLWrapper(fragment string) string {
	return `<!DOCTYPE html><html><head><meta charset="utf-8"></head><body>` + fragment + `</body></html>`
}

func foldSpace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func findBody(root *xhtml.Node) *xhtml.Node {
	if root == nil {
		return nil
	}
	var body *xhtml.Node
	var walk func(*xhtml.Node)
	walk = func(n *xhtml.Node) {
		if body != nil {
			return
		}
		if n.Type == xhtml.ElementNode && n.Data == "body" {
			body = n
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return body
}

// looksTruncatedHTML catches the common broken case where the document ends
// inside a tag. x/net/html is forgiving and would otherwise hide the damage.
func looksTruncatedHTML(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] != '<' {
			continue
		}
		if i+1 >= len(s) {
			return true
		}
		next := s[i+1]
		if next == '/' || next == '!' || next == '?' || (next >= 'A' && next <= 'Z') || (next >= 'a' && next <= 'z') {
			if strings.IndexByte(s[i:], '>') < 0 {
				return true
			}
		}
	}
	return false
}

func textWouldBeLost(source, converted string) bool {
	want := map[string]int{}
	for _, w := range textWords(source) {
		want[w]++
	}
	for _, w := range textWords(converted) {
		if want[w] > 0 {
			want[w]--
		}
	}
	for _, n := range want {
		if n > 0 {
			return true
		}
	}
	return false
}

func textWords(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

type documentConverter struct {
	base   string
	out    strings.Builder
	plain  strings.Builder
	tables int
	images int
}

func (c *documentConverter) renderChildren(n *xhtml.Node) {
	for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
		c.render(ch)
	}
}

func (c *documentConverter) render(n *xhtml.Node) {
	switch n.Type {
	case xhtml.TextNode:
		c.writeText(n.Data)
	case xhtml.ElementNode:
		c.renderElement(n)
	}
}

func (c *documentConverter) renderElement(n *xhtml.Node) {
	name := strings.ToLower(n.Data)
	switch name {
	case "script", "style", "noscript", "template", "head", "meta", "link", "title":
		return
	case "input":
		return
	case "img":
		c.renderImage(n)
		return
	case "br":
		c.out.WriteString("<br>")
		c.plain.WriteByte(' ')
		return
	case "table":
		c.renderTable(n)
		return
	case "a":
		href := attrValue(n, "href")
		target, ok := resolveTarget(c.base, href)
		if !ok {
			c.renderChildren(n)
			return
		}
		c.out.WriteString(`<a href="` + stdhtml.EscapeString(target) + `">`)
		c.renderChildren(n)
		c.out.WriteString("</a>")
		return
	}
	switch name {
	case "p", "div", "h1", "h2", "h3", "b", "strong", "i", "em", "u",
		"ul", "ol", "li", "blockquote":
		if isBlockSeparator(name) {
			c.plain.WriteByte(' ')
		}
		c.out.WriteString("<" + name + ">")
		c.renderChildren(n)
		c.out.WriteString("</" + name + ">")
		if isBlockSeparator(name) {
			c.plain.WriteByte(' ')
		}
		return
	case "h4", "h5", "h6":
		c.plain.WriteByte(' ')
		c.out.WriteString("<h3>")
		c.renderChildren(n)
		c.out.WriteString("</h3>")
		c.plain.WriteByte(' ')
		return
	default:
		c.renderChildren(n)
	}
}

func (c *documentConverter) writeText(s string) {
	s = normalizeText(s)
	if s == "" {
		return
	}
	c.out.WriteString(stdhtml.EscapeString(s))
	c.plain.WriteString(s)
}

func normalizeText(s string) string {
	var b strings.Builder
	inSpace := false
	for _, r := range s {
		if unicode.IsSpace(r) {
			if !inSpace {
				b.WriteByte(' ')
				inSpace = true
			}
			continue
		}
		b.WriteRune(r)
		inSpace = false
	}
	if strings.TrimSpace(b.String()) == "" {
		return ""
	}
	return b.String()
}

func (c *documentConverter) renderImage(n *xhtml.Node) {
	c.images++
	desc := c.imageDescription(n)
	if desc == "" {
		return
	}
	c.out.WriteString(stdhtml.EscapeString(desc))
	c.plain.WriteByte(' ')
	c.plain.WriteString(desc)
	c.plain.WriteByte(' ')
}

func (c *documentConverter) imageDescription(n *xhtml.Node) string {
	alt := foldSpace(attrValue(n, "alt"))
	src, _ := resolveTarget(c.base, attrValue(n, "src"))
	switch {
	case alt != "" && src != "":
		return "[Bild: " + alt + "] (" + src + ")"
	case alt != "":
		return "[Bild: " + alt + "]"
	case src != "":
		return "[Bild: " + src + "]"
	default:
		return ""
	}
}

func (c *documentConverter) renderTable(table *xhtml.Node) {
	c.tables++
	c.images += countImages(table)
	caption, headings, rows := collectTable(table, c)
	if caption != "" {
		c.out.WriteString("<p>" + stdhtml.EscapeString(caption) + "</p>")
		c.plain.WriteString(caption)
		c.plain.WriteByte(' ')
	}
	for _, row := range rows {
		if allEmpty(row) {
			continue
		}
		var outRow, plainRow strings.Builder
		useHeadings := len(headings) == len(row) && !allEmpty(headings)
		for i, cell := range row {
			if i > 0 {
				if useHeadings {
					outRow.WriteString("<br>")
					plainRow.WriteByte(' ')
				} else {
					outRow.WriteString(" | ")
					plainRow.WriteString(" | ")
				}
			}
			part := cell
			if useHeadings && headings[i] != "" {
				part = headings[i] + ": " + cell
			}
			outRow.WriteString(stdhtml.EscapeString(part))
			plainRow.WriteString(part)
		}
		c.out.WriteString("<p>")
		c.out.WriteString(outRow.String())
		c.out.WriteString("</p>")
		c.plain.WriteString(plainRow.String())
		c.plain.WriteByte(' ')
	}
}

func allEmpty(cells []string) bool {
	for _, c := range cells {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

func countImages(n *xhtml.Node) int {
	count := 0
	var walk func(*xhtml.Node)
	walk = func(x *xhtml.Node) {
		if x.Type == xhtml.ElementNode {
			switch x.Data {
			case "script", "style", "head", "noscript", "template":
				return
			case "img":
				count++
				return
			}
		}
		for ch := x.FirstChild; ch != nil; ch = ch.NextSibling {
			walk(ch)
		}
	}
	walk(n)
	return count
}

func collectTable(table *xhtml.Node, c *documentConverter) (string, []string, [][]string) {
	var caption string
	var rows [][]string
	var headerRows [][]string
	var walk func(*xhtml.Node)
	walk = func(n *xhtml.Node) {
		for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
			if ch.Type != xhtml.ElementNode {
				continue
			}
			switch ch.Data {
			case "caption":
				if caption == "" {
					caption = c.nodeText(ch)
				}
			case "tr":
				var cells []string
				allHeader := true
				for cell := ch.FirstChild; cell != nil; cell = cell.NextSibling {
					if cell.Type != xhtml.ElementNode || (cell.Data != "td" && cell.Data != "th") {
						continue
					}
					cells = append(cells, c.nodeText(cell))
					if cell.Data != "th" {
						allHeader = false
					}
				}
				if len(cells) == 0 {
					continue
				}
				if len(rows) == 0 && len(headerRows) == 0 && allHeader {
					headerRows = append(headerRows, cells)
				} else {
					rows = append(rows, cells)
				}
			case "thead", "tbody", "tfoot":
				walk(ch)
			case "table":
				// Nested tables are part of a cell's text; do not turn them
				// into rows of the outer table.
			}
		}
	}
	walk(table)
	var headings []string
	if len(headerRows) == 1 {
		headings = headerRows[0]
	} else if len(headerRows) > 1 {
		// A multi-row header is not a reliable column name set; keep the rows
		// as ordinary content instead of guessing names.
		rows = append(headerRows, rows...)
	}
	return caption, headings, rows
}

func (c *documentConverter) nodeText(n *xhtml.Node) string {
	var b strings.Builder
	var walk func(*xhtml.Node)
	walk = func(x *xhtml.Node) {
		switch x.Type {
		case xhtml.TextNode:
			b.WriteString(x.Data)
		case xhtml.ElementNode:
			switch x.Data {
			case "script", "style", "head", "noscript", "template":
				return
			case "br":
				b.WriteByte(' ')
			case "img":
				if desc := c.imageDescription(x); desc != "" {
					b.WriteString(desc)
					b.WriteByte(' ')
				}
			default:
				if isBlockSeparator(x.Data) {
					// Block boundaries become a single space, so "a<b>b</b>"
					// stays one word while separate paragraphs do not merge.
					if b.Len() > 0 {
						b.WriteByte(' ')
					}
				}
				for ch := x.FirstChild; ch != nil; ch = ch.NextSibling {
					walk(ch)
				}
				if isBlockSeparator(x.Data) {
					b.WriteByte(' ')
				}
			}
		}
	}
	walk(n)
	return foldSpace(b.String())
}

func isBlockSeparator(name string) bool {
	switch name {
	case "p", "div", "h1", "h2", "h3", "h4", "h5", "h6", "li", "ul", "ol",
		"blockquote", "tr", "td", "th", "table", "thead", "tbody", "tfoot",
		"caption", "section", "article", "main", "header", "footer", "aside",
		"nav", "figure", "figcaption", "dl", "dt", "dd", "form", "fieldset":
		return true
	}
	return false
}

func plainNodeText(n *xhtml.Node) string {
	var b strings.Builder
	var walk func(*xhtml.Node)
	walk = func(x *xhtml.Node) {
		if x.Type == xhtml.TextNode {
			b.WriteString(x.Data)
		}
		if x.Type == xhtml.ElementNode {
			switch x.Data {
			case "script", "style", "head", "noscript", "template":
				return
			}
		}
		for ch := x.FirstChild; ch != nil; ch = ch.NextSibling {
			walk(ch)
		}
	}
	walk(n)
	return foldSpace(b.String())
}

func attrValue(n *xhtml.Node, key string) string {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, key) {
			return a.Val
		}
	}
	return ""
}

func resolveTarget(base, ref string) (string, bool) {
	ref = strings.TrimSpace(ref)
	if ref == "" || strings.ContainsAny(ref, "\r\n") {
		return "", false
	}
	u, err := url.Parse(ref)
	if err != nil {
		return "", false
	}
	if !u.IsAbs() && base != "" {
		if bu, err := url.Parse(base); err == nil {
			u = bu.ResolveReference(u)
		}
	}
	switch strings.ToLower(u.Scheme) {
	case "", "http", "https", "mailto", "tel":
		return u.String(), true
	default:
		return "", false
	}
}
