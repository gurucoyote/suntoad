package browser

// How a page is shown: the read view, the Markdown view, or the HTML source
// (Martin, 2026-11-25, suntoad-ra7). The read view is the default and the w3m
// equivalent: the page as laid out, a link is its own text, its target stands in
// the status line.
//
// Navigation and search belong to the view, not beside it: each view has its own
// lines and its own index, so h/H, 1-6, l/L, Tab and the search work the same way
// everywhere - in the HTML view they find what is written there, tag and all.
// That is the point: what is on the screen is what is found.

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/gurucoyote/suntoad/fetch"
	"github.com/gurucoyote/suntoad/internal/footnotes"
	"github.com/gurucoyote/suntoad/internal/htmlmd"
	"github.com/gurucoyote/suntoad/internal/mathml"
	"github.com/gurucoyote/suntoad/internal/ui/width"
	"github.com/gurucoyote/suntoad/nav"
)

// Display is one of the views a page can be shown in.
type Display int

const (
	DisplayRead    Display = iota // the page as laid out (default)
	DisplayMD                     // the page as Markdown
	DisplayHTML                   // the page's source as it came
	DisplayArticle                // only the article, without the furniture
)

// String is the word the command line takes.
func (d Display) String() string {
	switch d {
	case DisplayMD:
		return "md"
	case DisplayHTML:
		return "html"
	case DisplayArticle:
		return "article"
	}
	return "read"
}

// ParseDisplay reads a view name. Empty is not a view: the caller decides what a
// bare command means.
func ParseDisplay(word string) (Display, bool) {
	switch strings.ToLower(strings.TrimSpace(word)) {
	case "read", "text", "w3m":
		return DisplayRead, true
	case "md", "markdown":
		return DisplayMD, true
	case "html", "source", "src":
		return DisplayHTML, true
	case "article", "readable":
		return DisplayArticle, true
	}
	return DisplayRead, false
}

// SetDisplay puts the page into one of the views. The read view lays the page out
// again; the other two are built from the source the page came with.
func (p *Page) SetDisplay(d Display, s *fetch.Session, ctx context.Context, cols int) error {
	if d == DisplayRead {
		if err := p.Relayout(ctx, s, cols); err != nil {
			return err
		}
		p.display = DisplayRead
		return nil
	}
	if d == DisplayArticle {
		if err := p.Readable(ctx, s, cols); err != nil {
			return err
		}
		return nil
	}
	if cols < 20 {
		cols = 20
	}
	if d == DisplayMD {
		p.Lines = markdownLines(p.html, p.baseURL, cols)
	} else {
		p.Lines = sourceLines(p.html, p.baseURL, cols)
	}
	p.display = d
	p.cols = cols
	p.Nav = nav.Build(navLines(p.Lines, nil))
	return nil
}

// Display is the view the page is shown in.
func (p *Page) Display() Display { return p.display }

var (
	mdHeading = regexp.MustCompile(`^(#{1,6})\s`)
	mdList    = regexp.MustCompile(`^\s*([-*+] |\d+\. )`)
	mdLink    = regexp.MustCompile(`\[([^\]]*)\]\(([^)\s]+)[^)]*\)`)
	htmlHead  = regexp.MustCompile(`(?i)<h([1-6])[\s>]`)
	htmlLink  = regexp.MustCompile(`(?i)<a\s[^>]*href\s*=\s*["']([^"']*)["']`)
	htmlList  = regexp.MustCompile(`(?i)<li[\s>]`)
	htmlField = regexp.MustCompile(`(?i)<(input|select|textarea)[\s>]`)
)

// footnoteMarker matches a footnote marker as the converter escapes it:
// "\[^1\]" instead of "[^1]".
var footnoteMarker = regexp.MustCompile(`\\\[\^(\d{1,3})\\\]`)

// unescapeFootnotes takes the escaping off a footnote marker. The converter
// escapes the brackets, because in Markdown a bracket starts a link - right for
// a document, wrong for a marker whose whole point is to be recognised.
func unescapeFootnotes(md string) string {
	return footnoteMarker.ReplaceAllString(md, "[^$1]")
}

