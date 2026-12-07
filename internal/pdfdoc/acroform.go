package pdfdoc

// AcroForm: the page's controls become fields a reader can fill (suntoad-kpo.4,
// stage 1). Stage 1 means /NeedAppearances - the viewer draws a text field's
// value itself -, so the writer only has to get the field tree, the widgets and
// the values right. The appearances the reader draws for itself are stage 2
// (suntoad-cfa); a checkbox is the exception and carries its two states already,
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

	"github.com/gurucoyote/suntoad/textlayer"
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

	// One embedded face for every field, the body's own (suntoad-cfa): the
	// standard-14 fonts would have left the file outside PDF/UA, because they
	// cannot be embedded and carry no ToUnicode map.
	face, err := newFormFont(doc)
	if err != nil {
		return 0
	}
	fonts := pdfkit.NewRawDict()
	fonts.Set(face.name, face.ref)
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

		// Every field carries its own appearance now, so no reader has to
		// invent one. A box needs both of its states, or toggling would show
		// nothing.
		var ap *pdfkit.RawObject
		if ft == "Btn" {
			off := fieldAppearance(doc, face, withChecked(f, false), rect.Width, rect.Height)
			on := fieldAppearance(doc, face, withChecked(f, true), rect.Width, rect.Height)
			offRef := doc.AddRawObject(off)
			onRef := doc.AddRawObject(on)
			states := pdfkit.NewRawDict()
			states.Set("Off", offRef)
			states.Set("Yes", onRef)
			ap = pdfkit.NewRawDict()
			ap.Set("N", states)
			ap.Set("D", states)
		} else {
			// A stream is never written inline: it is its own object and the
			// widget only refers to it (docs/messungen.md, the pdfkit patch).
			apRef := doc.AddRawObject(fieldAppearance(doc, face, f, rect.Width, rect.Height))
			ap = pdfkit.NewRawDict()
			ap.Set("N", apRef)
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
			// /AS names the state of a BUTTON; on a text field it means
			// nothing and a reader may take it as damage.
			if ft == "Btn" {
				field.Set("AS", pdfkit.RawName(fieldValue(f)))
			}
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
	// false, not true: the appearances are ours. PDF/UA asks for exactly that,
	// and a reader that redraws the value itself would ignore the font we
	// embedded.
	acro.Set("NeedAppearances", false)
	acro.Set("DA", pdfkit.RawText(fmt.Sprintf("/%s %.1f Tf 0 g", face.name, fieldFontSize)))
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

// withChecked is the field as it looks in that state: the appearance of a box
// is drawn twice, once per state.
func withChecked(f textlayer.Field, checked bool) textlayer.Field {
	f.Checked = checked
	return f
}
