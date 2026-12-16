package mailnotes

import (
	"strings"
	"testing"

	"github.com/gurucoyote/suntoad/internal/doc"
)

func TestFromDocumentKeepsHeadingsAndSimpleHTML(t *testing.T) {
	d := doc.Document{
		Title: "Seitentitel",
		Base:  "https://example.org/dir/page.html",
		HTML: []byte(`<!doctype html><html><head><title>Seitentitel</title>` +
			`<style>.x{color:red}</style><script>alert(1)</script></head><body>` +
			`<h1>Überschrift</h1><p>Text <strong>fett</strong>, <em>kursiv</em>, ` +
			`<u>unterstrichen</u> und <a href="../ziel">Link</a>.</p>` +
			`<ul><li>eins</li></ul><blockquote>Zitat</blockquote>` +
			`<p><a href="javascript:alert(1)">Klick</a></p></body></html>`),
	}
	got, err := FromDocument(d, "", "")
	if err != nil {
		t.Fatalf("FromDocument: %v", err)
	}
	if got.Title != "Seitentitel" || got.UsedTextFallback || got.Tables != 0 || got.Images != 0 {
		t.Errorf("result = %+v", got)
	}
	for _, want := range []string{
		"<!DOCTYPE html>",
		"<h1>Überschrift</h1>",
		"<strong>fett</strong>",
		"<em>kursiv</em>",
		"<u>unterstrichen</u>",
		`<a href="https://example.org/ziel">Link</a>`,
		"<ul><li>eins</li></ul>",
		"<blockquote>Zitat</blockquote>",
		"<p>",
	} {
		if !strings.Contains(got.HTML, want) {
			t.Errorf("HTML lacks %q:\n%s", want, got.HTML)
		}
	}
	for _, forbidden := range []string{"script", "style", "alert(1)", "color:red", "javascript:"} {
		if strings.Contains(strings.ToLower(got.HTML), forbidden) {
			t.Errorf("HTML still contains %q:\n%s", forbidden, got.HTML)
		}
	}
	if !strings.Contains(got.HTML, "Klick") {
		t.Errorf("text of unsafe link disappeared:\n%s", got.HTML)
	}
}

func TestFromDocumentTurnsTableIntoReadableRows(t *testing.T) {
	d := doc.Document{
		HTML: []byte(`<html><body><h1>Preise</h1>` +
			`<table><caption>Übersicht</caption><thead><tr><th>Name</th><th>Ort</th></tr></thead>` +
			`<tbody><tr><td>Ada</td><td>Berlin</td></tr><tr><td>Bob</td><td>Hamburg</td></tr></tbody></table>` +
			`<table><tr><td>links</td><td>rechts</td></tr></table></body></html>`),
	}
	got, err := FromDocument(d, "", "")
	if err != nil {
		t.Fatalf("FromDocument: %v", err)
	}
	if got.Title != "Preise" || got.Tables != 2 {
		t.Errorf("result = %+v", got)
	}
	if strings.Contains(strings.ToLower(got.HTML), "<table") || strings.Contains(strings.ToLower(got.HTML), "<tr") || strings.Contains(strings.ToLower(got.HTML), "<td") {
		t.Errorf("HTML still has table markup:\n%s", got.HTML)
	}
	for _, want := range []string{
		"<p>Übersicht</p>",
		"<p>Name: Ada<br>Ort: Berlin</p>",
		"<p>Name: Bob<br>Ort: Hamburg</p>",
		"<p>links | rechts</p>",
	} {
		if !strings.Contains(got.HTML, want) {
			t.Errorf("HTML lacks %q:\n%s", want, got.HTML)
		}
	}
}

func TestFromDocumentKeepsPreparedVerticalTableText(t *testing.T) {
	d := doc.Document{
		Title: "Bericht",
		HTML:  []byte(`<html><body><div>Name: Ada<br>Ort: Berlin</div></body></html>`),
	}
	got, err := FromDocument(d, "", "")
	if err != nil {
		t.Fatalf("FromDocument: %v", err)
	}
	if got.Tables != 0 || !strings.Contains(got.HTML, "Name: Ada<br>Ort: Berlin") {
		t.Errorf("result = %+v, HTML = %s", got, got.HTML)
	}
}

