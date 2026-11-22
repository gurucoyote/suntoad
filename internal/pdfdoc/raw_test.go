package pdfdoc

// suntoad-54q: pdfkit kept its object model private, so nothing outside could
// add an /AcroForm. The patch in docs/design/patches (applied by
// scripts/apply-pdfkit-patch.sh) opens four doors: raw objects, a catalog
// entry, a page annotation, and the Form role. This test walks through the
// first three - a form dictionary in the catalog, a widget in the page's
// /Annots, a stream referenced from it - and reads them back out of the bytes.
//
// A document that has not run the script fails here at compile time with
// "undefined: pdfkit.NewRawDict", which is the message the README means.

import (
	"bytes"
	"regexp"
	"strings"
	"testing"

	"github.com/go-pdfkit/pdfkit"
)

func TestRawObjectsReachTheFile(t *testing.T) {
	doc := pdfkit.New(pdfkit.Options{Title: "Rohobjekte"})
	page := doc.AddPage(pdfkit.NewPageSize(200, 200))

	// The catalog gains a key the writer does not know.
	field := pdfkit.NewRawDict()
	field.Set("T", pdfkit.RawText("Name"))
	field.Set("FT", pdfkit.RawName("Tx"))
	field.Set("V", pdfkit.RawText("Anna"))
	fields := pdfkit.NewRawArray()
	fields.Append(field)
	acro := pdfkit.NewRawDict()
	acro.Set("Fields", fields)
	acro.Set("NeedAppearances", true)
	doc.SetCatalogEntry("AcroForm", acro)

	// A widget, with an appearance stream the caller built: a stream has to be
	// registered, because it is written as its own indirect object.
	appearance := pdfkit.NewRawStream([]byte("q 1 0 0 rg 0 0 10 10 re f Q\n"))
	appearance.SetDict("Type", pdfkit.RawName("XObject"))
	appearance.SetDict("Subtype", pdfkit.RawName("Form"))
	appearance.SetDict("BBox", []any{0.0, 0.0, 110.0, 20.0})
	ref := doc.AddRawObject(appearance)
	ap := pdfkit.NewRawDict()
	ap.Set("N", ref)

	widget := pdfkit.NewRawDict()
	widget.Set("Type", pdfkit.RawName("Annot"))
	widget.Set("Subtype", pdfkit.RawName("Widget"))
	widget.Set("Rect", []any{10.0, 10.0, 120.0, 30.0})
	widget.Set("T", pdfkit.RawText("Name"))
	widget.Set("FT", pdfkit.RawName("Tx"))
	widget.Set("AP", ap)
	page.AddRawAnnotation(widget)

	var buf bytes.Buffer
	if err := doc.Write(&buf); err != nil {
		t.Fatalf("write: %v", err)
	}
	pdf := buf.String()

	// The catalog entry, as its own indirect object.
	if !regexp.MustCompile(`/AcroForm \d+ 0 R`).MatchString(pdf) {
		t.Error("no /AcroForm reference in the catalog")
	}
	if !strings.Contains(pdf, "/Fields [<</T (Name) /FT /Tx /V (Anna)>>]") {
		t.Error("the field dictionary is not in the file")
	}
	// The annotation, with the page filled in by the writer and the appearance
	// resolved to a real object number - a stream written in place would be
	// invalid, and "0 0 R" is what an unresolved reference looks like.
	if !strings.Contains(pdf, "/Subtype /Widget") {
		t.Error("no widget in the page's annotations")
	}
	if regexp.MustCompile(`/AP <</N 0 0 R>>`).MatchString(pdf) {
		t.Error("the appearance reference was never resolved")
	}
	if !regexp.MustCompile(`/AP <</N \d+ 0 R>>`).MatchString(pdf) {
		t.Error("the appearance is not referenced")
	}
	if !regexp.MustCompile(`/P \d+ 0 R`).MatchString(pdf) {
		t.Error("the widget carries no page reference")
	}
	if !strings.Contains(pdf, "/Subtype /Form /BBox [0 0 110 20]") {
		t.Error("the appearance stream is missing")
	}
}

// TestRawObjectsStayOutOfAnUnpatchedDocument is the negative control of the
// test above in a cheap form: a document where nobody calls the new functions
// keeps its catalog as it was.
func TestRawObjectsStayOutOfAnUnpatchedDocument(t *testing.T) {
	doc := pdfkit.New(pdfkit.Options{Title: "Ohne"})
	doc.AddPage(pdfkit.NewPageSize(100, 100))
	var buf bytes.Buffer
	if err := doc.Write(&buf); err != nil {
		t.Fatalf("write: %v", err)
	}
	for _, unwanted := range []string{"/AcroForm", "/Parent 0 0 R", "/Annots"} {
		if strings.Contains(buf.String(), unwanted) {
			t.Errorf("a plain document carries %q", unwanted)
		}
	}
}
