package docx

import (
	"strconv"
	"strings"

	"github.com/gurucoyote/suntoad/internal/webfonts"
)

// Embedded fonts. A .docx that says font-family "Lora" only looks like the
// page when the reader's machine has Lora installed; with the program inside
// the file it looks the same everywhere. OOXML stores a font as a part
// (word/fonts/fontN.odttf) that has to be obfuscated: the first 32 bytes are
// XORed with a key derived from a GUID, and the same GUID is written next to
// the relationship in fontTable.xml. Without the obfuscation a reader refuses
// the part, with it the file is still readable by every viewer.
//
// The font parts hang off the fontTable part, not off the document: their
// relationships live in word/_rels/fontTable.xml.rels, and that is where the
// r:id of w:embedRegular resolves.

// fontPart is one embedded font program.
type fontPart struct {
	name   string // "fonts/font1.odttf", relative to word/
	family string // "Lora"
	style  webfonts.Style
	guid   string
	data   []byte
}

// EmbedFonts puts the font programs into the document. It is the host's
// decision, not the walker's: a book with fonts is noticeably bigger, and a
// caller may prefer a small file.
func (d *Doc) EmbedFonts(families ...webfonts.Family) {
	if len(families) == 0 {
		families = webfonts.Book()
	}
	// Kept for the notice file: the terms are read out of these programs.
	d.families = families
	for _, fam := range families {
		if fam.Name != "" {
			if len(d.fontFamilies) == 0 {
				d.bodyFont = fam.Name
			} else {
				d.monoFont = fam.Name
			}
			d.fontFamilies = append(d.fontFamilies, fam.Name)
		}
		for _, f := range fam.Faces {
			d.fonts = append(d.fonts, fontPart{
				name:   "fonts/font" + strconv.Itoa(len(d.fonts)+1) + ".odttf",
				family: f.Family,
				style:  f.Style,
				guid:   fontGUID(len(d.fonts) + 1),
				data:   obfuscate(f.TTF, fontGUID(len(d.fonts)+1)),
			})
		}
	}
}

// fontGUID is the key a reader needs to deobfuscate the part. Any GUID works;
// it is generated from a fixed pattern so the output is reproducible.
func fontGUID(n int) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	b.WriteByte('{')
	seed := uint32(0x4A4F5348) + uint32(n)*0x9E3779B9 // "JOSH"
	for i := range 32 {
		seed = seed*1664525 + 1013904223
		b.WriteByte(hex[(seed>>16)&0xF])
		if i == 7 || i == 11 || i == 15 || i == 19 {
			b.WriteByte('-')
		}
	}
	b.WriteByte('}')
	return b.String()
}

// obfuscate is the ECMA-376 font obfuscation: take the GUID's 32 hex digits as
// 16 bytes, reverse their order, and XOR the first 32 bytes of the program with
// that key twice.
func obfuscate(ttf []byte, guid string) []byte {
	key := guidKey(guid)
	if len(key) != 16 || len(ttf) < 32 {
		return ttf
	}
	out := make([]byte, len(ttf))
	copy(out, ttf)
	for i := range 32 {
		out[i] ^= key[i%16]
	}
	return out
}

// deobfuscate is the same operation: XOR is its own inverse. It exists so the
// tests can prove the stored bytes are the font again.
func deobfuscate(data []byte, guid string) []byte { return obfuscate(data, guid) }

// guidKey turns "{AABBCCDD-...}" into the 16 key bytes: hex pairs in order,
// then reversed.
func guidKey(guid string) []byte {
	s := strings.Map(func(r rune) rune {
		switch r {
		case '{', '}', '-':
			return -1
		}
		return r
	}, guid)
	if len(s) != 32 {
		return nil
	}
	key := make([]byte, 16)
	for i := range 16 {
		hi := unhex(s[2*i])
		lo := unhex(s[2*i+1])
		if hi < 0 || lo < 0 {
			return nil
		}
		key[i] = byte(hi<<4 | lo)
	}
	for i, j := 0, len(key)-1; i < j; i, j = i+1, j-1 {
		key[i], key[j] = key[j], key[i]
	}
	return key
}

func unhex(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}

// noticeFile is the text that travels next to the embedded programs: the terms
// come from the fonts themselves, so the document can be passed on without
// guessing what the recipient may do with it.
func (d *Doc) noticeFile() string {
	return webfonts.NoticeFile(d.families)
}

// fontTableXML lists the embedded families with the relationship of every face.
func fontTableXML(d *Doc) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<w:fonts xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"` +
		` xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">`)
	// A family with no embed entry is still listed: readers like a complete
	// table, and Word writes the standard families before the embedded ones.
	names := d.fontFamilies
	if len(names) == 0 {
		names = []string{"Lora", "Go Mono"}
	}
	for i, name := range names {
		family, pitch := "roman", "variable"
		if i > 0 {
			family, pitch = "modern", "fixed"
		}
		fam := struct{ name, family, pitch string }{name, family, pitch}
		b.WriteString(`<w:font w:name="` + fam.name + `"><w:family w:val="` + fam.family + `"/>` +
			`<w:pitch w:val="` + fam.pitch + `"/>`)
		for _, f := range d.fonts {
			if f.family != fam.name {
				continue
			}
			tag, id := embedTag(f.style, indexOf(d.fonts, f.name))
			if tag == "" {
				continue
			}
			b.WriteString(`<` + tag + ` r:id="` + id + `" w:fontKey="` + f.guid + `"/>`)
		}
		b.WriteString(`</w:font>`)
	}
	b.WriteString(`</w:fonts>`)
	return b.String()
}

// embedTag is the element for a face and the relationship id it hangs on. The
// ids run in the order the faces were added, which is the order fontRelsXML
// writes them in.
func embedTag(s webfonts.Style, idx int) (string, string) {
	id := "rId" + strconv.Itoa(idx+1)
	switch s {
	case webfonts.Regular:
		return "w:embedRegular", id
	case webfonts.Bold:
		return "w:embedBold", id
	case webfonts.Italic:
		return "w:embedItalic", id
	case webfonts.BoldItalic:
		return "w:embedBoldItalic", id
	}
	return "", ""
}

// indexOf finds a font's position, which is also its relationship number.
func indexOf(fonts []fontPart, name string) int {
	for i, f := range fonts {
		if f.name == name {
			return i
		}
	}
	return 0
}

// fontRelsXML is the relationship part of fontTable.xml: one entry per face.
func fontRelsXML(d *Doc) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	for i, f := range d.fonts {
		b.WriteString(`<Relationship Id="rId` + strconv.Itoa(i+1) +
			`" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/font" Target="` +
			Escape(f.name) + `"/>`)
	}
	b.WriteString(`</Relationships>`)
	return b.String()
}
