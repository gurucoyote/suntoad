package pdfdoc

// AcroForm: the page's controls become fields a reader can fill (joshua-kpo.4,
// stage 1). Stage 1 means /NeedAppearances - the viewer draws a text field's
// value itself -, so the writer only has to get the field tree, the widgets and
// the values right. The appearances the reader draws for itself are stage 2
// (joshua-cfa); a checkbox is the exception and carries its two states already,
// because a box nobody can see ticked is not a box.
//
// What is written, per field:
//
//	/AcroForm  /Fields [...], /DA, /DR (the two standard fonts), /NeedAppearances true
//	field      /T name, /FT type, /Ff flags, /V value, /Kids [widget]
//	widget     /Type /Annot /Subtype /Widget, /Rect, /P (filled in by the writer)
//
// Buttons that only act (submit, reset, button) are left out: printing a page
// does not post a form, and a push button in a PDF would be a promise the file
// cannot keep. A file input is left out for the same reason - a PDF cannot
// upload.

import (
	"fmt"

	"github.com/go-pdfkit/pdfkit"

	"joshua/textlayer"
)

// Field flags (ISO 32000-1, Table 227), the ones this writer sets.
const (
	ffReadOnly  = 1 << 0
	ffMultiline = 1 << 12
	ffPassword  = 1 << 13
	ffNoToggle  = 1 << 14
	ffRadio     = 1 << 15
	ffPush      = 1 << 16
	ffCombo     = 1 << 17
)

// addAcroForm turns the page's fields into an /AcroForm and one widget per
// field on the page that shows it. It returns how many fields reached the file.
func addAcroForm(doc *pdfkit.Document, pages []pageTarget, fields []textlayer.Field, pageH, scale float64, tagged bool) int {
	if len(fields) == 0 || len(pages) == 0 {
		return 0
	}

	// The two standard fonts: Helvetica for what the viewer draws, ZapfDingbats
	// for a tick. Both are part of every reader, so nothing is embedded.
	helv := pdfkit.NewRawDict()
	helv.Set("Type", pdfkit.RawName("Font"))
	helv.Set("Subtype", pdfkit.RawName("Type1"))
	helv.Set("BaseFont", pdfkit.RawName("Helvetica"))
	helvRef := doc.AddRawObject(helv)

	zadb := pdfkit.NewRawDict()
	zadb.Set("Type", pdfkit.RawName("Font"))
	zadb.Set("Subtype", pdfkit.RawName("Type1"))
	zadb.Set("BaseFont", pdfkit.RawName("ZapfDingbats"))
	zadbRef := doc.AddRawObject(zadb)

	fonts := pdfkit.NewRawDict()
	fonts.Set("Helv", helvRef)
	fonts.Set("ZaDb", zadbRef)
	dr := pdfkit.NewRawDict()
	dr.Set("Font", fonts)

	// A tagged document names each field in its structure tree: PDF/UA asks the
	// widget to sit inside a Form element (7.18.4-1) and the field to carry a
	// description (7.18.1-3), which is what /TU and the element's /Alt are.
	var structRoot *pdfkit.StructElem
	if tagged {
		structRoot = doc.Structure()
	}

	used := map[string]int{}
	var fieldObjs []any
	for _, f := range fields {
		ft, ff, ok := fieldType(f)
		if !ok {
			continue
		}
		pg, rect, ok := fieldPlacement(pages, f, pageH, scale)
		if !ok {
			continue
		}
		name := uniqueName(f, used)

		// A box needs its two appearances: without them a viewer has nothing
		// to draw when the state changes. Text fields get theirs from
		// /NeedAppearances (stage 2 draws them instead).
		var ap *pdfkit.RawObject
		if ft == "Btn" {
			ap = checkboxAppearance(doc, rect, zadbRef, f.Checked)
		}

		// Field and widget are one object: a field with a single widget is
		// written that way by every writer, and it keeps /Fields and /Annots
		// pointed at the same thing.
		field := pdfkit.NewRawDict()
		field.Set("Type", pdfkit.RawName("Annot"))
		field.Set("Subtype", pdfkit.RawName("Widget"))
		field.Set("T", pdfkit.RawText(name))
		field.Set("FT", pdfkit.RawName(ft))
		if ff != 0 {
			field.Set("Ff", ff)
		}
		field.Set("F", 4)
		// /TU is the tool tip a reader announces; the label is the best name a
		// printed form has for its field.
		if f.Label != "" {
			field.Set("TU", pdfkit.RawText(f.Label))
		}
		field.Set("Rect", []any{rect.X, rect.Y, rect.X + rect.Width, rect.Y + rect.Height})
		if v := fieldValue(f); v != "" || ft == "Btn" {
			field.Set("V", pdfkit.RawText(v))
		}
		if ap != nil {
			field.Set("AP", ap)
			field.Set("AS", pdfkit.RawName(fieldValue(f)))
		}

		fieldRef := pg.page.AddRawAnnotation(field)
		if structRoot != nil {
			elem := structRoot.Add(pdfkit.StructForm)
			elem.Title = name
			elem.Alt = f.Label
			pg.page.TagRawAnnotation(elem, field)
		}
		fieldObjs = append(fieldObjs, fieldRef)
	}

	if len(fieldObjs) == 0 {
		return 0
	}
	acro := pdfkit.NewRawDict()
	list := pdfkit.NewRawArray()
	for _, f := range fieldObjs {
		list.Append(f)
	}
	acro.Set("Fields", list)
	acro.Set("NeedAppearances", true)
	acro.Set("DA", pdfkit.RawText("/Helv 0 Tf 0 g"))
	acro.Set("DR", dr)
	doc.SetCatalogEntry("AcroForm", acro)
	return len(fieldObjs)
}

