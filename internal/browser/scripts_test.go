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

// TestScriptsRunInTheLayout settles a question by measurement, because it was
// answered wrong once in a session report: the browser's path does run the
// page's JavaScript. LayoutDocument runs the engine's cascade, JavaScript
// settle, layout pipeline, so text a script writes reaches the display.
//
// If this ever fails, the browser shows the pre-script page and the report
// that says "JavaScript runs" becomes false.
func TestScriptsRunInTheLayout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(`<!doctype html><html lang="de"><head><title>Skript</title></head>
<body>
<h1>Vor dem Skript</h1>
<p id="ziel">Platzhalter</p>
<script>
  document.getElementById('ziel').textContent = 'Vom Skript gesetzt';
</script>
</body></html>`))
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := Load(ctx, fetch.New(), srv.URL+"/skript", 60)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	got := pageText(p)
	if !strings.Contains(got, "Vom Skript gesetzt") {
		t.Errorf("script output missing, the layout shows the pre-script page:\n%s", got)
	}
	if strings.Contains(got, "Platzhalter") {
		t.Errorf("the pre-script text is still there:\n%s", got)
	}
}
