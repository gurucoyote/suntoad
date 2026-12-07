// Package docx writes a .docx without a third-party library: a .docx is a ZIP
// with a handful of XML parts, and WordprocessingML is small enough to write.
//
// The layout follows the traps recorded in the notker project, which edits the
// same format by hand, and the two halves are kept apart on purpose:
//
//   - this file is the shell: the parts, their relationships, the styles, and
//     the paragraph and run writers that a caller uses;
//   - markdown.go is one caller, turning a goldmark tree into that shell.
//
// A second caller can fill the same shell from the engine's document (the way
// pdfdoc does for PDF), so both formats come out of one place.
//
// Traps that cost time and are worth keeping written down:
//
//   - every part the package needs must be listed in [Content_Types].xml and
//     reachable through a relationship, or Word calls the file damaged and
//     says nothing about which part was wrong;
//   - a heading is a style, not a font size: w:pStyle names HeadingN, and
//     styles.xml has to define it;
//   - a list needs three parts that agree: the paragraph carries w:numPr with a
//     numId and an ilvl, word/numbering.xml maps that numId to an abstractNum,
//     and the abstractNum carries one w:lvl per level with format and indent;
//   - a table cell holds paragraphs, not runs;
//   - a link is not a run property: it is a w:hyperlink element around the runs
//     with an r:id, and that id has to exist in word/_rels/document.xml.rels
//     with TargetMode="External", or the text shows and nothing happens.
//
// What it deliberately does not do: no images (a media part needs its own
// relationship, content type and EMU size), no footnotes, no comments, no
// tracked changes, no bookmarks for "#anchor" links.
package docx

import (
	"archive/zip"
	"io"
	"strconv"
	"strings"

	"github.com/gurucoyote/suntoad/internal/webfonts"
)

// Doc collects the body of a document and the parts that go with it.
type Doc struct {
	body strings.Builder
	// rels holds one relationship per hyperlink and per picture, in the order
	// they were written; the id is relBase plus its index.
	rels []rel
	// images holds the picture files that go into the package.
	images []imagePart
	// load fetches the bytes of an image URL; nil means no picture is
	// embedded and the description stands in for it.
	load ImageLoader
	// fonts are the embedded font programs, empty unless EmbedFonts was
	// called; families keeps the set the notices are written from.
	fonts    []fontPart
	families []webfonts.Family
	// fontFamilies, bodyFont and monoFont carry the names into the styles.
	fontFamilies []string
	bodyFont     string
	monoFont     string
	// numLists holds one numbering instance per numbered list, so that every
	// list starts at one again instead of continuing the last one.
	numLists []int
}

// ImageLoader returns the bytes behind an image address.
type ImageLoader func(rawURL string) ([]byte, error)

// New returns an empty document.
func New() *Doc { return &Doc{} }

// rel is one relationship of the main part: a hyperlink target or a picture.
type rel struct {
	// kind is "hyperlink" or "image"; the relationship type follows from it.
	kind   string
	target string
}

// imagePart is a picture that travels with the document.
type imagePart struct {
	name string // "media/bild1.png", relative to the word/ directory
	data []byte
	ext  string // "png", "jpeg", "gif"
}

// relBase is the first relationship id used for links and pictures. rId1 and
// rId2 are the styles and the numbering part.
const relBase = 3

