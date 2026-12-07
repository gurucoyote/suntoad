package browser

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gurucoyote/suntoad/fetch"
)

// TestClickFieldTogglesCheckbox is the acceptance of suntoad-ihr.7: the engine
// fires the events but has no default action, so the browser flips the state
// itself and the page sees it, both through "click" and through "change".
func TestClickFieldTogglesCheckbox(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(`<!doctype html><html lang="de"><head><title>Kasten</title></head>
<body>
<h1>Kasten</h1>
<input id="k" type="checkbox" name="erledigt">
<p id="out">nichts</p>
<script>
  // Zwei Wege, wie Seiten einen Kasten beobachten: click und change.
  document.getElementById('k').addEventListener('click', function (e) {
    document.getElementById('aus1').textContent = 'click: checked=' + e.target.checked;
  });
  document.getElementById('k').addEventListener('change', function (e) {
    document.getElementById('aus2').textContent = 'change: checked=' + e.target.checked;
  });
</script>
<p id="aus1">-</p>
<p id="aus2">-</p>
</body></html>`))
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	s := fetch.New()
	p, err := Load(ctx, s, srv.URL+"/kasten", 70)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(p.Fields) != 1 {
		t.Fatalf("fields: %d, want 1", len(p.Fields))
	}
	f := &p.Fields[0]
	if f.Type != "checkbox" {
		t.Fatalf("field type %q, want checkbox", f.Type)
	}
	np, changed, err := p.ClickField(ctx, s, f)
	if err != nil {
		t.Fatalf("ClickField: %v", err)
	}
	if !changed {
		t.Errorf("the click changed nothing on the page")
	}
	text := pageText(np)
	if !strings.Contains(text, "click: checked=true") {
		t.Errorf("the page's click handler saw no checked state:\n%s", text)
	}
	if !strings.Contains(text, "change: checked=true") {
		t.Errorf("change did not reach the page:\n%s", text)
	}
	// The state has to survive into the new page, so a later submit sends it.
	if len(np.Fields) != 1 || np.Fields[0].Value != "on" {
		t.Errorf("field value after the click: %+v", np.Fields)
	}
}

// TestClickFieldButtonRunsHandler checks a button outside any form: Enter
// reaches the page's own click handler.
func TestClickFieldButtonRunsHandler(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(`<!doctype html><html lang="de"><head><title>Knopf</title></head>
<body>
<h1>Knopf</h1>
<button id="b" type="button">Mehr anzeigen</button>
<p id="out">nichts</p>
<script>
  document.getElementById('b').onclick = function () {
    document.getElementById('out').textContent = 'mehr Inhalt aufgedeckt';
  };
</script>
</body></html>`))
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	s := fetch.New()
	p, err := Load(ctx, s, srv.URL+"/knopf", 70)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	var btn *Field
	for i := range p.Fields {
		if p.Fields[i].Type == "button" || p.Fields[i].Type == "submit" {
			btn = &p.Fields[i]
		}
	}
	if btn == nil {
		t.Fatalf("no button field: %+v", p.Fields)
	}
	np, changed, err := p.ClickField(ctx, s, btn)
	if err != nil {
		t.Fatalf("ClickField: %v", err)
	}
	if !changed {
		t.Errorf("the click changed nothing")
	}
	if !strings.Contains(pageText(np), "mehr Inhalt aufgedeckt") {
		t.Errorf("the button's handler did not run:\n%s", pageText(np))
	}
}

// TestClickFieldReportsSilence is the counter-case: a button whose handler
// changes nothing must be reported, not hidden.
func TestClickFieldReportsSilence(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(`<!doctype html><html lang="de"><head><title>Still</title></head>
<body>
<h1>Still</h1>
<button id="b" type="button">Tut nichts</button>
</body></html>`))
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	s := fetch.New()
	p, err := Load(ctx, s, srv.URL+"/still", 70)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	f := &p.Fields[0]
	_, changed, err := p.ClickField(ctx, s, f)
	if err != nil {
		t.Fatalf("ClickField: %v", err)
	}
	if changed {
		t.Errorf("a button without a handler reported a change")
	}
}
