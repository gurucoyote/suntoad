package docread

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakePandoc writes a shell script that answers like pandoc: a version line, a
// format list, and an HTML page for any conversion.
func fakePandoc(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	script := filepath.Join(dir, "pandoc")
	content := "#!/bin/sh\n" + body
	if err := os.WriteFile(script, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

const workingPandoc = `case "$1" in
--version) echo "pandoc 9.9.9";;
--list-input-formats) printf 'odt\nlatex\norg\n';;
*) echo "<h1>Aus ODT</h1>";;
esac
`

// TestFindPandocWithoutProgram: no program is not an error, and nothing is
// claimed for it.
func TestFindPandocWithoutProgram(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	p := FindPandoc()
	if p.Available() {
		t.Fatalf("found a pandoc in an empty PATH: %q", p.Path)
	}
	if got := PandocInputFor("buch.odt", p); got != "" {
		t.Fatalf("without pandoc an ODT claims format %q", got)
	}
	if ext := PandocExtensions(p); len(ext) != 0 {
		t.Fatalf("without pandoc it lists %v", ext)
	}
}

// TestFindPandoc: the program is asked for its version and its input formats,
// and its answer decides what it is used for.
func TestFindPandoc(t *testing.T) {
	t.Setenv("PATH", fakePandoc(t, workingPandoc))
	p := FindPandoc()
	if !p.Available() {
		t.Fatal("the fake pandoc was not found")
	}
	if p.Version != "pandoc 9.9.9" {
		t.Fatalf("the version is %q", p.Version)
	}
	if len(p.Inputs) != 3 {
		t.Fatalf("the formats are %v", p.Inputs)
	}
	if got := PandocInputFor("buch.odt", p); got != "odt" {
		t.Fatalf("an ODT maps to %q", got)
	}
	if got := PandocInputFor("arbeit.tex", p); got != "latex" {
		t.Fatalf("a .tex maps to %q", got)
	}
	// Not known to this pandoc: it must not be sent there.
	if got := PandocInputFor("notizen.org", p); got != "org" {
		t.Fatalf(".org maps to %q", got)
	}
	if got := PandocInputFor("tabelle.csv", p); got != "" {
		t.Fatalf("a CSV is sent to pandoc as %q although it did not offer csv", got)
	}
	// Our own readers win, whatever the name.
	for _, name := range []string{"notiz.md", "seite.html", "buch.epub", "brief.docx", "papier.pdf", "text.txt"} {
		if got := PandocInputFor(name, p); got != "" {
			t.Fatalf("%s was handed to pandoc as %q", name, got)
		}
	}
	if ext := PandocExtensions(p); strings.Join(ext, " ") == "" {
		t.Fatal("no extensions listed although pandoc offers formats")
	}
}

// TestToHTMLWithPandoc: a format we do not read, read by pandoc, and the page
// says where it came from.
func TestToHTMLWithPandoc(t *testing.T) {
	t.Setenv("PATH", fakePandoc(t, workingPandoc))
	p := FindPandoc()
	format, page, _, err := ToHTMLWith("buch.odt", []byte("\x50\x4b junk"), "", "", p)
	if err != nil {
		t.Fatal(err)
	}
	if format != ViaPandoc {
		t.Fatalf("the format is %v", format)
	}
	if !strings.Contains(page, "Aus ODT") {
		t.Fatalf("the page is %q", page)
	}
	if format.Name() != "pandoc" {
		t.Fatalf("the name is %q", format.Name())
	}
}

// TestNativeReaderWins: with pandoc installed a Markdown file is still read by
// our own converter, not by the program.
func TestNativeReaderWins(t *testing.T) {
	t.Setenv("PATH", fakePandoc(t, workingPandoc))
	p := FindPandoc()
	format, page, _, err := ToHTMLWith("notiz.md", []byte("# Titel\n\nText\n"), "", "", p)
	if err != nil {
		t.Fatal(err)
	}
	if format != Markdown {
		t.Fatalf("a Markdown file came back as %v", format)
	}
	if strings.Contains(page, "Aus ODT") {
		t.Fatal("the Markdown file went through pandoc")
	}
	if !strings.Contains(page, "Titel") {
		t.Fatalf("the page is %q", page)
	}
}

// TestPandocFailure: a pandoc that fails gives its own first line back, so the
// status line can show it.
func TestPandocFailure(t *testing.T) {
	body := `case "$1" in
--version) echo "pandoc 9.9.9";;
--list-input-formats) printf 'odt\n';;
*) echo "kaputte Datei" >&2; exit 1;;
esac
`
	t.Setenv("PATH", fakePandoc(t, body))
	p := FindPandoc()
	_, err := p.ToHTML([]byte("x"), "odt")
	if err == nil {
		t.Fatal("a failing pandoc reported success")
	}
	if !strings.Contains(err.Error(), "kaputte Datei") {
		t.Fatalf("the error is %q", err)
	}
}

// TestPandocWithoutFormatsIsUnused: a pandoc that cannot name its formats is
// not used for guessing.
func TestPandocWithoutFormatsIsUnused(t *testing.T) {
	body := `case "$1" in
--version) echo "pandoc 9.9.9";;
--list-input-formats) exit 1;;
esac
`
	t.Setenv("PATH", fakePandoc(t, body))
	p := FindPandoc()
	if got := PandocInputFor("buch.odt", p); got != "" {
		t.Fatalf("a pandoc without a format list was used for %q", got)
	}
}

// TestUnreadableWithoutPandoc: an ODT without pandoc says what it is instead of
// being shown as raw bytes.
func TestUnreadableWithoutPandoc(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	_, _, _, err := ToHTMLWith("buch.odt", []byte("\x50\x4b\x03\x04 junk"), "", "", Pandoc{})
	if err == nil {
		t.Fatal("an ODT without pandoc was read anyway")
	}
	if !strings.Contains(err.Error(), "buch.odt") || !strings.Contains(err.Error(), "odt") {
		t.Fatalf("the error is %q", err)
	}
}