// prepare rewrites a page's HTML for the text views: formulas become LaTeX,
// footnote markers become Markdown footnotes, and a table too wide for the
// window is set upright. The note definitions come back to
// be put after the text. A page with neither is returned untouched and unparsed.
func prepare(page string, cols int) (string, []string) {
	if !strings.Contains(page, "<math") && !strings.Contains(page, "<sup") &&
		!strings.Contains(page, "<table") {
		return page, nil
	}
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		return page, nil
	}
	mathml.Rewrite(doc)
	defs := footnotes.Rewrite(doc)
	flattenWideTables(doc, cols)
	var b strings.Builder
	if err := html.Render(&b, doc); err != nil {
		return page, nil
	}
	return b.String(), defs
}

// flattenWideTables sets a table that is wider than the window upright: one line
// per cell, each with its column's name in front.
//
// Why: a table row wider than the terminal is cut, and its continuation begins
// with " | ", so a seven-column header reads like seven cells of its own. Set
// upright, every field arrives complete and named - "Amtssprache: Deutsch" -
// which a reader can follow without seeing the grid (Martin, 2026-11-28).
// A table that fits stays a table: the grid is the shorter form when it fits.
//
// The work is done in the tree, not in the Markdown afterwards, because a cell
// may hold a line break of its own - the converted text then no longer has one
// line per row, and cutting it at "|" would cut through cells.
func flattenWideTables(root *html.Node, cols int) int {
	var tables []*html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == html.ElementNode && c.Data == "table" {
				tables = append(tables, c)
				continue
			}
			walk(c)
		}
	}
	walk(root)
	done := 0
	for _, t := range tables {
		names, rows, regular := tableRows(t)
		if !regular || !tooWide(names, rows, cols) || t.Parent == nil {
			continue
		}
		for _, row := range rows {
			// One block per row, the fields separated by a line break: a reader
			// hears the row as one unit and the next row after a pause.
			block := &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div}
			for i, cell := range row {
				if i > 0 {
					block.AppendChild(&html.Node{Type: html.ElementNode, Data: "br", DataAtom: atom.Br})
				}
				name := fmt.Sprintf("Feld %d", i+1)
				if i < len(names) && names[i] != "" {
					name = names[i]
				}
				block.AppendChild(&html.Node{Type: html.TextNode, Data: name + ": "})
				for c := cell.FirstChild; c != nil; c = c.NextSibling {
					block.AppendChild(cloneNode(c))
				}
			}
			t.Parent.InsertBefore(block, t)
		}
		t.Parent.RemoveChild(t)
		done++
	}
	return done
}

// tableRows gives the column names and the body rows of a table, each row a list
// of cells.
//
// A header may span several rows (Wikipedia stacks "Fläche" over "in km²"), so the
// names are built column by column from every header row; a colspan carries its
// text over the columns it spans.
func tableRows(t *html.Node) ([]string, [][]*html.Node, bool) {
	var heads [][]*html.Node
	var rows [][]*html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type != html.ElementNode {
				continue
			}
			switch c.Data {
			case "tr":
				var cells []*html.Node
				for cell := c.FirstChild; cell != nil; cell = cell.NextSibling {
					if cell.Type == html.ElementNode && (cell.Data == "td" || cell.Data == "th") {
						cells = append(cells, cell)
					}
				}
				if len(cells) == 0 {
					continue
				}
				if len(rows) == 0 && isAllHeader(cells) {
					heads = append(heads, cells)
					continue
				}
				rows = append(rows, cells)
			case "thead", "tbody", "tfoot":
				walk(c)
			}
		}
	}
	walk(t)
	var names []string
	for _, head := range heads {
		col := 0
		for _, cell := range head {
			text := strings.Join(strings.Fields(nodeText(cell)), " ")
			span := colspan(cell)
			for k := 0; k < span; k++ {
				if col < len(names) {
					if text != "" && !strings.Contains(names[col], text) {
						names[col] = strings.TrimSpace(names[col] + " " + text)
					}
				} else {
					names = append(names, text)
				}
				col++
			}
		}
	}
	// Named fields are only safe when the grid is regular: one header row, no
	// merged cells, and every row with as many cells as there are names. A wiki
	// table with rowspans would otherwise put a value under the wrong name, and a
	// wrong name is worse than no name.
	regular := len(heads) == 1 && !hasSpans(t) && len(rows) > 0
	for _, row := range rows {
		if len(row) != len(names) {
			regular = false
		}
	}
	return names, rows, regular
}

