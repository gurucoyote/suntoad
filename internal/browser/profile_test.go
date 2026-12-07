package browser

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gurucoyote/suntoad/fetch"
	"github.com/gurucoyote/suntoad/profile"
)

// TestProfileCarriesLocalStorageBetweenLoads is the acceptance of the profile's
// storage half end to end: what a page writes in one load is on disk, and the
// next load's own scripts find it before they run.
func TestProfileCarriesLocalStorageBetweenLoads(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())

	const page = `<!doctype html><html lang="de"><head><title>Laden</title></head>
<body>
<h1>Laden</h1>
<p id="out">nichts</p>
<script>
  var k = localStorage.getItem('warenkorb');
  document.getElementById('out').textContent = k ? ('gelesen=' + k) : 'leer';
  if (!k) { localStorage.setItem('warenkorb', '3 artikel'); }
</script>
</body></html>`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(page))
	}))
	defer srv.Close()

	prof, err := profile.Open("test")
	if err != nil {
		t.Fatalf("profile: %v", err)
	}
	sess := fetch.New()
	sess.Client().Jar = prof.Jar()
	sess.SetStore(prof)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	first, err := Load(ctx, sess, srv.URL+"/laden", 70)
	if err != nil {
		t.Fatalf("Load 1: %v", err)
	}
	if !strings.Contains(pageText(first), "leer") {
		t.Errorf("first load should find empty storage:\n%s", pageText(first))
	}
	origin := profile.OriginOf(first.URL)
	got := prof.Storage(origin)
	if got["warenkorb"] != "3 artikel" {
		t.Fatalf("storage after the first load: %#v (origin %q)", got, origin)
	}

	second, err := Load(ctx, sess, srv.URL+"/laden", 70)
	if err != nil {
		t.Fatalf("Load 2: %v", err)
	}
	if !strings.Contains(pageText(second), "gelesen=3 artikel") {
		t.Errorf("the second load's scripts did not see the stored value:\n%s", pageText(second))
	}

	// And the same after a restart: new session, same profile on disk.
	if err := prof.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	reopened, err := profile.Open("test")
	if err != nil {
		t.Fatalf("profile reopen: %v", err)
	}
	sess2 := fetch.New()
	sess2.Client().Jar = reopened.Jar()
	sess2.SetStore(reopened)
	third, err := Load(ctx, sess2, srv.URL+"/laden", 70)
	if err != nil {
		t.Fatalf("Load 3: %v", err)
	}
	if !strings.Contains(pageText(third), "gelesen=3 artikel") {
		t.Errorf("after reopening the profile the value is gone:\n%s", pageText(third))
	}
}
