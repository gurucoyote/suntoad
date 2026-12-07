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

// TestFieldWithoutFormIsDrivenByItsScript is the acceptance of suntoad-kqj:
// a control bound to a keyup handler instead of a form is filled and the
// page's own handler runs, so its result shows up in the text.
func TestFieldWithoutFormIsDrivenByItsScript(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(`<!doctype html><html lang="de"><head><title>Ohne Formular</title></head>
<body>
<h1>Ohne Formular</h1>
<input id="neu" class="neu" type="text" placeholder="Was steht an?">
<script>
  document.getElementById('neu').addEventListener('keyup', function (e) {
    if (e.key !== 'Enter') { return; }
    var p = document.createElement('p');
    p.textContent = 'Eingetragen: ' + e.target.value;
    document.body.appendChild(p);
  });
</script>
</body></html>`))
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	s := fetch.New()
	p, err := Load(ctx, s, srv.URL+"/ohne", 60)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(p.Fields) != 1 {
		t.Fatalf("fields: %d, want 1", len(p.Fields))
	}
	f := &p.Fields[0]
	if f.Form >= 0 {
		t.Fatalf("field claims a form (%d), the test needs one without", f.Form)
	}
	np, err := p.PressField(ctx, s, f, "Brot kaufen")
	if err != nil {
		t.Fatalf("PressField: %v", err)
	}
	text := pageText(np)
	if !strings.Contains(text, "Eingetragen: Brot kaufen") {
		t.Errorf("the page's own handler did not run:\n%s", text)
	}
}