// Save writes the document as a .docx.
func (d *Doc) Save(w io.Writer) error {
	parts := []struct {
		name string
		body string
	}{
		{"[Content_Types].xml", contentTypes(d.images, len(d.fonts) > 0)},
		{"_rels/.rels", packageRels},
		{"word/_rels/document.xml.rels", documentRels(d.rels, len(d.fonts) > 0)},
		{"word/document.xml", documentXML(d.body.String())},
		{"word/_rels/fontTable.xml.rels", fontRelsXML(d)},
		{"word/fontTable.xml", fontTableXML(d)},
		{"word/styles.xml", stylesXML(d)},
		{"word/numbering.xml", numberingXML(d.numLists)},
	}
	if len(d.fonts) > 0 {
		parts = append(parts, struct {
			name string
			body string
		}{"word/fonts/LICENSES.txt", d.noticeFile()})
	}
	for _, f := range d.fonts {
		parts = append(parts, struct {
			name string
			body string
		}{"word/" + f.name, string(f.data)})
	}
	for _, img := range d.images {
		parts = append(parts, struct {
			name string
			body string
		}{"word/" + img.name, string(img.data)})
	}
	zw := zip.NewWriter(w)
	for _, p := range parts {
		f, err := zw.Create(p.name)
		if err != nil {
			return err
		}
		if _, err := io.WriteString(f, p.body); err != nil {
			return err
		}
	}
	return zw.Close()
}

// RunProps are the run properties a piece of text carries.
type RunProps struct {
	Bold   bool
	Italic bool
	Strike bool
	Code   bool
}

// Paragraph writes a paragraph in the given style ("" for the normal one) and
// calls fn for its content.
func (d *Doc) Paragraph(style string, fn func()) {
	d.paragraphWith(pStyle(style), fn)
}

// Heading writes a heading; levels outside 1 to 6 are clamped, because
// styles.xml defines exactly those.
func (d *Doc) Heading(level int, fn func()) {
	if level < 1 {
		level = 1
	}
	if level > 6 {
		level = 6
	}
	d.Paragraph("Heading"+strconv.Itoa(level), fn)
}

// NumberedList registers a new numbered list and returns its numbering id.
// Word keeps the counters per id, so a second list with its own id counts from
// one again - sharing one id would continue the first list.
func (d *Doc) NumberedList() int {
	id := 10 + len(d.numLists)
	d.numLists = append(d.numLists, id)
	return id
}

// ListItem writes a list paragraph. numID is 2 for the bullet list or the id a
// NumberedList call returned; level is the nesting depth, clamped to the nine
// levels numbering.xml defines.
func (d *Doc) ListItem(numID, level int, fn func()) {
	if level < 0 {
		level = 0
	}
	if level > 8 {
		level = 8
	}
	d.paragraphWith(`<w:pPr><w:numPr><w:ilvl w:val="`+strconv.Itoa(level)+
		`"/><w:numId w:val="`+strconv.Itoa(numID)+`"/></w:numPr><w:pStyle w:val="ListParagraph"/></w:pPr>`, fn)
}

// CodeLine writes one line of a code block in the Code style.
func (d *Doc) CodeLine(line string) {
	d.Paragraph("Code", func() { d.Run(line, RunProps{}) })
}

// Quote writes an indented paragraph.
func (d *Doc) Quote(fn func()) {
	d.paragraphWith(`<w:pPr><w:pStyle w:val="Quote"/><w:ind w:left="567"/></w:pPr>`, fn)
}

// Rule writes a horizontal line.
func (d *Doc) Rule() {
	d.body.WriteString(`<w:p><w:pPr><w:pBdr><w:bottom w:val="single" w:sz="6" w:space="1" w:color="999999"/></w:pBdr></w:pPr></w:p>`)
}

// Blank writes an empty paragraph. A table has to be followed by one, or Word
// puts the next table straight underneath it.
func (d *Doc) Blank() { d.body.WriteString("<w:p/>") }

// Link writes a clickable hyperlink: the runs of fn, wrapped in w:hyperlink
// with a relationship to target, made visible by the Hyperlink character style.
// An empty target, or one that points inside the document ("#abschnitt"),
// becomes plain text - a target without a part behind it is worse than none.
func (d *Doc) Link(target string, fn func()) {
	if target == "" || strings.HasPrefix(target, "#") {
		fn()
		return
	}
	d.rels = append(d.rels, rel{kind: "hyperlink", target: target})
	id := "rId" + strconv.Itoa(relBase+len(d.rels)-1)
	d.body.WriteString(`<w:hyperlink r:id="` + id + `">`)
	fn()
	d.body.WriteString("</w:hyperlink>")
}

