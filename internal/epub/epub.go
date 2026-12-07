// Package epub writes an EPUB 3 book from a page the browser has loaded.
//
// An EPUB is a ZIP with rules, and the rules are the whole difficulty:
//
//   - the first entry is "mimetype", stored without compression, and its
//     content is exactly "application/epub+zip" - a reader looks there first and
//     gives up if it is not what it expects;
//   - META-INF/container.xml names the package document (the .opf), and nothing
//     else finds it;
//   - the package lists every file in a manifest with a media type, and every
//     file not listed is invisible to the reader;
//   - the XHTML has to be well-formed XML, not the forgiving HTML the engine
//     accepts - one unclosed tag makes the whole book unreadable;
//   - the table of contents is a nav document with properties="nav".
//
// The page's own HTML is turned into XHTML here rather than written again:
// parsing uses the engine's parser, so the book and the screen show the same
// document.
package epub

import (
	"archive/zip"
	"bytes"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-webengine/engine/dom"

	"github.com/gurucoyote/suntoad/internal/webfonts"
)

// ImageLoader returns the bytes behind an image address.
type ImageLoader func(rawURL string) ([]byte, error)

// Meta is what a reader shows about the book, and what it is set in.
type Meta struct {
	Title  string
	Lang   string
	Author string
	// Fonts are the programs to embed; empty means the bundled set.
	Fonts []webfonts.Family
}

// Stats counts what went into the book.
type Stats struct {
	Images int
	Fonts  int
	Pages  int // files in the spine
}

// fontPart is a font program that travels with the book.
type fontPart struct {
	href   string // "fonts/lora-regular.ttf"
	family string // the CSS family name
	style  string // "normal", "bold", "italic"
	weight string // "400", "700"
	data   []byte
}

// imagePart is a picture that travels with the book.
type imagePart struct {
	href string // "images/bild1.png", relative to the OEBPS directory
	ext  string
	data []byte
}

// FromHTML writes an EPUB 3 of the page's HTML source.
func FromHTML(w io.Writer, source []byte, baseURL string, meta Meta, load ImageLoader) (Stats, error) {
	var stats Stats
	root, err := dom.Parse(string(source))
	if err != nil {
		return stats, err
	}
	// The page's own title and language win over the caller's guess: they are
	// what the document says about itself.
	title := strings.TrimSpace(dom.Title(root))
	if title == "" {
		title = meta.Title
	}
	if title == "" {
		title = "Seite"
	}
	lang := meta.Lang
	if l := langOf(root); l != "" {
		lang = l
	}
	if lang == "" {
		lang = "de"
	}

	b := &book{load: load, base: baseURL, ids: map[string]bool{}}
	fonts := meta.Fonts
	if len(fonts) == 0 {
		fonts = webfonts.Book()
	}
	b.addFonts(fonts)
	body := b.body(root)

	nav := b.nav(title)
	opf := b.packageDoc(title, lang, meta.Author)
	stats.Images = len(b.images)
	stats.Fonts = len(b.fonts)

	zw := zip.NewWriter(w)
	// mimetype first and stored: a reader reads the first entry and expects it
	// uncompressed.
	hdr := &zip.FileHeader{Name: "mimetype", Method: zip.Store}
	f, err := zw.CreateHeader(hdr)
	if err != nil {
		return stats, err
	}
	if _, err := io.WriteString(f, "application/epub+zip"); err != nil {
		return stats, err
	}
	parts := []struct {
		name string
		body []byte
	}{
		{"META-INF/container.xml", []byte(containerXML)},
		{"OEBPS/content.opf", []byte(opf)},
		{"OEBPS/nav.xhtml", []byte(nav)},
		{"OEBPS/text.xhtml", []byte(textXHTML(title, lang, body))},
		{"OEBPS/colophon.xhtml", []byte(colophonXHTML(title, lang, b.fonts, b.families))},
		{"OEBPS/style.css", []byte(b.style())},
	}
	for _, f := range b.fonts {
		parts = append(parts, struct {
			name string
			body []byte
		}{"OEBPS/" + f.href, f.data})
	}
	for _, p := range parts {
		if err := writePart(zw, p.name, p.body); err != nil {
			return stats, err
		}
	}
	for _, img := range b.images {
		if err := writePart(zw, "OEBPS/"+img.href, img.data); err != nil {
			return stats, err
		}
	}
	if err := zw.Close(); err != nil {
		return stats, err
	}
	stats.Pages = 1
	return stats, nil
}

func writePart(zw *zip.Writer, name string, data []byte) error {
	f, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return err
}

// book carries what is collected while the tree is walked.
type book struct {
	load     ImageLoader
	base     string
	images   []imagePart
	fonts    []fontPart
	families []webfonts.Family
	ids      map[string]bool
	// toc is the table of contents, filled from the headings.
	toc []heading
}

