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
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/html"

	"suntoad/fetch"
	"suntoad/internal/footnotes"
	"suntoad/internal/htmlmd"
	"suntoad/internal/mathml"
	"suntoad/nav"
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
		return "artikel"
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
	case "artikel", "article", "readable", "lesen":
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

// prepare rewrites a page's HTML for the text views: formulas become LaTeX and
// footnote markers become Markdown footnotes. The note definitions come back to
// be put after the text. A page with neither is returned untouched and unparsed.
func prepare(page string) (string, []string) {
	if !strings.Contains(page, "<math") && !strings.Contains(page, "<sup") {
		return page, nil
	}
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		return page, nil
	}
	mathml.Rewrite(doc)
	defs := footnotes.Rewrite(doc)
	var b strings.Builder
	if err := html.Render(&b, doc); err != nil {
		return page, nil
	}
	return b.String(), defs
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
	source, defs := prepare(bodyOnly(page))
	md := unescapeFootnotes(unescapeMath(htmlmd.ConvertGFM(source)))
	if len(defs) > 0 {
		md = strings.TrimRight(md, "\n") + "\n\n" + strings.Join(defs, "\n") + "\n"
	}
	var out []Line
	for text := range strings.SplitSeq(md, "\n") {
		text = strings.TrimRight(text, " \t")
		for _, part := range wrapRunes(text, cols) {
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
		for _, part := range wrapRunes(text, cols) {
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

// wrapRunes breaks a line at cols runes. A terminal line that runs off the side
// cannot be read with a screenreader, so the views wrap instead of scrolling.
func wrapRunes(text string, cols int) []string {
	rs := []rune(text)
	if len(rs) == 0 || cols <= 0 {
		return []string{""}
	}
	var out []string
	for len(rs) > cols {
		out = append(out, string(rs[:cols]))
		rs = rs[cols:]
	}
	return append(out, string(rs))
}