// Run writes one piece of text with its properties.
func (d *Doc) Run(s string, p RunProps) {
	if s == "" {
		return
	}
	d.body.WriteString("<w:r>")
	if p.Bold || p.Italic || p.Strike || p.Code {
		d.body.WriteString("<w:rPr>")
		// The order inside w:rPr is fixed by the schema: rStyle, b, i, strike.
		// A property after a later one is ignored by Word without a word.
		if p.Code {
			d.body.WriteString(`<w:rStyle w:val="CodeChar"/>`)
		}
		if p.Bold {
			d.body.WriteString("<w:b/>")
		}
		if p.Italic {
			d.body.WriteString("<w:i/>")
		}
		if p.Strike {
			d.body.WriteString("<w:strike/>")
		}
		d.body.WriteString("</w:rPr>")
	}
	d.body.WriteString(`<w:t xml:space="preserve">` + Escape(s) + `</w:t></w:r>`)
}

// Break writes a line break inside a paragraph.
func (d *Doc) Break() { d.body.WriteString("<w:r><w:br/></w:r>") }

// paragraphWith writes a paragraph around a prepared pPr block.
func (d *Doc) paragraphWith(ppr string, fn func()) {
	d.body.WriteString("<w:p>")
	d.body.WriteString(ppr)
	fn()
	d.body.WriteString("</w:p>")
}

// pStyle is the pPr of a styled paragraph; an empty style writes no pPr.
func pStyle(name string) string {
	if name == "" {
		return ""
	}
	return `<w:pPr><w:pStyle w:val="` + name + `"/></w:pPr>`
}

// Escape turns text into XML content. A stray ampersand or an angle bracket in
// the source would otherwise end the part.
func Escape(s string) string {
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

// documentXML wraps the body into the main part.
func documentXML(body string) string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"` +
		// r: is what w:hyperlink needs for its r:id; without the declaration the
		// part is invalid and Word calls the file damaged (measured: LibreOffice
		// refused to open the document as soon as one link was in it).
		` xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"` +
		// wp: is the drawing namespace a w:drawing needs; without it Word sees
		// an element it does not know and drops the picture.
		` xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing">` +
		`<w:body>` + body +
		`<w:sectPr><w:pgSz w:w="11906" w:h="16838"/>` +
		`<w:pgMar w:top="1417" w:right="1417" w:bottom="1417" w:left="1417"/>` +
		`</w:sectPr></w:body></w:document>`
}

func contentTypes(images []imagePart, hasFonts bool) string {
	seen := map[string]bool{}
	var b strings.Builder
	b.WriteString(contentTypesHead)
	for _, img := range images {
		if seen[img.ext] {
			continue
		}
		seen[img.ext] = true
		b.WriteString(`<Default Extension="` + img.ext + `" ContentType="image/` + img.ext + `"/>`)
	}
	if hasFonts {
		// An obfuscated font part has its own content type, and the font table
		// needs an override - Word will not open a file without both.
		b.WriteString(`<Default Extension="odttf" ContentType="application/vnd.openxmlformats-officedocument.obfuscatedFont"/>`)
		b.WriteString(`<Override PartName="/word/fontTable.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.fontTable+xml"/>`)
		// The licence notice travels as a text part, and an unknown extension
		// makes Word call the file damaged.
		b.WriteString(`<Default Extension="txt" ContentType="text/plain"/>`)
	}
	b.WriteString(contentTypesTail)
	return b.String()
}

const contentTypesHead = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
	`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
	`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
	`<Default Extension="xml" ContentType="application/xml"/>` +
	`<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>` +
	`<Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/>` +
	`<Override PartName="/word/numbering.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.numbering+xml"/>`

const contentTypesTail = `</Types>`