type heading struct {
	level int
	text  string
	id    string
}

// body writes the body of the XHTML document.
func (b *book) body(root *dom.Node) string {
	var out strings.Builder
	var walk func(*dom.Node)
	walk = func(n *dom.Node) {
		switch n.Type {
		case dom.Text:
			out.WriteString(escape(n.Text))
			return
		case dom.Element:
		default:
			// The document node and comments: walk what is under them.
			for _, c := range n.Children {
				walk(c)
			}
			return
		}
		if skipped[n.Tag] {
			return
		}
		if n.Tag == "html" || n.Tag == "body" {
			for _, c := range n.Children {
				walk(c)
			}
			return
		}
		if n.Tag == "head" {
			return
		}
		if n.Tag == "img" {
			if href, ok := b.image(n); ok {
				out.WriteString(`<img src="` + href + `" alt="` + escape(n.Attr["alt"]) + `"`)
				if v := n.Attr["title"]; v != "" {
					out.WriteString(` title="` + escape(v) + `"`)
				}
				out.WriteString(`/>`)
				return
			}
			// No picture and no picture to fall back on: the description is
			// what a reader can use.
			if alt := strings.TrimSpace(n.Attr["alt"]); alt != "" {
				out.WriteString(`<span class="bild">[` + escape(alt) + `]</span>`)
			}
			return
		}
		isHeading := n.Tag == "h1" || n.Tag == "h2" || n.Tag == "h3" ||
			n.Tag == "h4" || n.Tag == "h5" || n.Tag == "h6"
		keep := []string{"id", "class", "title", "colspan", "rowspan", "lang", "dir", "href"}
		if isHeading {
			// The anchor is written below, with the one the table of contents
			// points at; writing it here as well is a duplicate attribute and
			// makes the file invalid XML (measured: Expat refuses the book).
			keep = keep[1:]
		}
		out.WriteString("<" + n.Tag)
		out.WriteString(attrs(n, keep))
		if isHeading {
			id, text := b.headingID(n)
			if id != "" {
				out.WriteString(` id="` + id + `"`)
			}
			b.toc = append(b.toc, heading{level: int(n.Tag[1] - '0'), text: text, id: id})
		}
		if void[n.Tag] {
			out.WriteString("/>")
			return
		}
		out.WriteString(">")
		for _, c := range n.Children {
			walk(c)
		}
		out.WriteString("</" + n.Tag + ">")
	}
	walk(root)
	return out.String()
}

// headingID gives a heading an anchor a reader can jump to, and remembers the
// text for the table of contents.
func (b *book) headingID(n *dom.Node) (string, string) {
	text := strings.Join(strings.Fields(textOf(n)), " ")
	if id := strings.TrimSpace(n.Attr["id"]); id != "" {
		b.ids[id] = true
		return id, text
	}
	if text == "" {
		return "", ""
	}
	id := slug(text)
	name := id
	for i := 2; b.ids[name]; i++ {
		name = id + "-" + strconv.Itoa(i)
	}
	b.ids[name] = true
	return name, text
}

// image adds a picture to the book and returns the href to use in the text.
func (b *book) image(n *dom.Node) (string, bool) {
	if b.load == nil {
		return "", false
	}
	src := strings.TrimSpace(n.Attr["src"])
	if src == "" {
		return "", false
	}
	data, err := b.load(b.resolve(src))
	if err != nil {
		return "", false
	}
	ext := imageExt(data)
	if ext == "" {
		return "", false
	}
	href := "images/bild" + strconv.Itoa(len(b.images)+1) + "." + ext
	b.images = append(b.images, imagePart{href: href, ext: ext, data: data})
	return href, true
}

