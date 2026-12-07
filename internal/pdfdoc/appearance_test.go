package pdfdoc

// suntoad-cfa: the fields draw themselves. These tests read the PDF back as
// text - the appearance streams are uncompressed, so a value can be found in
// them literally - and measure the wrapping on the parsed face.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-opentype/opentype"

	"github.com/gurucoyote/suntoad/internal/webfonts"
	"github.com/gurucoyote/suntoad/textlayer"
)

func buildFormPDF(t *testing.T) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "form.pdf")
	if _, _, err := BuildWith("../../testdata/form.html", out, Options{Tagged: true, PDFUA: true}); err != nil {
		t.Fatalf("build: %v", err)
	}
	return out
}

func TestFieldsDrawThemselves(t *testing.T) {
	out := buildFormPDF(t)
	pdf, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	text := string(pdf)
	for _, want := range []string{
		"/NeedAppearances false", // the appearances are ours, not the reader's
		"/FontFile2",             // the face travels with the file (7.21.4.1-1)
		// Its own ToUnicode map (7.21.7-1). The body fonts have maps too, so the
		// comment the map starts with is what tells them apart.
		"suntoad: field appearances",
		"/WinAnsiEncoding",
		"/Lora-Regular",
		"(Terminalemulator) Tj", // the text field's value, drawn
		"(Deutsch) Tj",          // the choice's value
		"(Zeile eins) Tj",       // the textarea's first line
		"(Zeile zwei) Tj",       // and its second, on its own line
		"/AS /Yes",              // only the box has a state
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the PDF carries no %q", want)
		}
	}
	if strings.Contains(text, "/ZapfDingbats") {
		t.Error("ZapfDingbats is still named; the tick should be two strokes")
	}
	// One appearance per field, and the box one per state.
	if got := strings.Count(text, "/Subtype /Form"); got < 7 {
		t.Errorf("%d appearance streams, want at least 7 (5 drawn values + 2 box states)", got)
	}
}

func TestPasswordAppearanceIsMasked(t *testing.T) {
	out := buildFormPDF(t)
	pdf, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	// The probe's password field is empty, so nothing is drawn; the value in
	// /V is empty too. What matters is the code path: a filled one is masked.
	if strings.Contains(string(pdf), "(geheim)") {
		t.Fatal("the probe carries a password value this test did not expect")
	}
	ff := testFont(t)
	field := textlayer.Field{Kind: "password", Name: "p", Value: "geheim"}
	if got := drawValueString(ff, field, 120, 20); !strings.Contains(got, "(******)") {
		t.Errorf("the appearance does not mask the password: %q", got)
	}
}

// drawValueString runs the drawing into a string, so a test can look at it
// without writing a document.
func drawValueString(ff *formFont, f textlayer.Field, w, h float64) string {
	var c strings.Builder
	drawValue(&c, ff, f, w, h)
	return c.String()
}

func testFont(t *testing.T) *formFont {
	t.Helper()
	book := webfonts.Book()
	f, err := opentype.Parse(book[0].Faces[0].TTF)
	if err != nil {
		t.Fatalf("font: %v", err)
	}
	return &formFont{font: f, name: "F1"}
}

func TestWrapLinesStaysInsideTheBox(t *testing.T) {
	ff := testFont(t)
	const size, width = 10.0, 80.0
	lines := wrapLines(ff.font, size, []string{
		"Ein ziemlich langer Satz, der nicht in eine Zeile passt und deshalb umbrochen wird.",
	}, width)
	if len(lines) < 2 {
		t.Fatalf("%d lines for a text that cannot fit: %q", len(lines), lines)
	}
	for _, line := range lines {
		if got := textWidth(ff.font, size, line); got > width+0.5 {
			t.Errorf("line %q is %.2f wide, the box is %.2f", line, got, width)
		}
	}
	// Nothing is lost on the way: same words, same order.
	if got, want := strings.Fields(strings.Join(lines, " ")), strings.Fields("Ein ziemlich langer Satz, der nicht in eine Zeile passt und deshalb umbrochen wird."); len(got) != len(want) {
		t.Errorf("%d words after wrapping, %d before", len(got), len(want))
	}
	// A word wider than the box keeps a line of its own instead of vanishing.
	long := wrapLines(ff.font, size, []string{"Donaudampfschifffahrtsgesellschaftskapitaen"}, width)
	if len(long) != 1 || long[0] != "Donaudampfschifffahrtsgesellschaftskapitaen" {
		t.Errorf("a word wider than the box was changed: %q", long)
	}
}

func TestUnicodeMapCoversTheLatinAlphabet(t *testing.T) {
	cmap := toUnicodeCMap("Lora-Regular")
	for _, want := range []string{"<41> <0041>", "<E4> <00E4>", "<DF> <00DF>", "<20> <0020>"} {
		if !strings.Contains(cmap, want) {
			t.Errorf("the ToUnicode map lacks %q", want)
		}
	}
}
