package rtfhtml

import (
	"strings"
	"testing"
)

// doc wraps a body into a minimal RTF document the way Word writes it.
func doc(body string) []byte {
	return []byte(`{\rtf1\ansi\ansicpg1252\deff0{\fonttbl{\f0 Lora;}}` + body + `}`)
}

// TestParagraphsAndFormatting is stage one: paragraphs, bold, italic, a heading,
// and the negative case - \plain in the middle of a sentence keeps the words.
func TestParagraphsAndFormatting(t *testing.T) {
	rtf := doc(`{\stylesheet{\s1 heading 1;}}\pard\s1 Erste Ueberschrift\par` +
		`\pard Ein \b fettes\b0  Wort und ein \i kursives\i0 .\par` +
		`\pard Nichts \plain hier ist ausgezeichnet.\par`)
	got, err := HTML(rtf)
	if err != nil {
		t.Fatalf("HTML: %v", err)
	}
	for _, want := range []string{
		"<h1>Erste Ueberschrift</h1>",
		"<p>Ein <strong>fettes</strong> Wort und ein <em>kursives</em>.</p>",
		"<p>Nichts hier ist ausgezeichnet.</p>",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	// The negative case: after \plain the words carry no formatting element.
	if strings.Contains(got, "<p>Nichts <strong>hier") {
		t.Errorf("\\plain did not end the bold:\n%s", got)
	}
}

// TestListLevels is stage two: two levels, and a numbered list that starts
// again after a bullet list.
func TestListLevels(t *testing.T) {
	rtf := doc(`\pard{\pntext\f0 ·\tab}\pn\pnlvlblt\li360 Eins\par` +
		`\pard{\pntext\f0 o\tab}\pn\pnlvlblt\li1080 Zwei\par` +
		`\pard{\pntext\f0 1.\tab}\pn\pnlvlbody\li360 Drei\par`)
	got, err := HTML(rtf)
	if err != nil {
		t.Fatalf("HTML: %v", err)
	}
	if !strings.Contains(got, "<ul>\n<li>Eins") {
		t.Errorf("first level is not a list:\n%s", got)
	}
	// The deeper list sits inside the item it belongs to: <li>Eins<ul><li>Zwei.
	if !strings.Contains(got, "<li>Eins<ul>") || !strings.Contains(got, "<li>Zwei</li>") {
		t.Errorf("second level is not nested in its item:\n%s", got)
	}
	if !strings.Contains(got, `<ol start="1">`) {
		t.Errorf("the numbered list did not start on its own:\n%s", got)
	}
	if !strings.Contains(got, "<li>Drei</li>") {
		t.Errorf("the numbered item is missing:\n%s", got)
	}
}

// TestTable needs \trowd. Without it the same cells are no table - that is the
// mutation: a reader that guessed a table from tabs would find one everywhere.
func TestTable(t *testing.T) {
	rtf := doc(`\trowd\trhdr\cellx2000\cellx4000 Name\cell Wert\cell\row` +
		`\trowd\cellx2000\cellx4000 Alpha\cell Eins\cell\row\pard Ende\par`)
	got, err := HTML(rtf)
	if err != nil {
		t.Fatalf("HTML: %v", err)
	}
	for _, want := range []string{"<table>", "<thead>", "<th>Name</th>", "<th>Wert</th>",
		"<td>Alpha</td>", "<td>Eins</td>", "<colgroup>"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if !strings.Contains(got, "<p>Ende</p>") {
		t.Errorf("the paragraph after the table is missing:\n%s", got)
	}

	// Mutation: no \trowd, no table.
	plain := doc(`\pard Name\tab Wert\par`)
	got, err = HTML(plain)
	if err != nil {
		t.Fatalf("HTML: %v", err)
	}
	if strings.Contains(got, "<table>") {
		t.Errorf("a table was invented without \\trowd:\n%s", got)
	}
}

// TestHyperlink is stage four: the address comes from the instruction, the text
// from the result. A date field keeps its text and gets no anchor.
func TestHyperlink(t *testing.T) {
	rtf := doc(`\pard Ein {\field{\*\fldinst{HYPERLINK "https://example.com/"}}{\fldrslt{\ul Verweis}}}\par` +
		`\pard Datum: {\field{\*\fldinst{DATE}}{\fldrslt{24.11.2026}}}\par`)
	got, err := HTML(rtf)
	if err != nil {
		t.Fatalf("HTML: %v", err)
	}
	if !strings.Contains(got, `<a href="https://example.com/">Verweis</a>`) {
		t.Errorf("the link is missing or has no target:\n%s", got)
	}
	if !strings.Contains(got, "Datum: 24.11.2026") {
		t.Errorf("the date field lost its text:\n%s", got)
	}
	if strings.Contains(got, "<a href=\"DATE\"") {
		t.Errorf("a date became a link:\n%s", got)
	}
	// The instruction must not be visible.
	if strings.Contains(got, "HYPERLINK") || strings.Contains(got, "DATE") {
		t.Errorf("the field instruction is on the page:\n%s", got)
	}
}

// TestSizeAndAlignment is stage five, with the negative case: no \fs, no style.
func TestSizeAndAlignment(t *testing.T) {
	// \pard resets the paragraph, \plain the characters: a real document writes
	// both at the start of a new paragraph. Without \plain the size would carry
	// on, and that is RTF's rule, not a slip of the reader.
	rtf := doc(`\pard\qc\fs28 Gross und mittig\par` + `\pard\plain Ohne Angabe\par`)
	got, err := HTML(rtf)
	if err != nil {
		t.Fatalf("HTML: %v", err)
	}
	if !strings.Contains(got, `<p style="text-align:center"><span style="font-size:14pt">Gross und mittig</span></p>`) {
		t.Errorf("size or alignment missing:\n%s", got)
	}
	if !strings.Contains(got, "<p>Ohne Angabe</p>") {
		t.Errorf("a paragraph without \\fs got a size anyway:\n%s", got)
	}
}

// TestEscapingAndUmlauts: the text goes through html.EscapeString, and cp1252
// gives the umlauts the bytes stand for.
func TestEscapingAndUmlauts(t *testing.T) {
	rtf := doc(`\pard Gr\'fc\'dfe & <spitz>\par`)
	got, err := HTML(rtf)
	if err != nil {
		t.Fatalf("HTML: %v", err)
	}
	if !strings.Contains(got, "Grüße &amp; &lt;spitz&gt;") {
		t.Errorf("umlauts or escaping wrong:\n%s", got)
	}
}

// TestNotRTF: a text file is not a document, and the error says so.
func TestNotRTF(t *testing.T) {
	if _, err := HTML([]byte("nur Text\n")); err == nil {
		t.Errorf("a text file was read as RTF")
	}
}

// TestLineBreakInsideParagraph: \line continues the paragraph on the next line.
func TestLineBreakInsideParagraph(t *testing.T) {
	rtf := doc(`\pard Eins\line Zwei\par`)
	got, err := HTML(rtf)
	if err != nil {
		t.Fatalf("HTML: %v", err)
	}
	if !strings.Contains(got, "<p>Eins<br>Zwei</p>") {
		t.Errorf("the line break is missing:\n%s", got)
	}
}

// TestStarDestinationStaysOffThePage: a document's own metadata sits in a
// destination marked with \* ("unknown"). Its text is not page text - in the
// first version "AppVersion 12.0000" appeared inside the heading of a real
// LibreOffice file, which is how this test came about.
func TestStarDestinationStaysOffThePage(t *testing.T) {
	rtf := doc(`{\*\userprops{\propname AppVersion}\proptype30{\staticval 12.0000}}` +
		`\pard{\stylesheet{\s1 heading 1;}}` + `\pard\plain \s1 Ein Probedokument\par`)
	got, err := HTML(rtf)
	if err != nil {
		t.Fatalf("HTML: %v", err)
	}
	if strings.Contains(got, "AppVersion") || strings.Contains(got, "12.0000") {
		t.Errorf("metadata is on the page:\n%s", got)
	}
	if !strings.Contains(got, "<h1>Ein Probedokument</h1>") {
		t.Errorf("the heading is missing or carries a span:\n%s", got)
	}
}

// TestTableStaysWhereItIs: a table belongs between the paragraphs around it,
// and a row has as many cells as \cellx columns - no empty cell from \row
// closing a cell that \cell already closed. Both went wrong in the copy from
// akmesh before acmesh-crc9 (suntoad-ahy).
func TestTableStaysWhereItIs(t *testing.T) {
	src := `{\rtf1\ansi\deff0
Vor der Tabelle.\par
\trowd\trhdr\cellx2000\cellx4000
\intbl Kopf A\cell Kopf B\cell\row
\trowd\cellx2000\cellx4000
\intbl Zelle 1\cell Zelle 2\cell\row
\pard Nach der Tabelle.\par
}`
	got, err := HTML([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	table := strings.Index(got, "<table>")
	before := strings.Index(got, "Vor der Tabelle.")
	after := strings.Index(got, "Nach der Tabelle.")
	if table < before || table > after || before < 0 || after < 0 {
		t.Fatalf("table not between the paragraphs: %q", got)
	}
	if n := strings.Count(got, "<th>"); n != 2 {
		t.Errorf("header has %d cells, want 2: %q", n, got)
	}
	if n := strings.Count(got, "<td>"); n != 2 {
		t.Errorf("body row has %d cells, want 2: %q", n, got)
	}
	if strings.Contains(got, "<th></th>") || strings.Contains(got, "<td></td>") {
		t.Errorf("empty cell in the table: %q", got)
	}
}
