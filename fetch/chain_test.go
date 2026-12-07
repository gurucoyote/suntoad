package fetch

import (
	"context"
	"image"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gurucoyote/suntoad/textlayer"
)

// TestFetchedPageBecomesText is the chain the browser stands on, end to end on
// a local server: a fetched page is laid out and read back as lines and
// blocks. If this passes, "the network hands us something readable" is
// measured, not assumed.
func TestFetchedPageBecomesText(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(`<!doctype html><html lang="de"><head><title>Abrufprobe</title>
<style>body { font-family: sans-serif; font-size: 16px; margin: 40px; }</style></head><body>
<h1>Erste Ueberschrift</h1>
<p>Ein Absatz aus dem Netz mit einem <a href="/weiter">Verweis</a>.</p>
<h2>Zweite Ebene</h2>
<p>Noch ein Absatz.</p>
</body></html>`))
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	s := New()
	doc, err := s.Get(ctx, srv.URL+"/seite")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}

	scale, pageW, pageH := 72.0/96.0, 595.0, 842.0
	vp := image.Rect(0, 0, int(pageW/scale), int(pageH/scale))
	lay := s.Engine().LayoutDocument(ctx, doc, vp)
	if lay == nil {
		t.Fatal("LayoutDocument returned nil")
	}
	text := textlayer.Record(lay)

	var b strings.Builder
	for _, blk := range text.Blocks {
		b.WriteString(blk.Text)
		b.WriteString("\n")
	}
	got := b.String()
	for _, want := range []string{"Erste Ueberschrift", "Ein Absatz aus dem Netz", "Noch ein Absatz."} {
		if !strings.Contains(got, want) {
			t.Errorf("text is missing %q:\n%s", want, got)
		}
	}
	if len(text.Links) != 1 || text.Links[0].Href != srv.URL+"/weiter" {
		t.Errorf("link: got %+v, want one absolute link to /weiter", text.Links)
	}
	// Reading order: the h1 comes before the second h2.
	if strings.Index(got, "Erste Ueberschrift") > strings.Index(got, "Zweite Ebene") {
		t.Errorf("reading order broken:\n%s", got)
	}
}