const packageRels = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
	`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
	`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>` +
	`</Relationships>`

// documentRels has to name the styles, the numbering part and every hyperlink:
// a part that is in the package but in no relationship is invisible to Word,
// and a w:hyperlink whose r:id is missing here is dead.
func documentRels(rels []rel, hasFonts bool) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	b.WriteString(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	b.WriteString(`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>`)
	b.WriteString(`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/numbering" Target="numbering.xml"/>`)
	for i, r := range rels {
		id := ` Id="rId` + strconv.Itoa(relBase+i) + `"`
		switch r.kind {
		case "hyperlink":
			b.WriteString(`<Relationship` + id +
				` Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="` +
				Escape(r.target) + `" TargetMode="External"/>`)
		case "image":
			b.WriteString(`<Relationship` + id +
				` Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="` +
				Escape(r.target) + `"/>`)
		}
	}
	if hasFonts {
		// The font table is a part of the main document; its own relationship
		// part carries the font programs.
		b.WriteString(`<Relationship Id="rId` + strconv.Itoa(relBase+len(rels)) +
			`" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/fontTable" Target="fontTable.xml"/>`)
	}
	b.WriteString(`</Relationships>`)
	return b.String()
}

// stylesXML defines every style the writer names. A w:pStyle that points at a
// style which does not exist leaves the paragraph plain, silently.
func stylesXML(d *Doc) string {
	body, mono := d.bodyFont, d.monoFont
	if body == "" {
		body = "Lora"
	}
	if mono == "" {
		mono = "Go Mono"
	}
	return strings.NewReplacer("Lora", body, "Go Mono", mono).Replace(stylesXMLTemplate)
}

const stylesXMLTemplate = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
	`<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` +
	`<w:docDefaults><w:rPrDefault><w:rPr>` +
	`<w:rFonts w:ascii="Lora" w:hAnsi="Lora" w:cs="Lora"/>` +
	`<w:sz w:val="22"/><w:szCs w:val="22"/><w:lang w:val="de-DE"/>` +
	`</w:rPr></w:rPrDefault><w:pPrDefault><w:pPr><w:spacing w:after="120"/></w:pPr></w:pPrDefault></w:docDefaults>` +
	`<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/></w:style>` +
	headingStyles +
	`<w:style w:type="paragraph" w:styleId="ListParagraph"><w:name w:val="List Paragraph"/><w:basedOn w:val="Normal"/><w:pPr><w:contextualSpacing/></w:pPr></w:style>` +
	`<w:style w:type="paragraph" w:styleId="Code"><w:name w:val="Code"/><w:basedOn w:val="Normal"/><w:rPr><w:rFonts w:ascii="Go Mono" w:hAnsi="Go Mono"/><w:sz w:val="19"/></w:rPr><w:pPr><w:spacing w:after="0"/></w:pPr></w:style>` +
	`<w:style w:type="character" w:styleId="CodeChar"><w:name w:val="Code Char"/><w:rPr><w:rFonts w:ascii="Go Mono" w:hAnsi="Go Mono"/></w:rPr></w:style>` +
	`<w:style w:type="character" w:styleId="Hyperlink"><w:name w:val="Hyperlink"/><w:uiPriority w:val="99"/><w:unhideWhenUsed/><w:rPr><w:color w:val="0563C1"/><w:u w:val="single"/></w:rPr></w:style>` +
	`<w:style w:type="paragraph" w:styleId="Quote"><w:name w:val="Quote"/><w:basedOn w:val="Normal"/><w:rPr><w:i/></w:rPr></w:style>` +
	`<w:style w:type="paragraph" w:styleId="TableHeader"><w:name w:val="Table Header"/><w:basedOn w:val="Normal"/><w:rPr><w:b/></w:rPr><w:pPr><w:spacing w:after="0"/></w:pPr></w:style>` +
	`<w:style w:type="table" w:styleId="TableGrid"><w:name w:val="Table Grid"/></w:style>` +
	`</w:styles>`

