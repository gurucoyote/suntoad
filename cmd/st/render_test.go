package main

import (
	"strings"
	"testing"
)

// TestDecideRenderer: the way a target is read. A web page goes through the
// headless browser, a file stays with our own readers, and the visitor's word
// wins over both.
func TestDecideRenderer(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("OBSCURA_PATH", "/usr/bin/true")

	cases := []struct {
		mode, target, cdpURL string
		want                 string
		note                 bool
	}{
		{"auto", "https://example.com/", "", "cdp", false},
		{"auto", "http://example.com/", "", "cdp", false},
		{"auto", "testdata/probe.html", "", "engine", false},
		{"auto", "file:///tmp/x.pdf", "", "engine", false},
		{"auto", "/root/suntoad/testdata/probe.html", "", "engine", false},
		{"auto", "notes.md", "", "engine", false},
		{"engine", "https://example.com/", "", "engine", false},
		{"cdp", "https://example.com/", "", "cdp", false},
		{"cdp", "notes.md", "", "cdp", false},
		{"auto", "https://example.com/", "http://127.0.0.1:9333", "cdp", false},
	}
	for _, c := range cases {
		got, note := decideRenderer(c.mode, c.target, c.cdpURL, false)
		if got != c.want {
			t.Fatalf("%s %q: way %q, want %q", c.mode, c.target, got, c.want)
		}
		if (note != "") != c.note {
			t.Fatalf("%s %q: note %q", c.mode, c.target, note)
		}
	}
}

// TestDecideRendererWithoutObscura: auto falls back to the engine and says why,
// instead of failing on a page it could read.
func TestDecideRendererWithoutObscura(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("OBSCURA_PATH", "")
	t.Setenv("PATH", t.TempDir())
	way, note := decideRenderer("auto", "https://example.com/", "", false)
	if way != "engine" {
		t.Fatalf("without obscura the way is %q", way)
	}
	if !strings.Contains(note, "obscura nicht gefunden") {
		t.Fatalf("the note is %q", note)
	}
	// A named endpoint needs no obscura binary.
	if way, _ := decideRenderer("auto", "https://example.com/", "http://127.0.0.1:9333", false); way != "cdp" {
		t.Fatalf("with a named endpoint the way is %q", way)
	}
	// An unknown mode is the engine's, with a word about it.
	way, note = decideRenderer("quatsch", "https://example.com/", "", false)
	if way != "engine" || note == "" {
		t.Fatalf("unknown mode: way %q note %q", way, note)
	}
}

// TestDecideRendererInteractive: the full browser screen stays with the engine in
// auto mode - the CDP screen is a reading screen, not yet a replacement.
func TestDecideRendererInteractive(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("OBSCURA_PATH", "/usr/bin/true")
	if way, note := decideRenderer("auto", "https://example.com/", "", true); way != "engine" || note != "" {
		t.Fatalf("interactive auto: way %q note %q", way, note)
	}
	if way, _ := decideRenderer("cdp", "https://example.com/", "", true); way != "cdp" {
		t.Fatalf("an explicit cdp is not honoured: %q", way)
	}
}