// fieldType maps a control to a PDF field type and its flags.
func fieldType(f textlayer.Field) (ft string, ff int, ok bool) {
	switch f.Kind {
	case "text", "search", "email", "tel", "url", "number", "date":
		return "Tx", 0, true
	case "password":
		return "Tx", ffPassword, true
	case "textarea":
		return "Tx", ffMultiline, true
	case "select":
		return "Ch", ffCombo, true
	case "checkbox":
		return "Btn", 0, true
	case "radio":
		return "Btn", ffRadio | ffNoToggle, true
	}
	// submit, reset, button, file, image: no field.
	return "", 0, false
}

// fieldValue is what the field shows, in the shape the PDF wants it.
func fieldValue(f textlayer.Field) string {
	switch f.Kind {
	case "checkbox", "radio":
		if f.Checked {
			return "Yes"
		}
		return "Off"
	}
	return f.Value
}

// uniqueName keeps field names distinct: two controls called "name" would be
// one field to a reader, and the second would silently overwrite the first.
func uniqueName(f textlayer.Field, used map[string]int) string {
	name := f.Name
	if name == "" {
		name = "Feld"
	}
	n := used[name]
	used[name] = n + 1
	if n == 0 {
		return name
	}
	return fmt.Sprintf("%s_%d", name, n+1)
}

// fieldPlacement finds the page a field sits on and its rectangle in points.
// A field that straddles a page break is put on the page its top lies on -
// unlike a link, a widget cannot be split.
func fieldPlacement(pages []pageTarget, f textlayer.Field, pageH, scale float64) (pageTarget, pdfkit.Rect, bool) {
	x0, y0, x1 := f.Rect.X, f.Rect.Y, f.Rect.X+f.Rect.W
	y1 := f.Rect.Y + f.Rect.H
	if x1 <= x0 || y1 <= y0 {
		return pageTarget{}, pdfkit.Rect{}, false
	}
	for _, pg := range pages {
		if y0 < pg.top || y0 >= pg.bottom {
			continue
		}
		if y1 > pg.bottom {
			y1 = pg.bottom
		}
		return pg, pdfkit.Rect{
			X:      x0 * scale,
			Y:      pageH - (y1-pg.top)*scale,
			Width:  (x1 - x0) * scale,
			Height: (y1 - y0) * scale,
		}, true
	}
	return pageTarget{}, pdfkit.Rect{}, false
}

// checkboxAppearance draws a box with a tick in it: two states, /Off (the empty
// box) and /Yes (the box with a ZapfDingbats tick), which is what /V names.
func checkboxAppearance(doc *pdfkit.Document, r pdfkit.Rect, zadb pdfkit.RawRef, checked bool) *pdfkit.RawObject {
	box := fmt.Sprintf("q 0.5 w 0 0 %.2f %.2f re S Q\n", r.Width, r.Height)
	tick := fmt.Sprintf("BT /ZaDb %.2f Tf 0 g %.2f %.2f Td (4) Tj ET\n",
		r.Height*0.8, r.Width*0.18, r.Height*0.15)

	res := pdfkit.NewRawDict()
	font := pdfkit.NewRawDict()
	font.Set("ZaDb", zadb)
	res.Set("Font", font)

	off := pdfkit.NewRawStream([]byte(box))
	off.SetDict("Type", pdfkit.RawName("XObject"))
	off.SetDict("Subtype", pdfkit.RawName("Form"))
	off.SetDict("BBox", []any{0.0, 0.0, r.Width, r.Height})
	off.SetDict("Resources", res)
	offRef := doc.AddRawObject(off)

	on := pdfkit.NewRawStream([]byte(box + tick))
	on.SetDict("Type", pdfkit.RawName("XObject"))
	on.SetDict("Subtype", pdfkit.RawName("Form"))
	on.SetDict("BBox", []any{0.0, 0.0, r.Width, r.Height})
	on.SetDict("Resources", res)
	onRef := doc.AddRawObject(on)

	states := pdfkit.NewRawDict()
	states.Set("Off", offRef)
	states.Set("Yes", onRef)

	// /AP << /N << /Off ... /Yes ... >> /D << ... >> >>: the normal appearance
	// is the dictionary of states, the down appearance the same, and /AS says
	// which one is current.
	out := pdfkit.NewRawDict()
	out.Set("N", states)
	out.Set("D", states)
	return out
}
