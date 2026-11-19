package pdfdoc

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// longPage is a document that does not fit on one A4 page, so the page number
// has something to count.
func longPage() string {
	var b strings.Builder
	b.WriteString(`<html lang="de"><head><meta charset="utf-8"><title>Lange Seite</title></head><body>`)
	for i := 0; i < 60; i++ {
		b.WriteString("<p>Absatz Nummer " + string(rune('A'+i%26)) + " mit Text, der eine Zeile füllt.</p>")
	}
	b.WriteString(`</body></html>`)
	return b.String()
}

// textOf returns what a reader would get out of the PDF: the glyph runs are
// written uncompressed, so the text is in the bytes as (UTF-16) strings. The
// test reader is pdftotext, which is what the measurement used.
func textOf(t *testing.T, path string) string {
	t.Helper()
	out, err := exec.Command("pdftotext", "-layout", path, "-").Output()
	if err != nil {
		t.Skipf("pdftotext not available: %v", err)
	}
	return string(out)
}

// buildWith writes a document with the given options and returns the file.
func buildWith(t *testing.T, html string, opts Options) string {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join(dir, "page.html")
	if err := os.WriteFile(src, []byte(html), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	out := filepath.Join(dir, "page.pdf")
	if _, _, err := BuildWith(src, out, opts); err != nil {
		t.Fatalf("build: %v", err)
	}
	return out
}

// TestPageCarriesTitleAndNumber measured the gap: a saved document had no
// running title and no page number, so a reader could not say where they were.
func TestPageCarriesTitleAndNumber(t *testing.T) {
	out := buildWith(t, longPage(), Options{Tagged: true, Chrome: Chrome{Header: true, Footer: true}})
	text := textOf(t, out)
	if n := strings.Count(text, "Seite "); n < 2 {
		t.Fatalf("page numbers: %d, want one per page", n)
	}
	if !strings.Contains(text, "Seite 1 von ") {
		t.Errorf("the first page has no page number")
	}
	// The count has to be the real one: every number says the same total.
	first := strings.SplitN(text[strings.Index(text, "Seite 1 von "):], "\n", 2)[0]
	total := strings.TrimSpace(strings.TrimPrefix(first, "Seite 1 von "))
	if strings.Count(text, "von "+total) != strings.Count(text, "Seite ") {
		t.Errorf("page numbers disagree about the total %q", total)
	}
	if !strings.Contains(text, "Lange Seite") {
		t.Errorf("no running title on the pages")
	}
}

// TestBarePageHasNoChrome: a caller that asks for nothing gets a bare page.
func TestBarePageHasNoChrome(t *testing.T) {
	out := buildWith(t, longPage(), Options{Tagged: true})
	text := textOf(t, out)
	if strings.Contains(text, "Seite ") {
		t.Errorf("a bare page carries a page number")
	}
	if strings.Count(text, "Lange Seite") > 1 {
		t.Errorf("a bare page repeats its title")
	}
}

// TestFooterOnly and TestHeaderOnly: the two halves are separate, as the
// browser may want the number without the title.
func TestChromeHalvesAreSeparate(t *testing.T) {
	footer := textOf(t, buildWith(t, longPage(), Options{Chrome: Chrome{Footer: true}}))
	if !strings.Contains(footer, "Seite 1 von ") {
		t.Errorf("Footer only: no page number")
	}
	if strings.Count(footer, "Lange Seite") != 0 {
		t.Errorf("Footer only: the title was drawn anyway")
	}
	header := textOf(t, buildWith(t, longPage(), Options{Chrome: Chrome{Header: true}}))
	if !strings.Contains(header, "Lange Seite") {
		t.Errorf("Header only: no running title")
	}
	if strings.Contains(header, "Seite ") {
		t.Errorf("Header only: a page number was drawn anyway")
	}
}

// TestBodyStartsBelowTheRunningTitle: the room the title takes has to come out
// of the page, or the first line of text runs through it. Read from the word
// boxes, because that is where the overlap would show.
func TestBodyStartsBelowTheRunningTitle(t *testing.T) {
	html := `<html><head><title>Kopfzeile</title></head><body><p>ERSTER</p></body></html>`
	out := buildWith(t, html, Options{Chrome: Chrome{Header: true}})
	boxes := wordBoxes(t, out)
	top, ok := boxes["Kopfzeile"]
	if !ok {
		t.Fatalf("the running title is not on the page: %v", keys(boxes))
	}
	body, ok := boxes["ERSTER"]
	if !ok {
		t.Fatalf("the body text is missing")
	}
	if body[1] < top[3] {
		t.Errorf("body starts at y=%.1f, the title ends at y=%.1f: they overlap", body[1], top[3])
	}
}

// wordBoxes maps each word to its box (x0, y0, x1, y1) in points.
func wordBoxes(t *testing.T, path string) map[string][4]float64 {
	t.Helper()
	out, err := exec.Command("pdftotext", "-bbox", path, "-").Output()
	if err != nil {
		t.Skipf("pdftotext -bbox not available: %v", err)
	}
	re := regexp.MustCompile(`<word xMin="([\d.]+)" yMin="([\d.]+)" xMax="([\d.]+)" yMax="([\d.]+)">([^<]*)</word>`)
	boxes := map[string][4]float64{}
	for _, m := range re.FindAllStringSubmatch(string(out), -1) {
		b := [4]float64{num(m[1]), num(m[2]), num(m[3]), num(m[4])}
		boxes[m[5]] = b
	}
	return boxes
}

func num(s string) float64 {
	v, _ := strconv.ParseFloat(s, 64)
	return v
}

func keys(m map[string][4]float64) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
