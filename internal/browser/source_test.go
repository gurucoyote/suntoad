package browser

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/gurucoyote/suntoad/fetch"
)

// TestSplitSourceRoundTrip: every line end stays as it was, so writing the
// source back gives the file's bytes again (suntoad-5ah.7).
func TestSplitSourceRoundTrip(t *testing.T) {
	cases := []string{
		"",
		"eine Zeile ohne Ende",
		"eine Zeile\n",
		"zwei\nZeilen\n",
		"windows\r\nzeilen\r\n",
		"gemischt\nund\r\nso\n",
		"\n\n\n",
		"Umlaute: äöü ß\n",
	}
	for _, in := range cases {
		src := SplitSource("x.txt", []byte(in))
		if got := string(src.Bytes()); got != in {
			t.Errorf("round trip changed %q into %q", in, got)
		}
	}
}

// TestSplitSourceLines: the lines carry no line ends, the ends are kept apart.
func TestSplitSourceLines(t *testing.T) {
	src := SplitSource("x.txt", []byte("eins\r\nzwei\n"))
	if len(src.Lines) != 2 || src.Lines[0] != "eins" || src.Lines[1] != "zwei" {
		t.Fatalf("lines are %q", src.Lines)
	}
	if len(src.Ends) != 2 || src.Ends[0] != "\r\n" || src.Ends[1] != "\n" {
		t.Fatalf("ends are %q", src.Ends)
	}
}

// TestEditableName: only text and Markdown may be written.
func TestEditableName(t *testing.T) {
	yes := []string{"a.txt", "a.md", "b.MARKDOWN", "/tmp/c.mkd", "d.rst", "e.text", "f.md#abschnitt"}
	no := []string{"a.pdf", "b.docx", "c.epub", "d.go", "e.html", "f.png", "g"}
	for _, name := range yes {
		if !EditableName(name) {
			t.Errorf("%s should be editable", name)
		}
	}
	for _, name := range no {
		if EditableName(name) {
			t.Errorf("%s must stay read only", name)
		}
	}
}

// TestViewMapsDisplayToSource: a long source line becomes several screen lines,
// and every one of them names its source line.
func TestViewMapsDisplayToSource(t *testing.T) {
	line := "Der Text ist lang genug, um an vierzig Spalten mehrfach umbrochen zu werden."
	src := SplitSource("x.md", []byte("kurz\n"+line+"\n[ein Link](https://example.org/sehr/langer/pfad)\n"))
	lines, rows := src.View(40)
	if len(rows) != len(lines) {
		t.Fatalf("%d rows for %d lines", len(rows), len(lines))
	}
	if len(lines) < 5 {
		t.Fatalf("the long lines were not wrapped: %d lines", len(lines))
	}
	// Source line 1 is the long text; it must appear on more than one screen line.
	count := 0
	for i, r := range rows {
		if r == 1 {
			count++
			if n := len([]rune(lines[i].Text)); n > 40 {
				t.Errorf("screen line %d is %d runes wide", i, n)
			}
		}
	}
	if count < 2 {
		t.Fatalf("source line 1 sits on %d screen lines", count)
	}
	// The source itself is untouched: writing it back gives the same bytes.
	want := "kurz\n" + line + "\n[ein Link](https://example.org/sehr/langer/pfad)\n"
	if got := string(src.Bytes()); got != want {
		t.Fatalf("the source changed: %q", got)
	}
}

// TestViewShowsTabsAsSpaces: a tab is four spaces on screen and a tab in the
// source.
func TestViewShowsTabsAsSpaces(t *testing.T) {
	src := SplitSource("x.txt", []byte("a\tb\n"))
	lines, _ := src.View(40)
	if lines[0].Text != "a    b" {
		t.Fatalf("the screen shows %q", lines[0].Text)
	}
	if src.Lines[0] != "a\tb" {
		t.Fatalf("the source changed: %q", src.Lines[0])
	}
}

// TestLoadKeepsTheSourceOfAMarkdownFile: a Markdown file loads with its source
// lines beside the laid-out page, and the source is byte-identical.
func TestLoadKeepsTheSourceOfAMarkdownFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "notiz.md")
	content := "# Titel\n\nEin Absatz mit [einem Link](https://example.org/ziel).\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	page, err := LoadWith(context.Background(), fetch.New(), path, 60, nil)
	if err != nil {
		t.Fatal(err)
	}
	if page.Src == nil {
		t.Fatal("a Markdown file came without its source")
	}
	if got := string(page.Src.Bytes()); got != content {
		t.Fatalf("the source is %q", got)
	}
	if len(page.Src.Lines) != 3 {
		t.Fatalf("%d source lines, want 3", len(page.Src.Lines))
	}
	// The laid-out page is the reading view, not the source.
	if len(page.Lines) == 0 || page.Lines[0].Heading != 1 {
		t.Fatalf("the reading view lost its heading: %+v", page.Lines[0])
	}
}

// TestLoadLeavesABinaryFileWithoutSource: a PDF has no lines to edit.
func TestLoadLeavesABinaryFileWithoutSource(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "leer.txt.pdf")
	if err := os.WriteFile(path, []byte("%PDF-1.4\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	page, err := LoadWith(context.Background(), fetch.New(), path, 60, nil)
	if err != nil {
		// A broken PDF may fail to read; then there is no source either.
		return
	}
	if page.Src != nil {
		t.Fatal("a PDF came with an editable source")
	}
}
