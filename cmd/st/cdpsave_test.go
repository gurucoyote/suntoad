package main

import (
	"archive/zip"
	"bytes"
	"io"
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
// name, freed of what a file name cannot hold. The naming itself lives in
// docout (its own test), this one proves the save uses it.
func TestSaveNamesTheFileAfterThePage(t *testing.T) {
	src := &fakeSource{title: "Feuilleton: Kultur", url: "https://x.test/a", html: "<html><body><p>Text</p></body></html>"}
	r := newTestReader(t, src)
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(wd)
	r.command("saveHtml")
	want := filepath.Join(dir, "Feuilleton- Kultur.html")
	if _, err := os.Stat(want); err != nil {
		t.Fatalf("the file is not at %s (Meldung: %q)", want, r.msg)
	}
}

// TestSaveDOCXBuildsAWordDocument: :saveDocx makes a .docx out of the live page
// - a ZIP whose word/document.xml carries the text.
func TestSaveDOCXBuildsAWordDocument(t *testing.T) {
	src := &fakeSource{title: "Probe", url: "https://x.test/seite", html: `<!doctype html>
<html lang="de"><head><title>Probe</title></head>
<body><h1>Ein Kapitel</h1><p>Ein Absatz mit <a href="https://example.com/">Verweis</a>.</p></body></html>`}
	r := newTestReader(t, src)
	path := filepath.Join(t.TempDir(), "probe.docx")
	r.command("saveDocx " + path)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (Meldung: %q)", err, r.msg)
	}
	if len(data) < 500 || data[0] != 'P' || data[1] != 'K' {
		t.Fatalf("no ZIP: %d bytes, first %q", len(data), data[:2])
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var doc string
	for _, f := range zr.File {
		if f.Name != "word/document.xml" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		rc.Close()
		doc = string(b)
	}
	if !strings.Contains(doc, "Ein Kapitel") || !strings.Contains(doc, "Ein Absatz mit") {
		t.Fatalf("the document holds %q", doc[:min(len(doc), 200)])
	}
}
