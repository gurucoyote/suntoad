package pdfdoc

// The language of a document, and the honest claim (suntoad-auo): /Lang comes
// from the page's lang attribute, else from a <meta>, else from the caller
// (server header or session language). When nothing is known, PDF/UA is NOT
// claimed - a PDF/UA file without a language is a claim a reader acts on and
// that the file cannot keep.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDocumentMetaReadsAMetaLanguage(t *testing.T) {
	httpEquiv := []byte(`<!doctype html><html><head>` +
		`<meta http-equiv="content-language" content="de-AT, en"></head><body><p>x</p></body></html>`)
	if _, lang := documentMeta(httpEquiv, "f"); lang != "de-AT" {
		t.Errorf("http-equiv: lang = %q, want de-AT", lang)
	}
	named := []byte(`<!doctype html><html><head>` +
		`<meta name="language" content="fr"></head><body><p>x</p></body></html>`)
	if _, lang := documentMeta(named, "f"); lang != "fr" {
		t.Errorf("name=language: lang = %q, want fr", lang)
	}
	// The attribute wins over a meta: it is the document's own statement.
	both := []byte(`<!doctype html><html lang="es"><head>` +
		`<meta http-equiv="content-language" content="de"></head><body><p>x</p></body></html>`)
	if _, lang := documentMeta(both, "f"); lang != "es" {
		t.Errorf("lang attribute should win, got %q", lang)
	}
	none := []byte(`<!doctype html><html><head><title>t</title></head><body><p>x</p></body></html>`)
	if _, lang := documentMeta(none, "f"); lang != "" {
		t.Errorf("a page without any language declaration got %q", lang)
	}
}

func buildLang(t *testing.T, src string, opts Options) (string, Stats) {
	t.Helper()
	in := filepath.Join(t.TempDir(), "seite.html")
	if err := os.WriteFile(in, []byte(src), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	out := filepath.Join(t.TempDir(), "seite.pdf")
	stats, _, err := BuildWith(in, out, opts)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	pdf, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	return string(pdf), stats
}

const langlessPage = `<!doctype html><html><head><title>Ohne Sprache</title></head>` +
	`<body><h1>Ueberschrift</h1><p>Ein Satz ohne jede Sprachangabe.</p></body></html>`

// A page without a language does not get a PDF/UA claim: the file is written,
// and veraPDF would name the missing language as the failure. Claiming it
// anyway would be the one thing PDF/UA exists to prevent.
func TestPDFUAIsNotClaimedWithoutALanguage(t *testing.T) {
	pdf, stats := buildLang(t, langlessPage, Options{Tagged: true, PDFUA: true})
	if stats.PDFUA {
		t.Error("Stats.PDFUA is true although no language was known")
	}
	if strings.Contains(pdf, "pdfuaid") {
		t.Error("the file claims PDF/UA although it has no language")
	}
	if strings.Contains(pdf, "/Lang") {
		t.Error("the file carries a /Lang nobody named")
	}
	if !strings.Contains(pdf, "/StructTreeRoot") {
		t.Error("the structure is missing; only the claim should be withheld")
	}
}

// A known language - here the caller's fallback, which the CLI fills from the
// server header or --lang - makes the claim possible again.
func TestFallbackLanguageRestoresTheClaim(t *testing.T) {
	pdf, stats := buildLang(t, langlessPage, Options{Tagged: true, PDFUA: true, FallbackLang: "de"})
	if !stats.PDFUA {
		t.Error("Stats.PDFUA is false although a language is known")
	}
	if !strings.Contains(pdf, "/Lang (de)") {
		t.Error("the fallback language did not reach /Lang")
	}
	if !strings.Contains(pdf, "pdfuaid") {
		t.Error("PDF/UA was not claimed although a language is known")
	}
}

// A page that names its own language needs no fallback, and the fallback must
// not overrule it.
func TestThePageWinsOverTheFallback(t *testing.T) {
	src := `<!doctype html><html lang="it"><head><title>T</title></head><body><p>ciao</p></body></html>`
	pdf, _ := buildLang(t, src, Options{Tagged: true, PDFUA: true, FallbackLang: "de"})
	if !strings.Contains(pdf, "/Lang (it)") {
		t.Error("the page's own language was overruled by the fallback")
	}
}