// hasSpans says whether any cell of the table spans more than one row or column.
func hasSpans(t *html.Node) bool {
	found := false
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if found {
			return
		}
		if n.Type == html.ElementNode {
			for _, a := range n.Attr {
				if (a.Key == "rowspan" || a.Key == "colspan") && strings.TrimSpace(a.Val) != "1" &&
					strings.TrimSpace(a.Val) != "" && strings.TrimSpace(a.Val) != "0" {
					found = true
					return
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(t)
	return found
}

// colspan is how many columns a cell spans, 1 when it says nothing.
func colspan(cell *html.Node) int {
	for _, a := range cell.Attr {
		if a.Key == "colspan" {
			if n, err := strconv.Atoi(strings.TrimSpace(a.Val)); err == nil && n > 0 && n < 40 {
				return n
			}
		}
	}
	return 1
}

// isAllHeader says whether every cell of a row is a header cell.
func isAllHeader(cells []*html.Node) bool {
	for _, c := range cells {
		if c.Data != "th" {
			return false
		}
	}
	return len(cells) > 0
}

// tooWide says whether one row of the table would run past the window: cells are
// counted with the " | " between them.
func tooWide(names []string, rows [][]*html.Node, cols int) bool {
	// The column names count too: "Fläche in km²: 28.748" must fit as well.
	width := 0
	for _, n := range names {
		width += len([]rune(n)) + 2
	}
	if width > cols {
		return true
	}
	for _, row := range rows {
		if len(row) == 0 {
			continue
		}
		width := 3 * (len(row) - 1)
		for _, cell := range row {
			width += len([]rune(strings.Join(strings.Fields(nodeText(cell)), " ")))
		}
		if width > cols {
			return true
		}
	}
	return false
}

// nodeText is the text of a subtree, whitespace folded.
func nodeText(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
			b.WriteByte(' ')
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

// cloneNode copies a subtree, so the cell's content (and its links) can move.
func cloneNode(n *html.Node) *html.Node {
	c := &html.Node{Type: n.Type, Data: n.Data, DataAtom: n.DataAtom, Namespace: n.Namespace}
	c.Attr = append([]html.Attribute(nil), n.Attr...)
	for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
		c.AppendChild(cloneNode(ch))
	}
	return c
}

// unescapeMath takes the Markdown escaping off the LaTeX inside $...$.
//
// Why: the converter escapes every backslash, because in Markdown a backslash
// is a character with meaning - correct for a document, wrong for a formula that
// a reader hears read out. "${\\sigma}^{2}$" is the same formula as
// "${\sigma}^{2}$", and only the second one reads well.
func unescapeMath(md string) string {
	var b strings.Builder
	inMath := false
	for i := 0; i < len(md); i++ {
		c := md[i]
		if c == '$' {
			inMath = !inMath
			b.WriteByte(c)
			continue
		}
		if inMath && c == '\\' && i+1 < len(md) && md[i+1] == '\\' {
			b.WriteByte('\\')
			i++
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

// markdownLines shows the page as Markdown: headings with #, lists with their
// marker, links as [text](target). Every link keeps its target, so Enter opens
// what the line names.
func markdownLines(page, base string, cols int) []Line {
	// Formulas and footnotes first: a formula that arrives as a character run
	// cannot be repaired later, and a note marker without its text is a number
	// nobody can follow.
	source, defs := prepare(bodyOnly(page), cols)
	md := unescapeFootnotes(unescapeMath(htmlmd.ConvertGFM(source)))
	if len(defs) > 0 {
		md = strings.TrimRight(md, "\n") + "\n\n" + strings.Join(defs, "\n") + "\n"
	}
	var out []Line
	for text := range strings.SplitSeq(md, "\n") {
		text = strings.TrimRight(text, " \t")
		tableRow := strings.Contains(text, "|")
		for n, part := range wrapRunes(text, cols) {
			if n > 0 && tableRow {
				// A table row that does not fit is continued on the next line with
				// an indent: the part must not look like a row of its own.
				part = "    " + strings.TrimLeft(part, " ")
			}
			l := Line{Text: part, Field: -1}
			if m := mdHeading.FindStringSubmatch(part); m != nil {
				l.Heading = len(m[1])
			}
			if mdList.MatchString(part) {
				l.ListStart = true
			}
			for _, m := range mdLink.FindAllStringSubmatchIndex(part, -1) {
				text := part[m[2]:m[3]]
				href := part[m[4]:m[5]]
				l.Links = append(l.Links, LinkRef{
					Col:  len([]rune(part[:m[0]])),
					Text: text,
					Href: resolveHref(base, href),
				})
			}
			out = append(out, l)
		}
	}
	return out
}

// sourceLines shows the source as it came, wrapped at the terminal's width so
// nobody has to scroll sideways. Tags are marked for the jump keys: a heading
// line, a link line, a list item, a field.
func sourceLines(page, base string, cols int) []Line {
	var out []Line
	for text := range strings.SplitSeq(page, "\n") {
		text = strings.TrimRight(text, " \t\r")
		tableRow := strings.Contains(text, "|")
		for n, part := range wrapRunes(text, cols) {
			if n > 0 && tableRow {
				// A table row that does not fit is continued on the next line with
				// an indent: the part must not look like a row of its own.
				part = "    " + strings.TrimLeft(part, " ")
			}
			l := Line{Text: part, Field: -1}
			if m := htmlHead.FindStringSubmatch(part); m != nil {
				l.Heading = int(m[1][0] - '0')
			}
			if htmlList.MatchString(part) {
				l.ListStart = true
			}
			if htmlField.MatchString(part) {
				l.Field = 0 // a source line is not an editable field; it only marks the jump
			}
			for _, m := range htmlLink.FindAllStringSubmatchIndex(part, -1) {
				href := part[m[2]:m[3]]
				l.Links = append(l.Links, LinkRef{
					Col:  len([]rune(part[:m[0]])),
					Text: href,
					Href: resolveHref(base, href),
				})
			}
			out = append(out, l)
		}
	}
	return out
}

// bodyOnly cuts the head off: a Markdown view of a document is its body, and the
// title belongs to the window, not to the text.
func bodyOnly(page string) string {
	lower := strings.ToLower(page)
	if i := strings.Index(lower, "</head>"); i >= 0 {
		page = page[i+len("</head>"):]
	}
	page = strings.TrimPrefix(strings.TrimSpace(page), "<body>")
	page = strings.TrimSuffix(strings.TrimSpace(page), "</body>")
	return page
}

// resolveHref makes a target absolute, so Enter means the same in every view.
func resolveHref(base, href string) string {
	if href == "" {
		return ""
	}
	b, err := url.Parse(base)
	if err != nil || b.Scheme == "" {
		return href
	}
	r, err := url.Parse(href)
	if err != nil {
		return href
	}
	return b.ResolveReference(r).String()
}

// wrapRunes breaks a line at cols columns - not cols runes: a Japanese character
// is two columns wide, an emoji too, a combining accent none. Counting runes made
// a line of Japanese text twice as wide as the window (measured 2026-12-01,
// suntoad-7xu: 80 columns in a 40-column window), and a line that runs off the
// side cannot be read with a screenreader.
func wrapRunes(text string, cols int) []string {
	rs := []rune(text)
	if len(rs) == 0 || cols <= 0 {
		return []string{""}
	}
	var out []string
	i := 0
	for i < len(rs) {
		w := 0
		j := i
		for j < len(rs) {
			rw := width.RuneWidth(rs[j])
			// A single rune wider than the whole line still goes out; dropping it
			// would lose text, and a line of one rune is still read.
			if w+rw > cols && j > i {
				break
			}
			w += rw
			j++
		}
		out = append(out, string(rs[i:j]))
		i = j
	}
	return out
}
