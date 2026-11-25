// Package mdhtml turns a Markdown file into the HTML the browser already
// understands. That is the whole trick behind reading Markdown in suntoad:
// after this step the page is an ordinary document, so headings, lists and
// links work with the same keys as on a web page - no second view, no second
// set of keys.
//
// goldmark is the parser (CommonMark plus GFM); the decision for it stands in
// the markdown-to-formats-go notes.
package mdhtml

import (
	"bytes"
	"net/url"
	"strconv"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// newMD builds the converter for one document. It is built per call because
// the link resolver carries the document's base address; a shared instance
// would resolve one page's links against another page's directory.
func newMD(base string) goldmark.Markdown {
	return goldmark.New(
		goldmark.WithExtensions(
			extension.GFM, // tables, task lists, strikethrough, autolinks
		),
		goldmark.WithParserOptions(
			parser.WithAutoHeadingID(), // "#abschnitt" links need ids
			parser.WithASTTransformers(
				util.Prioritized(linkResolver{base: base}, 100),
			),
		),
		goldmark.WithRendererOptions(
			html.WithUnsafe(), // a README may carry real HTML, keep it
		),
	)
}

// linkResolver makes relative links absolute. The engine drops a href it
// cannot resolve against a file:// base (measured: "[zwei](zwei.md)" lost its
// link, "https://example.com/y" kept it), so the converter does the work here
// and hands on something the browser can follow.
type linkResolver struct{ base string }

func (r linkResolver) Transform(doc *ast.Document, _ text.Reader, _ parser.Context) {
	if r.base == "" {
		return
	}
	base, err := url.Parse(r.base)
	if err != nil {
		return
	}
	ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch t := n.(type) {
		case *ast.Link:
			t.Destination = []byte(resolve(base, string(t.Destination)))
		case *ast.Image:
			t.Destination = []byte(resolve(base, string(t.Destination)))
		}
		return ast.WalkContinue, nil
	})
}

// resolve turns rel into an absolute address against base. Fragments and
// absolute addresses stay as they are.
func resolve(base *url.URL, rel string) string {
	if rel == "" || strings.HasPrefix(rel, "#") || strings.HasPrefix(rel, "//") {
		return rel
	}
	u, err := url.Parse(rel)
	if err != nil {
		return rel
	}
	if u.IsAbs() {
		return rel
	}
	return base.ResolveReference(u).String()
}

// Convert renders Markdown as an HTML document. The result carries a title
// taken from the first heading, because a Markdown file has none and the
// browser shows the title in its status line and history.
func Convert(src []byte) ([]byte, error) {
	return ConvertWithBase(src, "")
}

// ConvertWithBase is Convert with the address the file is read from, so
// relative links and images keep working. Without a base they are left alone.
func ConvertWithBase(src []byte, base string) ([]byte, error) {
	title := FirstHeading(src)
	lang := frontMatterLang(src)
	src = stripFrontMatter(src)
	var body bytes.Buffer
	// The ID set is per document and goes in through the parse context;
	// there is no global option for it (see markdown-to-formats-go).
	pc := parser.NewContext(parser.WithIDs(newIDs()))
	if err := newMD(base).Convert(src, &body, parser.WithContext(pc)); err != nil {
		return nil, err
	}
	var b bytes.Buffer
	b.WriteString("<!doctype html><html")
	if lang != "" {
		b.WriteString(` lang="` + lang + `"`)
	}
	b.WriteString("><head><meta charset=\"utf-8\"><title>")
	b.WriteString(escape(title))
	b.WriteString("</title></head><body>\n")
	b.Write(body.Bytes())
	b.WriteString("</body></html>\n")
	return b.Bytes(), nil
}

