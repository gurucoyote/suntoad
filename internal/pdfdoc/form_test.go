package pdfdoc

// joshua-kpo.2: the PDF path knows the page's controls. It is not writing an
// /AcroForm yet (that is joshua-kpo.4), so what it can be held to is the count
// the build reports and the promise that a page without controls still takes
// the plain path.

import (
	"os"
	"path/filepath"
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
