package pdfdoc

// suntoad-kpo.2: the PDF path knows the page's controls. It is not writing an
// /AcroForm yet (that is suntoad-kpo.4), so what it can be held to is the count
// the build reports and the promise that a page without controls still takes
// the plain path.

import (
	"os"
	"path/filepath"
	"regexp"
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
	// textarea and two submit buttons. The hidden input is not a control, and
	// the two submit buttons are controls but no fields - printing a page does
	// not post a form.
	if stats.Controls != 8 {
		t.Errorf("Stats.Controls = %d, want 8", stats.Controls)
	}
	if stats.Fields != 6 {
		t.Errorf("Stats.Fields = %d, want 6", stats.Fields)
	}
	pdf, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read pdf: %v", err)
	}
	text := string(pdf)
	for _, want := range []string{
		"/AcroForm",
		"/NeedAppearances false", // the appearance is the writer's (suntoad-cfa)
		"/DA (/F1 10.0 Tf 0 g)",  // the appearance is drawn in the embedded face
		"/TU (Suchbegriff)",      // the label a reader announces (7.18.1-3)
		"/Subtype /Widget",
		"/FT /Tx", // two text fields and a password
		"/FT /Btn",
		"/FT /Ch",
		"/AS /Yes",    // the checked box says which state it is in
		"/ParentTree", // the widget's /StructParent has to resolve
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the PDF carries no %q", want)
		}
	}
	// One widget per field, and each of them a kid of a Form element with an
	// object reference (PDF/UA 7.18.4-1) that the parent tree can resolve.
	for _, want := range []string{"/S /Form", "/Type /OBJR"} {
		if got := strings.Count(text, want); got != 6 {
			t.Errorf("%d x %q, want 6 (one per field)", got, want)
		}
	}
	// "/StructParents" is the page's key and must not be counted in.
	if got := len(regexp.MustCompile(`/StructParent \d`).FindAllString(text, -1)); got != 6 {
		t.Errorf("%d widgets carry a /StructParent, want 6", got)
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

// A page that builds its fields with a script is measured too: the live pass
// runs the script, so the widgets exist even though the printed page keeps
// whatever the layout pass drew from the same source.
func TestScriptBuiltFieldsAreMeasured(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "js.html")
	const page = `<!doctype html><html lang="de"><head><meta charset="utf-8"><title>Skript</title></head>
<body><div id="platz"></div><script>
var d = document.getElementById("platz");
var i = document.createElement("input"); i.id = "mail"; i.name = "mail"; i.type = "email";
var k = document.createElement("input"); k.id = "ja"; k.name = "ja"; k.type = "checkbox";
d.appendChild(i); d.appendChild(k);
</script></body></html>`
	if err := os.WriteFile(src, []byte(page), 0o644); err != nil {
		t.Fatalf("write page: %v", err)
	}
	stats, _, err := BuildWith(src, filepath.Join(dir, "js.pdf"), Options{Tagged: true})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if stats.Fields != 2 {
		t.Errorf("Stats.Fields = %d, want the two fields the script built", stats.Fields)
	}
}
