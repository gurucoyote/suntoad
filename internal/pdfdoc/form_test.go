package pdfdoc

// joshua-kpo.2: the PDF path knows the page's controls. It is not writing an
// /AcroForm yet (that is joshua-kpo.4), so what it can be held to is the count
// the build reports and the promise that a page without controls still takes
// the plain path.

import (
	"os"
	"strings"
	"testing"
)

func TestFormProbeCountsItsFields(t *testing.T) {
	dir := t.TempDir()
	out := dir + "/form.pdf"
	stats, _, err := BuildWith("../../testdata/form.html", out, Options{Tagged: true})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	// Eight controls: two text fields, a password, a checkbox, a select, a
	// textarea and two submit buttons. The hidden input is not a field.
	if stats.Fields != 8 {
		t.Errorf("Stats.Fields = %d, want 8", stats.Fields)
	}
	pdf, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read pdf: %v", err)
	}
	if strings.Contains(string(pdf), "/AcroForm") {
		t.Error("the document carries an /AcroForm; the writer is joshua-kpo.4")
	}
}

// A page without controls keeps the path that runs no script at all.
func TestPlainPageRunsNoLiveDocument(t *testing.T) {
	stats, _, err := BuildWith("../../testdata/probe.html", t.TempDir()+"/probe.pdf", Options{Tagged: true})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if stats.Fields != 0 {
		t.Errorf("Stats.Fields = %d on a page without controls", stats.Fields)
	}
}
