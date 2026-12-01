package doc

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakePage is a page that was read: no browser, just the three things a document
// needs.
type fakePage struct {
	markup, title, url string
	err                error
}

func (f fakePage) HTML(context.Context) (string, error) { return f.markup, f.err }
func (f fakePage) Title() string                        { return f.title }
func (f fakePage) URL() string                          { return f.url }

// TestFromPage: the page's markup, address and title become the document, and
// the base is the address the page ended up at.
func TestFromPage(t *testing.T) {
	d, err := FromPage(context.Background(), fakePage{
		markup: "<html><body><p>Hallo</p></body></html>",
		title:  "  Ein Titel  ",
		url:    "https://example.com/a/b",
	})
	if err != nil {
		t.Fatal(err)
	}
	if string(d.HTML) != "<html><body><p>Hallo</p></body></html>" {
		t.Fatalf("markup = %q", d.HTML)
	}
	if d.Base != "https://example.com/a/b" {
		t.Fatalf("base = %q", d.Base)
	}
	if d.Title != "Ein Titel" {
		t.Fatalf("title = %q", d.Title)
	}
}

// TestFromPageSaysWhenThePageGivesNothing: an error from the page is passed on,
// not swallowed - a writer without markup would make an empty file.
func TestFromPageSaysWhenThePageGivesNothing(t *testing.T) {
	_, err := FromPage(context.Background(), fakePage{err: errors.New("kein DOM")})
	if err == nil || !strings.Contains(err.Error(), "kein DOM") {
		t.Fatalf("err = %v", err)
	}
	if _, err := FromPage(context.Background(), nil); err == nil {
		t.Fatalf("a page that is not there was accepted")
	}
}

// TestFromFileReadsHTMLAndNamesIt: a file goes through docread, the base is the
// folder, and the title comes from the page or from the file name.
func TestFromFileReadsHTMLAndNamesIt(t *testing.T) {
	path := filepath.Join("..", "..", "testdata", "form.html")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	d, err := FromFile(path, raw)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(d.HTML), "<form") {
		t.Fatalf("the markup has no form:\n%s", d.HTML)
	}
	if !strings.HasPrefix(d.Base, "file://") || !strings.HasSuffix(d.Base, "/testdata/") {
		t.Fatalf("base = %q", d.Base)
	}
	if d.Title == "" {
		t.Fatalf("no title at all")
	}
}

// TestFromFileRefusesWhatTheReaderCannotRead: junk gives an error with the file
// name in it, not an empty document.
func TestFromFileRefusesWhatTheReaderCannotRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "leer.md")
	if err := os.WriteFile(path, []byte(""), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := FromFile(path, nil); err == nil {
		t.Fatalf("an empty file became a document")
	}
}

// TestTitleOf: the title is read from the markup, whitespace folded, no title
// gives nothing.
func TestTitleOf(t *testing.T) {
	cases := map[string]string{
		"<html><head><title>Ein\n  Titel</title></head></html>": "Ein Titel",
		"<html><body><p>kein Titel</p></body></html>":           "",
		"<html><head><title></title></head></html>":             "",
	}
	for markup, want := range cases {
		if got := TitleOf(markup); got != want {
			t.Errorf("TitleOf(%q) = %q, want %q", markup, got, want)
		}
	}
}
