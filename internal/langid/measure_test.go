package langid

// The measurement the ticket asks for (suntoad-2l0): how often is the guess
// right, and - more important - how often is it sure and wrong. A sure wrong
// guess would put a false language into a document, which is worse than none.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// longEnglish is a page of running text, taken from a documentation page read
// during the campaign (no network in this test: the text is fixed, so the
// measurement can be repeated).
const longEnglish = `
A terminal browser is a browser that draws a page as text, in the order a
person reads it. It does not show the page; it says what the page contains. For
a reader who cannot see the screen, that is not a lesser browser - it is the only
one that works. The engine underneath lays the page out as HTML and CSS ask, and
the browser turns that layout into lines, links and fields. Keys are the ones
people know from other text viewers: space for the next page, b for the one
before, tab to jump from link to link, slash to search in the page.
`

const deShort = "Zurück zur Übersicht"
const enShort = "Back to the overview"
const frShort = "Retour à la vue d'ensemble"

// cases builds the corpus: our own German documents, fixed English running
// text, and short texts of the kind that meets a reader on every page -
// navigation lines, buttons, form labels.
func cases(t *testing.T) []struct {
	name string
	text string
	want Lang
} {
	t.Helper()
	var out []struct {
		name string
		text string
		want Lang
	}
	add := func(name, text string, want Lang) {
		out = append(out, struct {
			name string
			text string
			want Lang
		}{name, text, want})
	}
	// Our own prose is German, at length.
	docs, err := filepath.Glob("../../docs/*.md")
	if err != nil {
		t.Fatal(err)
	}
	files := append(docs, "../../HANDOFF.md", "../../AGENTS.md", "../../README.md")
	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue // a file that is not there is not a case
		}
		add(filepath.Base(path), string(raw), "de")
	}
	add("english running text", longEnglish, "en")
	// Short: the hard part. A heading, a button, a navigation line.
	add("de short", deShort, "de")
	add("en short", enShort, "en")
	add("fr short", frShort, "fr")
	add("de nav", "Startseite Produkte Preise Kontakt Impressum Datenschutz", "de")
	add("en nav", "Home Products Pricing Contact Imprint Privacy", "en")
	add("de button", "Absenden", "de")
	add("en button", "Submit", "en")
	add("de form", "Ihre E-Mail-Adresse wird nicht weitergegeben", "de")
	add("en form", "Your email address will not be shared", "en")
	// Numbers and markup carry no language at all.
	add("no words", "123 456 789 ---", "")
	return out
}

// TestMeasureLanguageGuess is a measurement, not a proof: it prints the two
// numbers and fails only where the guess is SURE and WRONG - that is the one
// case a document must never be given.
func TestMeasureLanguageGuess(t *testing.T) {
	all := cases(t)
	right, wrong, sureWrong, unsure, noClaim, total := 0, 0, 0, 0, 0, 0
	for _, c := range all {
		if c.want == "" {
			continue
		}
		total++
		g := Detect(c.text)
		verdict := "right"
		switch {
		case g.Lang == "":
			// Claiming nothing is not a claim, and for a one-word button that is
			// the only honest answer.
			verdict = "no claim"
			noClaim++
		case g.Lang != c.want:
			verdict = "wrong, not sure"
			wrong++
			if g.Sure() {
				sureWrong++
				verdict = "SURE AND WRONG"
			}
		default:
			right++
		}
		if !g.Sure() {
			unsure++
		}
		t.Logf("%-22s want %-2s got %-2s score=%.3f margin=%.3f %-8s %s",
			c.name, c.want, g.Lang, g.Score, g.Margin, verdict, map[bool]string{true: "(not sure)", false: ""}[!g.Sure()])
	}
	t.Logf("MEASURE right=%d wrong=%d no-claim=%d of %d, sure=%d, sure-wrong=%d",
		right, wrong, noClaim, total, total-unsure, sureWrong)
	if sureWrong > 0 {
		t.Errorf("%d sure and wrong guess(es): a document would have claimed a false language", sureWrong)
	}
	if !strings.Contains("de en fr es it", string(Detect(longEnglish).Lang)) {
		t.Errorf("the english text was not recognised at all")
	}
}

// TestSameTextSameAnswer: a pure function, so the same text always gives the
// same guess - a document must not change its language between two runs.
func TestSameTextSameAnswer(t *testing.T) {
	a := Detect(longEnglish)
	for i := 0; i < 5; i++ {
		if b := Detect(longEnglish); b != a {
			t.Fatalf("run %d differs: %+v vs %+v", i, b, a)
		}
	}
}

// TestNothingToGuess: an empty or wordless text claims nothing.
func TestNothingToGuess(t *testing.T) {
	for _, text := range []string{"", "   ", "123 --- 456", "<div></div>"} {
		if g := Detect(text); g.Lang != "" || g.Sure() {
			t.Errorf("%q gave %+v, want no language", text, g)
		}
	}
}