// headingStyles writes Heading1 to Heading6, each one smaller than the last.
const headingStyles = `<w:style w:type="paragraph" w:styleId="Heading1"><w:name w:val="heading 1"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:rPr><w:b/><w:sz w:val="32"/></w:rPr></w:style>` +
	`<w:style w:type="paragraph" w:styleId="Heading2"><w:name w:val="heading 2"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:rPr><w:b/><w:sz w:val="28"/></w:rPr></w:style>` +
	`<w:style w:type="paragraph" w:styleId="Heading3"><w:name w:val="heading 3"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:rPr><w:b/><w:sz w:val="26"/></w:rPr></w:style>` +
	`<w:style w:type="paragraph" w:styleId="Heading4"><w:name w:val="heading 4"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:rPr><w:b/><w:i/><w:sz w:val="24"/></w:rPr></w:style>` +
	`<w:style w:type="paragraph" w:styleId="Heading5"><w:name w:val="heading 5"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:rPr><w:b/><w:sz w:val="22"/></w:rPr></w:style>` +
	`<w:style w:type="paragraph" w:styleId="Heading6"><w:name w:val="heading 6"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:rPr><w:b/><w:i/><w:sz w:val="22"/></w:rPr></w:style>`

// numberingXML defines the lists: numId 2 is the bullet list, every numbered
// list gets an id of its own from NumberedList. Every abstractNum has to come
// before the first w:num, or Word reports the numbering part as damaged.
func numberingXML(numLists []int) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<w:numbering xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` +
		`<w:abstractNum w:abstractNumId="0">` + bulletLevels + `</w:abstractNum>` +
		`<w:abstractNum w:abstractNumId="1">` + decimalLevels + `</w:abstractNum>` +
		`<w:num w:numId="2"><w:abstractNumId w:val="0"/></w:num>`)
	for _, id := range numLists {
		b.WriteString(`<w:num w:numId="` + strconv.Itoa(id) + `"><w:abstractNumId w:val="1"/></w:num>`)
	}
	b.WriteString(`</w:numbering>`)
	return b.String()
}

// bulletLevels is nine levels of bullets. The bullet character comes from the
// Symbol font as U+F0B7, which is what Word itself writes.
var bulletLevels = levels(func(i int) string {
	chars := []string{"", "o", "\u25aa"}
	ch := chars[i%3]
	if ch == "" {
		ch = "\uf0b7"
	}
	return `<w:lvl w:ilvl="` + strconv.Itoa(i) + `"><w:start w:val="1"/><w:numFmt w:val="bullet"/>` +
		`<w:lvlText w:val="` + ch + `"/><w:lvlJc w:val="left"/>` +
		`<w:pPr><w:ind w:left="` + strconv.Itoa(720*(i+1)) + `" w:hanging="360"/></w:pPr>` +
		`<w:rPr><w:rFonts w:ascii="Symbol" w:hAnsi="Symbol" w:hint="default"/></w:rPr></w:lvl>`
})

// decimalLevels is nine levels of numbers: 1., then 1.1., then 1.1.1.
var decimalLevels = levels(func(i int) string {
	var text strings.Builder
	for k := 0; k <= i; k++ {
		text.WriteString("%" + strconv.Itoa(k+1) + ".")
	}
	return `<w:lvl w:ilvl="` + strconv.Itoa(i) + `"><w:start w:val="1"/><w:numFmt w:val="decimal"/>` +
		`<w:lvlText w:val="` + text.String() + `"/><w:lvlJc w:val="left"/>` +
		`<w:pPr><w:ind w:left="` + strconv.Itoa(720*(i+1)) + `" w:hanging="360"/></w:pPr></w:lvl>`
})

// levels builds nine level definitions.
func levels(f func(i int) string) string {
	var b strings.Builder
	for i := range 9 {
		b.WriteString(f(i))
	}
	return b.String()
}
