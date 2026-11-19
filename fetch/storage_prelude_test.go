package fetch

import (
	"context"
	"image"
	"strings"
	"testing"
	"time"

	"github.com/go-webengine/engine"
	"github.com/go-webengine/engine/dom"
)

// openHTML opens a live document for html at url and returns it with its root.
func openHTML(t *testing.T, ctx context.Context, e *engine.Engine, url, html string) (*engine.LiveDocument, *dom.Node) {
	t.Helper()
	root, err := dom.Parse(html)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	d := &engine.Document{URL: url, Title: "probe", Root: root, HTML: html}
	live, err := e.OpenDocument(ctx, d, image.Rect(0, 0, 400, 600))
	if err != nil {
		t.Fatalf("OpenDocument: %v", err)
	}
	return live, root
}

func textOfBlock(n *dom.Node) string {
	var sb strings.Builder
	var walk func(*dom.Node)
	walk = func(x *dom.Node) {
		if x == nil {
			return
		}
		if x.Type == dom.Text {
			sb.WriteString(x.Text)
		}
		for _, c := range x.Children {
			walk(c)
		}
	}
	walk(n)
	return sb.String()
}

// TestStoragePreludeSeedsBeforePageScripts measures the way the profile could
// persist localStorage without touching the engine: a script injected at the
// top of the page sets the values before the page's own scripts run.
func TestStoragePreludeSeedsBeforePageScripts(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	e := engine.New()

	const page = `<!doctype html><html><head>
<script>localStorage.setItem("warenkorb","3 artikel");localStorage.setItem("sprache","de");document.cookie="sitzung=abc123; path=/"</script>
</head><body>
<p id="out">nichts</p>
<script>
  document.getElementById("out").textContent = "korb=" + localStorage.getItem("warenkorb") + " sprache=" + localStorage.getItem("sprache") + " cookie=" + document.cookie;
</script>
</body></html>`

	live, root := openHTML(t, ctx, e, "http://laden.test/a", page)
	text := textOfBlock(root)
	live.Close()
	t.Logf("Absatz: %q", text)
	if !strings.Contains(text, "korb=3 artikel") || !strings.Contains(text, "sprache=de") {
		t.Errorf("the prelude did not seed localStorage before the page's scripts: %q", text)
	}
	if !strings.Contains(text, "cookie=sitzung=abc123") {
		t.Errorf("the prelude did not seed document.cookie: %q", text)
	}

	// And the dump side: can a host read the area back as JSON after settling?
	live2, _ := openHTML(t, ctx, e, "http://laden.test/a", page)
	dump, err := live2.Eval(`(function(){var o={};for(var i=0;i<localStorage.length;i++){var k=localStorage.key(i);o[k]=localStorage.getItem(k)}return JSON.stringify(o)})()`)
	if err != nil {
		t.Fatalf("dump: %v", err)
	}
	t.Logf("dump: %v", dump)
	if s, ok := dump.(string); !ok || !strings.Contains(s, "warenkorb") {
		t.Errorf("dump did not return the keys: %v", dump)
	}
	live2.Close()
}
