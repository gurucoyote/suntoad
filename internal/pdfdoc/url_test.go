package pdfdoc

// suntoad-0u7: a page built from an address resolves what it points at over
// http - its external script above all. From a file the engine cannot fetch a
// script (it only speaks http(s)), and a page whose text the script writes came
// out almost empty. A local server makes that difference visible without the
// network.
//
// The test reads the numbers the build reports rather than the PDF's text: a
// PDF stores glyph ids, not letters, so counting words there would need a
// third-party extractor. Glyphs drawn and images placed say the same thing, and
// docs/messungen.md has the word count of the same page from pdftotext.

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gurucoyote/suntoad/fetch"
)

const urlPage = `<!doctype html><html lang="de"><head><meta charset="utf-8">
<title>Liste aus dem Skript</title></head>
<body>
<h1>Einkaufsliste</h1>
<div id="platz">noch nichts</div>
<img src="/bild.png" alt="Ein Kaestchen">
<script src="/app.js"></script>
</body></html>`

const urlScript = `var d = document.getElementById("platz");
d.textContent = "";
["Eintrag eins", "Eintrag zwei", "Eintrag drei"].forEach(function (t) {
	var p = document.createElement("p");
	p.textContent = t;
	d.appendChild(p);
});
`

func urlServer(t *testing.T) *httptest.Server {
	return urlServerUA(t, nil)
}

// urlServerUA is urlServer, with a hint at the user agent each script request
// carried: the layout must speak with the session's voice, or a page served
// differently per client would be laid out as a different page than the one
// that was fetched.
func urlServerUA(t *testing.T, ua func(string)) *httptest.Server {
	t.Helper()
	// A real PNG: the engine decodes what it fetches, and an empty file would
	// quietly become no image at all.
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for x := range 8 {
		for y := range 8 {
			img.Set(x, y, color.RGBA{R: 30, G: 120, B: 200, A: 255})
		}
	}
	var pngBytes bytes.Buffer
	if err := png.Encode(&pngBytes, img); err != nil {
		t.Fatalf("png: %v", err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(urlPage))
	})
	mux.HandleFunc("/app.js", func(w http.ResponseWriter, r *http.Request) {
		if ua != nil {
			ua(r.UserAgent())
		}
		w.Header().Set("Content-Type", "application/javascript")
		w.Write([]byte(urlScript))
	})
	mux.HandleFunc("/bild.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write(pngBytes.Bytes())
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestBuildURLResolvesTheScriptAndTheImage(t *testing.T) {
	var agents []string
	srv := urlServerUA(t, func(a string) { agents = append(agents, a) })
	out := filepath.Join(t.TempDir(), "url.pdf")
	stats, _, err := BuildURL(srv.URL+"/", out, Options{Tagged: true})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	// The page's own text is "Einkaufsliste" and "noch nichts"; the three list
	// entries come from the script. Compared against the same page from a file,
	// which cannot reach the script at all.
	if stats.Images != 1 {
		t.Errorf("Stats.Images = %d: /bild.png was not fetched over http", stats.Images)
	}
	pdf, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read pdf: %v", err)
	}
	if !strings.Contains(string(pdf), "/Subtype /Image") {
		t.Error("no image object in the PDF")
	}
	if stats.Controls != 0 {
		t.Errorf("Stats.Controls = %d on a page without controls", stats.Controls)
	}
	// The engine fetched the script itself, with the session's user agent.
	if len(agents) == 0 {
		t.Fatal("the page's script was never requested")
	}
	if want := fetch.New().UserAgent(); agents[0] != want {
		t.Errorf("script request carried %q, the session says %q", agents[0], want)
	}
}

// The same page from a file: the engine cannot fetch /app.js over file://, so
// the list stays empty and the image stays out. That is the gap the URL entry
// closes, and this test keeps it from being forgotten.
func TestFileBuildCannotRunAnExternalScript(t *testing.T) {
	srv := urlServer(t)
	res, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer res.Body.Close()
	var html bytes.Buffer
	if _, err := html.ReadFrom(res.Body); err != nil {
		t.Fatalf("read: %v", err)
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "seite.html")
	if err := os.WriteFile(src, html.Bytes(), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	fromFile, _, err := BuildWith(src, filepath.Join(dir, "datei.pdf"), Options{Tagged: true})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	fromURL, _, err := BuildURL(srv.URL+"/", filepath.Join(dir, "url.pdf"), Options{Tagged: true})
	if err != nil {
		t.Fatalf("build url: %v", err)
	}
	if fromURL.Glyphs <= fromFile.Glyphs {
		t.Errorf("URL build drew %d glyphs, file build %d: no difference, so the measurement this ticket rests on no longer holds",
			fromURL.Glyphs, fromFile.Glyphs)
	}
	if fromFile.Images != 0 {
		t.Errorf("the file build placed %d images; it should not reach /bild.png", fromFile.Images)
	}
}
