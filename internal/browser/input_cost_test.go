package browser

import (
	"context"
	"image"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-webengine/engine"
	"github.com/go-webengine/engine/dom"

	"github.com/gurucoyote/suntoad/fetch"
)

const inputPage = `<!doctype html><html lang="de"><head><title>Eingabe</title></head>
<body>
<h1>Eingabe</h1>
<input id="f" type="text" value="alt">
<input id="c" type="checkbox">
<p id="out">nichts</p>
<button id="b">Knopf</button>
<script>
  document.getElementById('b').addEventListener('click', function () {
    document.getElementById('out').textContent = 'Knopfklick angekommen';
  });
  document.getElementById('c').addEventListener('click', function (e) {
    document.getElementById('out').textContent = 'Klick am Kasten, checked=' + e.target.checked;
  });
</script>
</body></html>`

// mountPage parses the HTML fresh and opens a live document on it, the way
// PressField does. Measured: a second OpenDocument on an already-parsed tree
// does NOT run the page's scripts again, so a reused tree carries no
// listeners.
func mountPage(t *testing.T, ctx context.Context, e *engine.Engine, html, url string, vp image.Rectangle) (*dom.Node, *engine.LiveDocument) {
	t.Helper()
	root, err := dom.Parse(html)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	d := &engine.Document{URL: url, Title: "Eingabe", Root: root, HTML: html}
	live, err := e.OpenDocument(ctx, d, vp)
	if err != nil {
		t.Fatalf("OpenDocument: %v", err)
	}
	return root, live
}

// TestInputCostAndCheckbox measures what Martin asked on 2026-11-19: what one
// keystroke costs, and whether a click on a checkbox toggles it.
func TestInputCostAndCheckbox(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(inputPage))
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	s := fetch.New()
	e := s.Engine()
	vp := image.Rect(0, 0, 640, 1200)
	url := srv.URL + "/eingabe"

	root, live := mountPage(t, ctx, e, inputPage, url, vp)
	f := findID(root, "f")
	start := time.Now()
	if _, _, err := live.Focus(ctx, f); err != nil {
		t.Fatalf("Focus: %v", err)
	}
	focusCost := time.Since(start)
	start = time.Now()
	if _, _, err := live.Type(ctx, f, "abcdefghij"); err != nil {
		t.Fatalf("Type: %v", err)
	}
	ten := time.Since(start)
	t.Logf("Focus: %s, zehn Zeichen: %s (%.0f ms je Zeichen), Wert danach %q",
		focusCost, ten, float64(ten.Milliseconds())/10, f.Attr["value"])
	if f.Attr["value"] != "altabcdefghij" {
		t.Errorf("Type appended where the test assumed it: %q", f.Attr["value"])
	}
	start = time.Now()
	if _, _, err := live.Backspace(ctx, f); err != nil {
		t.Fatalf("Backspace: %v", err)
	}
	t.Logf("ein Backspace: %s, Wert danach %q", time.Since(start), f.Attr["value"])
	live.Close()

	root, live = mountPage(t, ctx, e, inputPage, url, vp)
	c := findID(root, "c")
	if _, _, _, err := live.Click(ctx, c); err != nil {
		t.Fatalf("Click checkbox: %v", err)
	}
	t.Logf("Kasten: checked-Attribut=%q (leer heisst nicht gesetzt), Absatz sagt %q",
		c.Attr["checked"], textOf(findID(root, "out")))
	live.Close()

	root, live = mountPage(t, ctx, e, inputPage, url, vp)
	b := findID(root, "b")
	if _, _, _, err := live.Click(ctx, b); err != nil {
		t.Fatalf("Click button: %v", err)
	}
	t.Logf("Knopf: Absatz sagt %q", textOf(findID(root, "out")))
	live.Close()
}
