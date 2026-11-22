package pdfdoc

// suntoad-05f.4: veraPDF is the witness. It named one thing missing for PDF/UA-1
// on the probe document - the XMP metadata stream (rule 7.1-8) - and everything
// else was already in place. This is the part of that report a test can hold:
// the stream exists, names the title, and carries the pdfuaid identification.

import (
	"os"
	"strings"
	"testing"
)

// probePage is testdata/probe.html as a string, for the tests that build a
// document through buildWith instead of the file itself.
func probePage(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("../../testdata/probe.html")
	if err != nil {
		t.Fatalf("read probe: %v", err)
	}
	return string(b)
}

// readFileOf returns a built PDF as text; it is uncompressed, so the structure
// and the metadata can be read without a PDF library.
func readFileOf(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(b)
}

// TestPDFUALeavesAWitness checks the claim's ingredients in the bytes: the
// metadata stream with /Type /Metadata and /Subtype /XML, the title in the XMP
// packet, and pdfuaid:part 1. Without them veraPDF refuses the document.
func TestPDFUALeavesAWitness(t *testing.T) {
	out := buildWith(t, probePage(t), Options{Tagged: true, PDFUA: true})
	pdf := readFileOf(t, out)
	for _, want := range []string{
		"/Type /Metadata",
		"/Subtype /XML",
		"pdfuaid:part>1<",
		"<dc:title>",
		"Getaggte PDF Probe",
		"/StructTreeRoot",
		"/Lang (de)",
	} {
		if !strings.Contains(pdf, want) {
			t.Errorf("PDF/UA claim lacks %q", want)
		}
	}
}

// TestPDFUAWithoutTaggingIsRefused: a PDF/UA claim on an untagged document would
// be a lie, so the option must not produce a metadata stream. This is also the
// negative control for the test above.
func TestPDFUAWithoutTaggingIsRefused(t *testing.T) {
	out := buildWith(t, probePage(t), Options{Tagged: false, PDFUA: true})
	pdf := readFileOf(t, out)
	for _, unwanted := range []string{"/Type /Metadata", "pdfuaid:part"} {
		if strings.Contains(pdf, unwanted) {
			t.Errorf("untagged PDF carries %q", unwanted)
		}
	}
}

// TestNoMetadataWithoutTheClaim: the metadata stream is the claim, not a default.
// A document that does not ask for PDF/UA stays as it was.
func TestNoMetadataWithoutTheClaim(t *testing.T) {
	out := buildWith(t, probePage(t), Options{Tagged: true})
	pdf := readFileOf(t, out)
	if strings.Contains(pdf, "pdfuaid:part") {
		t.Error("tagged PDF claims PDF/UA although nobody asked for it")
	}
}