// resolve makes an address absolute against the page it came from.
func (b *book) resolve(raw string) string {
	if strings.HasPrefix(raw, "data:") {
		return raw
	}
	base, err := url.Parse(b.base)
	if err != nil || b.base == "" {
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

// nav is the table of contents a reader shows: one entry per heading, nested
// by level. A page's headings jump levels freely, so the tree is built from
// what is there instead of assuming 1, 2, 3 in order.
func (b *book) nav(title string) string {
	var out strings.Builder
	out.WriteString(xhtmlHead(title, ""))
	out.WriteString(`<body><nav epub:type="toc" id="toc"><h1>` + escape(title) + `</h1>`)
	if len(b.toc) == 0 {
		out.WriteString(`<ol><li><a href="text.xhtml">` + escape(title) + `</a></li></ol>`)
	} else {
		writeTOC(&out, tocTree(b.toc))
	}
	out.WriteString(`</nav></body></html>`)
	return out.String()
}

// tocNode is one entry of the table of contents with its subentries.
type tocNode struct {
	h    heading
	kids []*tocNode
}

// tocTree nests the headings: an entry belongs under the nearest heading of a
// shallower level before it.
func tocTree(heads []heading) []*tocNode {
	var roots []*tocNode
	var stack []*tocNode
	for _, h := range heads {
		n := &tocNode{h: h}
		for len(stack) > 0 && stack[len(stack)-1].h.level >= h.level {
			stack = stack[:len(stack)-1]
		}
		if len(stack) == 0 {
			roots = append(roots, n)
		} else {
			parent := stack[len(stack)-1]
			parent.kids = append(parent.kids, n)
		}
		stack = append(stack, n)
	}
	return roots
}

// writeTOC writes the nested lists of the table of contents.
func writeTOC(out *strings.Builder, nodes []*tocNode) {
	out.WriteString("<ol>")
	for _, n := range nodes {
		out.WriteString(`<li><a href="text.xhtml#` + n.h.id + `">` + escape(n.h.text) + `</a>`)
		if len(n.kids) > 0 {
			writeTOC(out, n.kids)
		}
		out.WriteString("</li>")
	}
	out.WriteString("</ol>")
}

// addFonts puts the font programs into the book, so the text looks the same on
// a machine that has none of them installed: a book is read where it lands, not
// where it was made.
func (b *book) addFonts(families []webfonts.Family) {
	b.families = families
	for _, fam := range families {
		for _, f := range fam.Faces {
			style, weight := "normal", "400"
			switch f.Style {
			case webfonts.Bold:
				weight = "700"
			case webfonts.Italic:
				style = "italic"
			case webfonts.BoldItalic:
				weight, style = "700", "italic"
			}
			b.fonts = append(b.fonts, fontPart{
				href:   "fonts/" + slug(f.Family) + "-" + strings.ToLower(string(f.Style)) + ".ttf",
				family: f.Family,
				style:  style,
				weight: weight,
				data:   f.TTF,
			})
		}
	}
}

// style is the book's stylesheet: the font declarations come first, since
// without an @font-face rule the embedded programs would never be used.
func (b *book) style() string {
	var out strings.Builder
	for _, f := range b.fonts {
		out.WriteString("@font-face { font-family: \"" + f.family + "\"; font-style: " + f.style +
			"; font-weight: " + f.weight + "; src: url(\"" + f.href + "\"); }\n")
	}
	out.WriteString(styleCSS)
	return out.String()
}

// colophonXHTML is the page at the end of the book that says under which terms
// the font programs travel. A licence that the reader cannot find is not a
// licence notice; the OFL asks for it to go with the program.
func colophonXHTML(title, lang string, fonts []fontPart, families []webfonts.Family) string {
	var body strings.Builder
	body.WriteString(`<h1>Schriften und Lizenzen</h1><p>Dieses Buch bringt die Schriften mit, damit es überall gleich aussieht.</p><pre>`)
	body.WriteString(escape(webfonts.NoticeFile(families)))
	body.WriteString(`</pre>`)
	_ = fonts
	return xhtmlHead(title+" - Schriften", lang) + "<body>" + body.String() + "</body></html>"
}

// packageDoc writes content.opf: the metadata, the manifest of everything in
// the book, and the reading order.
func (b *book) packageDoc(title, lang, author string) string {
	modified := time.Now().UTC().Format("2006-01-02T15:04:05Z")
	var m strings.Builder
	m.WriteString(`<?xml version="1.0" encoding="utf-8"?>`)
	m.WriteString(`<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="pub-id" xml:lang="` + escape(lang) + `">`)
	m.WriteString(`<metadata xmlns:dc="http://purl.org/dc/elements/1.1/">`)
	m.WriteString(`<dc:identifier id="pub-id">urn:suntoad:` + slug(title) + `</dc:identifier>`)
	m.WriteString(`<dc:title>` + escape(title) + `</dc:title>`)
	m.WriteString(`<dc:language>` + escape(lang) + `</dc:language>`)
	if author != "" {
		m.WriteString(`<dc:creator>` + escape(author) + `</dc:creator>`)
	}
	m.WriteString(`<meta property="dcterms:modified">` + modified + `</meta>`)
	m.WriteString(`</metadata><manifest>`)
	m.WriteString(`<item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>`)
	m.WriteString(`<item id="text" href="text.xhtml" media-type="application/xhtml+xml"/>`)
	m.WriteString(`<item id="css" href="style.css" media-type="text/css"/>`)
	m.WriteString(`<item id="colophon" href="colophon.xhtml" media-type="application/xhtml+xml"/>`)
	for i, f := range b.fonts {
		m.WriteString(`<item id="font` + strconv.Itoa(i+1) + `" href="` + f.href + `" media-type="font/ttf"/>`)
	}
	for i, img := range b.images {
		m.WriteString(`<item id="img` + strconv.Itoa(i+1) + `" href="` + img.href + `" media-type="image/` + img.ext + `"/>`)
	}
	m.WriteString(`</manifest><spine><itemref idref="text"/><itemref idref="colophon"/></spine></package>`)
	return m.String()
}

// textXHTML wraps the body into a document with its head.
func textXHTML(title, lang, body string) string {
	return xhtmlHead(title, lang) + "<body>" + body + "</body></html>"
}

// xhtmlHead writes the prologue and the head of a document.
func xhtmlHead(title, lang string) string {
	var out strings.Builder
	out.WriteString(`<?xml version="1.0" encoding="utf-8"?>`)
	out.WriteString(`<!DOCTYPE html>`)
	out.WriteString(`<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops"`)
	if lang != "" {
		out.WriteString(` xml:lang="` + escape(lang) + `" lang="` + escape(lang) + `"`)
	}
	out.WriteString(`><head><meta charset="utf-8"/><title>` + escape(title) + `</title>`)
	out.WriteString(`<link rel="stylesheet" type="text/css" href="style.css"/></head>`)
	return out.String()
}

// attrs writes the attributes of an element that are kept, in the order given.
func attrs(n *dom.Node, keep []string) string {
	var out strings.Builder
	for _, k := range keep {
		v, ok := n.Attr[k]
		if !ok || strings.TrimSpace(v) == "" {
			continue
		}
		out.WriteString(` ` + k + `="` + escape(v) + `"`)
	}
	return out.String()
}

// textOf is the text under a node, whitespace folded.
func textOf(n *dom.Node) string {
	var out strings.Builder
	var walk func(*dom.Node)
	walk = func(c *dom.Node) {
		switch c.Type {
		case dom.Text:
			out.WriteString(c.Text)
		case dom.Element:
			if skipped[c.Tag] {
				return
			}
			for _, k := range c.Children {
				walk(k)
			}
		}
	}
	walk(n)
	return out.String()
}

// imageExt is the file extension for the bytes, or "" when it is no picture a
// reader is required to show.
func imageExt(data []byte) string {
	_, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return ""
	}
	switch format {
	case "png", "jpeg", "gif":
		return format
	default:
		return ""
	}
}

// langOf is the document's own language from the html element.
func langOf(root *dom.Node) string {
	var walk func(*dom.Node) string
	walk = func(n *dom.Node) string {
		if n.Type != dom.Element {
			return ""
		}
		if n.Tag == "html" {
			return strings.TrimSpace(n.Attr["lang"])
		}
		for _, c := range n.Children {
			if v := walk(c); v != "" {
				return v
			}
		}
		return ""
	}
	return walk(root)
}

// slug turns a heading into an anchor: letters and digits stay, a space becomes
// a dash, and umlauts are kept - the same rule the Markdown conversion follows.
func slug(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r > 127:
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			dash = false
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '_':
			dash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "abschnitt"
	}
	return out
}

