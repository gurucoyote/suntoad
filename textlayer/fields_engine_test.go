package textlayer

// The real half: testdata/form.html laid out by the engine, fields taken from
// the live element index. No hand-made rectangles here - if the index stops
// carrying a control, this test says so.

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-webengine/engine"
	"github.com/go-webengine/engine/dom"
)

func TestFieldsOnTheFormProbe(t *testing.T) {
	path := filepath.Join("..", "testdata", "form.html")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read probe: %v", err)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		t.Fatalf("abs: %v", err)
	}
	dir := filepath.Dir(abs)
	base := "file://" + dir + "/"

	root, err := dom.Parse(string(src))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	e := engine.New()
	e.FileRoot = dir
	doc := &engine.Document{URL: base, Title: dom.Title(root), Root: root, HTML: string(src)}
	viewport := image.Rect(0, 0, 794, 1123)
	live, err := e.OpenDocument(ctx, doc, viewport)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	els := live.Elements()
	live.Close()

	fields := Fields(root, els)
	want := []struct{ kind, label string }{
		{"text", "Suchbegriff"},
		{"submit", "Suchen"},
		{"text", "Benutzer"},
		{"password", "Passwort"},
		{"checkbox", "Angemeldet bleiben"},
		{"select", "Sprache"},
		{"textarea", "Notiz"},
		{"submit", "Anmelden"},
	}
	if len(fields) != len(want) {
		for i, f := range fields {
			t.Logf("  %d %s %q %q %+v", i, f.Kind, f.Name, f.Label, f.Rect)
		}
		t.Fatalf("%d fields, want %d (the hidden input is not one)", len(fields), len(want))
	}
	seen := map[*dom.Node]bool{}
	for i, w := range want {
		f := fields[i]
		if f.Kind != w.kind || f.Label != w.label {
			t.Errorf("field %d = %s %q, want %s %q", i, f.Kind, f.Label, w.kind, w.label)
		}
		// Every control appears once, with the rectangle the index gave it.
		if seen[f.Node] {
			t.Errorf("field %d appears twice", i)
		}
		seen[f.Node] = true
		if got, ok := els[f.Node]; !ok || got != f.Rect {
			t.Errorf("field %d carries %+v, the index says %+v (present: %v)", i, f.Rect, got, ok)
		}
		if f.Rect.W <= 0 || f.Rect.H <= 0 {
			t.Errorf("field %d has an empty rectangle: %+v", i, f.Rect)
		}
		if f.Rect.X < 0 || f.Rect.Y < 0 || f.Rect.X+f.Rect.W > float64(viewport.Dx()) {
			t.Errorf("field %d lies outside the page: %+v", i, f.Rect)
		}
	}
	// The values the page carries, in reading order.
	if got := fields[0].Value; got != "Terminalemulator" {
		t.Errorf("first value = %q", got)
	}
	// The probe's password field is empty, so it shows nothing - masking a
	// value is the pure test's job.
	if got := fields[3].Value; got != "" {
		t.Errorf("password shows %q, want nothing", got)
	}
	if !fields[4].Checked || fields[4].Value != "an" {
		t.Errorf("checkbox = %+v, want checked", fields[4])
	}
	if got := fields[5].Value; got != "Deutsch" {
		t.Errorf("select shows %q, want Deutsch", got)
	}
	if got := fields[6].Value; got != "Zeile eins\nZeile zwei" {
		t.Errorf("textarea shows %q", got)
	}
}
