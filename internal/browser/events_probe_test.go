package browser

import (
	"context"
	"image"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-webengine/engine"
	"github.com/go-webengine/engine/dom"

	"github.com/gurucoyote/suntoad/fetch"
	"github.com/gurucoyote/suntoad/textlayer"
)

func findID(n *dom.Node, id string) *dom.Node {
	if n == nil {
		return nil
	}
	if n.Type == dom.Element && n.Attr["id"] == id {
		return n
	}
	for _, c := range n.Children {
		if got := findID(c, id); got != nil {
			return got
		}
	}
	return nil
}

// TestEngineFiresEventHandlers measures Martin's question of 2026-11-19: can
// the engine's goja react to events - onclick, addEventListener, bubbling?
// Three shapes on one page, each clicked through the engine's own Click:
// an inline onclick attribute, a property assignment, and a delegated
// listener on a container.
func TestEngineFiresEventHandlers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(`<!doctype html><html lang="de"><head><title>Klick</title></head>
<body>
<h1>Klick</h1>
<div id="huelle">
  <button id="attr" onclick="document.getElementById('out').textContent = 'A: Inline-Attribut gefeuert'">Knopf A</button>
  <button id="prop">Knopf B</button>
  <button id="deleg">Knopf C</button>
</div>
<p id="out">nichts</p>
<script>
  document.getElementById('prop').onclick = function () {
    document.getElementById('out').textContent = 'B: onclick-Eigenschaft gefeuert';
  };
  document.getElementById('huelle').addEventListener('click', function (e) {
    if (e.target.id === 'deleg') {
      document.getElementById('out').textContent = 'C: delegiert gefeuert, bubbles=' + e.bubbles;
    }
  });
</script>
</body></html>`))
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	s := fetch.New()
	e := s.Engine()
	doc, err := s.Get(ctx, srv.URL+"/klick")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	vp := image.Rect(0, 0, 640, 1500)

	for _, tc := range []struct{ id, want string }{
		{"attr", "A: Inline-Attribut gefeuert"},
		{"prop", "B: onclick-Eigenschaft gefeuert"},
		{"deleg", "C: delegiert gefeuert, bubbles=true"},
	} {
		root, err := dom.Parse(doc.HTML)
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		d := &engine.Document{URL: doc.URL, Title: doc.Title, Root: root, HTML: doc.HTML}
		live, err := e.OpenDocument(ctx, d, vp)
		if err != nil {
			t.Fatalf("OpenDocument: %v", err)
		}
		btn := findID(root, tc.id)
		if btn == nil {
			t.Fatalf("button %s not found", tc.id)
		}
		if _, _, _, err := live.Click(ctx, btn); err != nil {
			t.Fatalf("Click %s: %v", tc.id, err)
		}
		live.Close()

		wasNoJS := e.DisableJS
		e.DisableJS = true
		lay := e.LayoutDocument(ctx, d, vp)
		e.DisableJS = wasNoJS
		var text strings.Builder
		for _, b := range textlayer.Record(lay).Blocks {
			text.WriteString(b.Text + "\n")
		}
		got := strings.Contains(text.String(), tc.want)
		t.Logf("%s: %v", tc.id, got)
		if tc.id == "attr" && got {
			t.Logf("Inline-Attribute feuern jetzt - die Einschraenkung in docs/messungen.md ist ueberholt")
		}
		if tc.id != "attr" && !got {
			t.Errorf("%s did not fire:\n%s", tc.id, text.String())
		}
	}
}
