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

// TestScriptRunsOnce guards the pass that mounts an app: the element index and
// the text come from one render, so a script that appends on load must not run
// twice. Measured on todomvc.com/examples/vue, where the old two-pass version
// showed two headers, two footers and two h3 in the element index.
func TestScriptRunsOnce(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(`<!doctype html><html lang="de"><head><title>Einmal</title></head>
<body>
<h1>Einmal</h1>
<p id="inhalt">Platzhalter</p>
<script>
  document.getElementById('inhalt').textContent = 'Vom Skript gesetzt';
  var p = document.createElement('p');
  p.textContent = 'Angehaengt';
  document.body.appendChild(p);
</script>
</body></html>`))
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := Load(ctx, fetch.New(), srv.URL+"/einmal", 60)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	text := pageText(p)
	if n := strings.Count(text, "Angehaengt"); n != 1 {
		t.Errorf("the script ran %d times, want 1:\n%s", n, text)
	}
	if !strings.Contains(text, "Vom Skript gesetzt") {
		t.Errorf("script output missing:\n%s", text)
	}
}

// TestUnnamedFieldStillHasAName checks the fallbacks in order: label element,
// aria-label, placeholder, then what the control is. A Vue app's bare input
// has none of the first three.
func TestUnnamedFieldStillHasAName(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(`<!doctype html><html lang="de"><head><title>Ohne Label</title></head>
<body>
<h1>Ohne Label</h1>
<input class="neu" type="text" placeholder="Was steht an?">
<input class="leer" type="password">
<textarea class="auchleer"></textarea>
</body></html>`))
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := Load(ctx, fetch.New(), srv.URL+"/ohne", 60)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	var labels []string
	for i := range p.Fields {
		labels = append(labels, p.Fields[i].Label)
	}
	if len(labels) != 3 {
		t.Fatalf("fields: %v, want three", labels)
	}
	if labels[0] != "Was steht an?" {
		t.Errorf("placeholder not used as label: %q", labels[0])
	}
	if labels[1] != "Passwort" {
		t.Errorf("unnamed password: %q, want Passwort", labels[1])
	}
	if labels[2] != "Mehrzeiliges Textfeld" {
		t.Errorf("unnamed textarea: %q, want Mehrzeiliges Textfeld", labels[2])
	}
}