// escape turns text into XML content.
func escape(s string) string {
	var out strings.Builder
	for _, r := range s {
		switch r {
		case '&':
			out.WriteString("&amp;")
		case '<':
			out.WriteString("&lt;")
		case '>':
			out.WriteString("&gt;")
		case '"':
			out.WriteString("&quot;")
		default:
			out.WriteRune(r)
		}
	}
	return out.String()
}

// skipped elements contain nothing a book wants: scripts and stylesheets are
// the browser's business, not the reader's.
var skipped = map[string]bool{
	"head": true, "script": true, "style": true, "noscript": true,
	"template": true, "svg": true, "iframe": true, "object": true,
	"select": true, "textarea": true, "canvas": true, "audio": true,
	"video": true, "map": true, "meta": true, "link": true, "form": true,
	"input": true, "button": true,
}

// void elements have no closing tag in XHTML; they end in "/>".
var void = map[string]bool{
	"br": true, "hr": true, "img": true, "area": true, "base": true,
	"col": true, "embed": true, "param": true, "source": true, "track": true,
	"wbr": true,
}

const containerXML = `<?xml version="1.0" encoding="utf-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
<rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles>
</container>`

const styleCSS = `body { font-family: "Lora", serif; line-height: 1.5; margin: 0 5%; }
h1, h2, h3, h4, h5, h6 { line-height: 1.2; }
img { max-width: 100%; height: auto; }
pre, code { white-space: pre-wrap; font-family: "Go Mono", monospace; }
blockquote { margin-left: 1.5em; font-style: italic; }
table { border-collapse: collapse; }
td, th { border: 1px solid #999; padding: 0.2em 0.4em; }
.bild { font-style: italic; }
`