// IsMarkdownFile reports whether a target is a Markdown file by its ending.
// Content sniffing is deliberately not done: an HTML file that starts with a
// heading would otherwise be read twice.
func IsMarkdownFile(target string) bool {
	lower := strings.ToLower(target)
	if i := strings.IndexAny(lower, "?#"); i >= 0 {
		lower = lower[:i]
	}
	for _, ext := range []string{".md", ".markdown", ".mdown", ".mkd", ".mdwn"} {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return false
}

// FirstHeading is the text of the first ATX heading, without its marks.
func FirstHeading(src []byte) string {
	for line := range strings.SplitSeq(string(src), "\n") {
		t := strings.TrimSpace(line)
		if !strings.HasPrefix(t, "#") {
			continue
		}
		level := 0
		for level < len(t) && t[level] == '#' {
			level++
		}
		if level > 6 || len(t) <= level || t[level] != ' ' {
			continue
		}
		return strings.TrimSpace(strings.TrimRight(t[level:], "#"))
	}
	return ""
}

// stripFrontMatter drops a leading YAML block. Left in place, the closing
// "---" turns the line above it into a heading and the keys end up as text.
func stripFrontMatter(src []byte) []byte {
	s := string(src)
	if !strings.HasPrefix(s, "---\n") && !strings.HasPrefix(s, "---\r\n") {
		return src
	}
	rest := s[strings.Index(s, "\n")+1:]
	for {
		i := strings.IndexByte(rest, '\n')
		if i < 0 {
			return src
		}
		line := strings.TrimSpace(rest[:i])
		rest = rest[i+1:]
		if line == "---" {
			return []byte(rest)
		}
	}
}

// frontMatterLang reads a "lang: de" or "language: de" line from a leading
// YAML block, so a German document keeps its language for the PDF.
func frontMatterLang(src []byte) string {
	lines := strings.Split(string(src), "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return ""
	}
	for _, line := range lines[1:] {
		t := strings.TrimSpace(line)
		if t == "---" {
			break
		}
		if i := strings.Index(t, ":"); i > 0 {
			key := strings.ToLower(strings.TrimSpace(t[:i]))
			if key == "lang" || key == "language" {
				v := strings.TrimSpace(t[i+1:])
				v = strings.Trim(v, `"'`)
				if len(v) == 2 {
					return v
				}
			}
		}
	}
	return ""
}

// escape keeps the title from ending the element early.
func escape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return r.Replace(s)
}

// Link is one link of a Markdown document, with the text it shows and the
// absolute address it points to.
type Link struct {
	Text string
	Href string
}

// Links collects the document's links in reading order.
//
// The browser needs this list because the engine drops every href that is not
// http(s): measured 2026-11-19, "file:///tmp/x.md", "/tmp/x.md" and "./x.md"
// all vanish from the layout's link map (engine/linkmap.go keeps http and
// https only), so a Markdown document that links to another file would be
// unreadable without this.
func Links(src []byte, base string) []Link {
	src = stripFrontMatter(src)
	var out []Link
	baseURL, err := url.Parse(base)
	doc := newMD(base).Parser().Parse(text.NewReader(src))
	ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering || n.Kind() != ast.KindLink {
			return ast.WalkContinue, nil
		}
		l, ok := n.(*ast.Link)
		if !ok {
			return ast.WalkContinue, nil
		}
		href := string(l.Destination)
		if err == nil && base != "" {
			href = resolve(baseURL, href)
		}
		out = append(out, Link{Text: nodeText(l, src), Href: href})
		return ast.WalkSkipChildren, nil
	})
	return out
}

// nodeText is the plain text inside a node, without its marks.
func nodeText(n ast.Node, src []byte) string {
	var b strings.Builder
	ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		if t, ok := c.(*ast.Text); ok {
			b.Write(t.Segment.Value(src))
		}
		return ast.WalkContinue, nil
	})
	return b.String()
}

// ids builds heading anchors that keep what a German README has in its
// headings. goldmark's default throws away every non-ASCII rune, so
// "#erste-überschrift" would become "#erste-berschrift" and no link would
// find it.
type ids struct {
	seen map[string]bool
}

func newIDs() *ids { return &ids{seen: map[string]bool{}} }

func (s *ids) Generate(value []byte, _ ast.NodeKind) []byte {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(string(value)) {
		switch {
		case r == ' ' || r == '-' || r == '_':
			dash = true
		case r < 128 && !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9'):
			// punctuation: dropped, like a browser's slug
		case r >= 128:
			// letters and digits in any alphabet stay
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			dash = false
			b.WriteRune(r)
		default:
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			dash = false
			b.WriteRune(r)
		}
	}
	base := strings.Trim(b.String(), "-")
	if base == "" {
		base = "abschnitt"
	}
	name := base
	for i := 2; s.seen[name]; i++ {
		name = base + "-" + strconv.Itoa(i)
	}
	s.seen[name] = true
	return []byte(name)
}

func (s *ids) Put(value []byte) { s.seen[string(value)] = true }
