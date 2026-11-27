package readable

import (
	"net/url"
	"strings"
	"testing"
)

// TestExtractDropsTheFurniture: menus, cookie bars and footers go, the article
// stays, and the page's own metadata comes with it.
func TestExtractDropsTheFurniture(t *testing.T) {
	var art strings.Builder
	for i := 0; i < 20; i++ {
		art.WriteString("<p>Dieser Absatz gehoert zum Artikel und bleibt stehen, mit einigen Woertern.</p>")
	}
	article := art.String()
	page := `<!doctype html><html lang="de"><head><title>Der Artikel</title>
<meta property="og:site_name" content="Beispiel">
<link rel="canonical" href="https://example.com/artikel">
</head><body>
<header><nav><a href="/a">Ein Menuepunkt mit einigen Woertern</a>
<a href="/b">Ein zweiter Menuepunkt mit Woertern</a>
<a href="/c">Ein dritter Menuepunkt mit Woertern</a></nav></header>
<main><article><h1>Der Artikel</h1>` + article + `</article></main>
<footer><a href="/impressum">Impressum</a> <a href="/datenschutz">Datenschutz</a></footer>
</body></html>`
	base, _ := url.Parse("https://example.com/artikel")
	doc, err := Extract(page, base)
	if err != nil {
		t.Fatalf("%v", err)
	}
	if !strings.Contains(doc.HTML, "Dieser Absatz gehoert zum Artikel") {
		t.Fatalf("the article text is missing")
	}
	if strings.Contains(doc.HTML, "Menuepunkt") {
		t.Fatalf("the navigation survived:\n%s", doc.HTML)
	}
	if strings.Contains(doc.HTML, "Impressum") {
		t.Fatalf("the footer survived")
	}
	if doc.Title == "" {
		t.Fatalf("no title")
	}
	if doc.Share < MinShare || doc.Share > 1.01 {
		t.Fatalf("share %v is out of range", doc.Share)
	}
}

// TestAcceptIsTheSafetyNet: the net is the decision, so it is tested as one -
// three lines out of a page are a misidentification, most of the page is not.
func TestAcceptIsTheSafetyNet(t *testing.T) {
	cases := []struct {
		kept, whole int
		want        bool
		why         string
	}{
		{900, 1000, true, "almost the whole page"},
		{400, 1000, true, "exactly the threshold"},
		{399, 1000, false, "just below the threshold"},
		{3, 1000, false, "three lines out of a page"},
		{0, 1000, false, "nothing kept"},
		{100, 0, false, "a page without words"},
	}
	for _, c := range cases {
		if got := accept(c.kept, c.whole); got != c.want {
			t.Fatalf("accept(%d, %d) = %v, want %v (%s)", c.kept, c.whole, got, c.want, c.why)
		}
	}
}

// TestExtractOnAPageWithoutText: no words at all means no article, not a
// document of nothing.
func TestExtractOnAPageWithoutText(t *testing.T) {
	page := `<!doctype html><html><head><title>Leer</title></head><body><div></div></body></html>`
	base, _ := url.Parse("https://example.com/")
	if _, err := Extract(page, base); err == nil {
		t.Fatalf("an empty page became an article")
	}
}
