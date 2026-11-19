package docx

import (
	"bytes"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"strconv"
)

// EMU is the unit Word measures lengths in: 914400 to the inch, so 9525 to the
// CSS pixel at 96 dpi.
const emuPerPx = 9525

// contentWidthEMU is how wide a picture may be: the A4 page minus its margins,
// the same numbers the section properties use.
const contentWidthEMU = (11906 - 1417*2) * 635 // 1 twip = 635 EMU

// imageExt returns the file extension a picture is stored under, or "" when the
// format is one Word cannot show. Decoding tells the truth about the bytes; the
// name in the URL often does not.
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

// Drawing writes an image as a run, for the paragraph the caller is writing.
// The bytes are checked, not the URL: what Word cannot decode is not embedded,
// and the caller falls back to the description. The size comes from the picture
// itself, capped to the width of the page's text area, so a wide photo does not
// run off the paper.
//
// It writes a run and no paragraph: a w:drawing inside a w:p that is already
// open is a nested paragraph, which Word and LibreOffice refuse to show
// (measured 2026-11-19: pictures vanished from the page after the export).
func (d *Doc) Drawing(data []byte, alt string) bool {
	ext := imageExt(data)
	if ext == "" {
		return false
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return false
	}
	name := "media/bild" + strconv.Itoa(len(d.images)+1) + "." + ext
	d.images = append(d.images, imagePart{name: name, data: data, ext: ext})
	d.rels = append(d.rels, rel{kind: "image", target: name})
	id := "rId" + strconv.Itoa(relBase+len(d.rels)-1)

	wEmu := int64(cfg.Width) * emuPerPx
	hEmu := int64(cfg.Height) * emuPerPx
	if wEmu > contentWidthEMU {
		hEmu = hEmu * contentWidthEMU / wEmu
		wEmu = contentWidthEMU
	}
	if alt == "" {
		alt = "Bild"
	}
	d.body.WriteString(`<w:r><w:drawing><wp:inline distT="0" distB="0" distL="0" distR="0">` +
		`<wp:extent cx="` + strconv.FormatInt(wEmu, 10) + `" cy="` + strconv.FormatInt(hEmu, 10) + `"/>` +
		`<wp:docPr id="` + strconv.Itoa(len(d.images)) + `" name="Bild` + strconv.Itoa(len(d.images)) +
		`" descr="` + Escape(alt) + `"/>` +
		`<a:graphic xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">` +
		`<a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture">` +
		`<pic:pic xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture">` +
		`<pic:nvPicPr><pic:cNvPr id="` + strconv.Itoa(len(d.images)) + `" name="Bild` + strconv.Itoa(len(d.images)) +
		`" descr="` + Escape(alt) + `"/><pic:cNvPicPr/></pic:nvPicPr>` +
		`<pic:blipFill><a:blip r:embed="` + id + `"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill>` +
		`<pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="` + strconv.FormatInt(wEmu, 10) + `" cy="` + strconv.FormatInt(hEmu, 10) + `"/>` +
		`</a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr>` +
		`</pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing></w:r>`)
	return true
}
