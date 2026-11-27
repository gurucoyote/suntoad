package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSaveHTMLWritesThePageSource: :saveHtml writes what the page is now.
func TestSaveHTMLWritesThePageSource(t *testing.T) {
	src := &fakeSource{title: "Probe", url: "https://x.test/seite",
		html: "<!doctype html><html><body><h1>Titel</h1></body></html>"}
	r := newTestReader(t, src)
	path := filepath.Join(t.TempDir(), "seite.html")
	r.command("saveHtml " + path)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "<h1>Titel</h1>") {
		t.Fatalf("the file holds %q", data)
	}
}

// TestSavePDFBuildsATaggedDocument: :savePdf makes a PDF out of the page, with
// the structure tree from internal/pdfdoc - the same builder html2pdf uses.
func TestSavePDFBuildsATaggedDocument(t *testing.T) {
	src := &fakeSource{title: "Probe", url: "https://x.test/seite", html: `<!doctype html>
<html lang="de"><head><title>Probe</title></head>
<body><h1>Ein Kapitel</h1><p>Ein Absatz mit <a href="https://example.com/">Verweis</a>.</p>
<h2>Ein Unterkapitel</h2><p>Noch ein Absatz.</p></body></html>`}
	r := newTestReader(t, src)
	path := filepath.Join(t.TempDir(), "probe.pdf")
	r.command("savePdf " + path)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (Meldung: %q)", err, r.msg)
	}
	if len(data) < 1000 {
		t.Fatalf("the PDF is %d bytes", len(data))
	}
	if !strings.Contains(string(data), "/StructTreeRoot") {
		t.Fatal("the PDF carries no structure tree")
	}
	if !strings.Contains(r.msg, "getaggt") {
		t.Fatalf("the message is %q", r.msg)
	}
}

// TestSaveNamesTheFileAfterThePage: without a name, the title becomes the file
// name, freed of what a file name cannot hold.
func TestSaveNamesTheFileAfterThePage(t *testing.T) {
	if got := docName("Feuilleton: Kultur / Wissen?", "https://x.test/a", ".pdf"); got != "Feuilleton- Kultur - Wissen-.pdf" {
		t.Fatalf("the name is %q", got)
	}
	if got := docName("", "https://de.wikipedia.org/wiki/Feuilleton", ".pdf"); got != "Feuilleton.pdf" {
		t.Fatalf("the name from the address is %q", got)
	}
}