func TestFromDocumentKeepsImageAltAndAddress(t *testing.T) {
	d := doc.Document{
		Base: "https://example.org/dir/seite.html",
		HTML: []byte(`<html><body><p>Text</p><img src="../bild.png" alt="Ein Foto"></body></html>`),
	}
	got, err := FromDocument(d, "", "dokument.html")
	if err != nil {
		t.Fatalf("FromDocument: %v", err)
	}
	if got.Title != "dokument.html" || got.Images != 1 {
		t.Errorf("result = %+v", got)
	}
	if !strings.Contains(got.HTML, "[Bild: Ein Foto] (https://example.org/bild.png)") {
		t.Errorf("image description missing:\n%s", got.HTML)
	}
	if strings.Contains(strings.ToLower(got.HTML), "<img") {
		t.Errorf("image tag was embedded:\n%s", got.HTML)
	}

	onlyImage := doc.Document{
		Title: "Foto",
		HTML:  []byte(`<html><body><img src="https://example.org/b.png" alt="Ein Bild"></body></html>`),
	}
	imageNote, err := FromDocument(onlyImage, "", "")
	if err != nil {
		t.Fatalf("image-only document: %v", err)
	}
	if !strings.Contains(imageNote.HTML, "Ein Bild") || !strings.Contains(imageNote.HTML, "https://example.org/b.png") {
		t.Errorf("image-only note lacks description:\n%s", imageNote.HTML)
	}
}

func TestFromDocumentDropsScriptStyleAndFormChrome(t *testing.T) {
	d := doc.Document{
		Title: "Formular",
		HTML: []byte(`<html><head><style>body{color:red}</style><script>secret()</script></head><body>` +
			`<form><label>Name</label><input value="versteckt"><button>Absenden</button>` +
			`<select><option>Eins</option></select></form></body></html>`),
	}
	got, err := FromDocument(d, "", "")
	if err != nil {
		t.Fatalf("FromDocument: %v", err)
	}
	for _, forbidden := range []string{"<script", "secret()", "<style", "body{color:red}", "<form", "<input", "<button", "<select", "versteckt"} {
		if strings.Contains(strings.ToLower(got.HTML), strings.ToLower(forbidden)) {
			t.Errorf("HTML still contains %q:\n%s", forbidden, got.HTML)
		}
	}
	for _, want := range []string{"Name", "Absenden", "Eins"} {
		if !strings.Contains(got.HTML, want) {
			t.Errorf("visible text %q disappeared:\n%s", want, got.HTML)
		}
	}
}

func TestFromDocumentFallsBackToText(t *testing.T) {
	broken := doc.Document{
		Title: "Kaputt",
		HTML:  []byte(`<html><body><p>Erster Absatz</p><p>Zweiter <b`),
	}
	got, err := FromDocument(broken, "Erster Absatz\nZweiter Absatz", "")
	if err != nil {
		t.Fatalf("FromDocument broken: %v", err)
	}
	if !got.UsedTextFallback || got.Title != "Kaputt" {
		t.Errorf("result = %+v", got)
	}
	for _, want := range []string{"<p>Erster Absatz</p>", "<p>Zweiter Absatz</p>"} {
		if !strings.Contains(got.HTML, want) {
			t.Errorf("fallback HTML lacks %q:\n%s", want, got.HTML)
		}
	}
	if strings.Contains(got.HTML, "<b>") || strings.Contains(got.HTML, "<b ") {
		t.Errorf("fallback kept broken markup:\n%s", got.HTML)
	}

	noHTML := doc.Document{Title: "Nur Text"}
	plain, err := FromDocument(noHTML, "Zeile eins\nZeile zwei", "")
	if err != nil {
		t.Fatalf("FromDocument without HTML: %v", err)
	}
	if !plain.UsedTextFallback || !strings.Contains(plain.HTML, "<p>Zeile eins</p><p>Zeile zwei</p>") {
		t.Errorf("plain fallback = %+v", plain)
	}
}

func TestFromDocumentTitleSelection(t *testing.T) {
	d := doc.Document{
		HTML: []byte(`<html><body><h2>Erste Überschrift</h2><p>Text</p></body></html>`),
	}
	got, err := FromDocument(d, "", "datei.md")
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "Erste Überschrift" {
		t.Errorf("title = %q", got.Title)
	}

	d = doc.Document{HTML: []byte(`<html><body><p>Text</p></body></html>`)}
	got, err = FromDocument(d, "", "/tmp/bericht.md")
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "bericht.md" {
		t.Errorf("filename title = %q", got.Title)
	}

	if _, err := FromDocument(doc.Document{HTML: []byte(`<html><body><p>Text</p></body></html>`)}, "", ""); err == nil {
		t.Error("empty title was accepted")
	}
}

func TestFromDocumentRejectsEmptyAndTooLarge(t *testing.T) {
	if _, err := FromDocument(doc.Document{Title: "Leer"}, "", ""); err == nil || !strings.Contains(err.Error(), "no text") {
		t.Errorf("empty document error = %v", err)
	}
	if _, err := FromDocument(doc.Document{Title: "Skript", HTML: []byte(`<html><body><script>x()</script></body></html>`)}, "", ""); err == nil || !strings.Contains(err.Error(), "no text") {
		t.Errorf("script-only document error = %v", err)
	}

	big := doc.Document{
		Title: "Groß",
		HTML:  []byte(`<html><body><p>` + strings.Repeat("x", MaxNoteHTMLBytes) + `</p></body></html>`),
	}
	if _, err := FromDocument(big, "", ""); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Errorf("large document error = %v", err)
	}
}
