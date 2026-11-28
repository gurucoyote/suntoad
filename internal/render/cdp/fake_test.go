package cdp

import (
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// fakeBrowser is a CDP endpoint that answers the calls this package makes, so
// the transport, the call/answer pairing and the line building can be tested
// without a browser.
type fakeBrowser struct {
	hrefs   map[int]string
	dom     []domLine
	nodes   []axNode
	clicked []string
	keys    int
	selects []string
	// submitAnswer is what the submit script gets back: "form" or "key".
	submitAnswer string
	focused      []string
	inserted     []string
	noFocus      bool
}

// start runs the fake endpoint and returns its HTTP base address.
func (f *fakeBrowser) start(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/json/version") {
			ws := "ws://" + r.Host + "/devtools/browser/fake"
			fmt.Fprintf(w, `{"Browser":"Chrome/fake","webSocketDebuggerUrl":%q}`, ws)
			return
		}
		f.serveWS(t, w, r)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// serveWS does the server side of the handshake and then answers calls.
func (f *fakeBrowser) serveWS(t *testing.T, w http.ResponseWriter, r *http.Request) {
	key := r.Header.Get("Sec-WebSocket-Key")
	if key == "" {
		http.Error(w, "no key", http.StatusBadRequest)
		return
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "no hijack", http.StatusInternalServerError)
		return
	}
	conn, brw, err := hj.Hijack()
	if err != nil {
		return
	}
	defer conn.Close()
	h := sha1.New()
	h.Write([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	accept := base64.StdEncoding.EncodeToString(h.Sum(nil))
	fmt.Fprintf(conn, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: %s\r\n\r\n", accept)

	session := ""
	for {
		payload, opcode, err := readFrameFrom(brw.Reader)
		if err != nil {
			return
		}
		if opcode == 0x8 {
			return
		}
		var req struct {
			ID      int             `json:"id"`
			Method  string          `json:"method"`
			Params  json.RawMessage `json:"params"`
			Session string          `json:"sessionId"`
		}
		if err := json.Unmarshal(payload, &req); err != nil {
			continue
		}
		var params map[string]any
		_ = json.Unmarshal(req.Params, &params)

		result := "{}"
		switch req.Method {
		case "Input.dispatchKeyEvent":
			f.keys++
			result = `{}`
		case "Input.insertText":
			text, _ := params["text"].(string)
			f.inserted = append(f.inserted, text)
			result = `{}`
		case "Target.createTarget":
			result = `{"targetId":"t1"}`
		case "Target.attachToTarget":
			session = "s1"
			result = `{"sessionId":"s1"}`
		case "Accessibility.getFullAXTree":
			b, _ := json.Marshal(map[string]any{"nodes": f.nodes})
			result = string(b)
		case "DOM.getDocument":
			var root domNode
			for id, href := range f.hrefs {
				root.Children = append(root.Children, domNode{BackendID: id, NodeName: "A", Attributes: []string{"href", href}})
			}
			b, _ := json.Marshal(map[string]any{"root": root})
			result = string(b)
		case "Runtime.evaluate":
			expr, _ := params["expression"].(string)
			// The order matters: the DOM script names selectedIndex too.
			switch {
			case strings.Contains(expr, "const out = [];"):
				b, _ := json.Marshal(map[string]any{"result": map[string]any{"value": f.dom}})
				result = strings.Replace(string(b), `"value":null`, `"value":[]`, 1)
			case strings.Contains(expr, "const want ="):
				f.selects = append(f.selects, expr)
				answer := "null"
				for _, d := range f.dom {
					if d.Tag == "SELECT" {
						answer = "true"
					}
				}
				result = `{"result":{"value":` + answer + `}}`
			case strings.Contains(expr, "requestSubmit"):
				answer := f.submitAnswer
				if answer == "" {
					answer = "form"
				}
				result = `{"result":{"value":"` + answer + `"}}`
			case strings.Contains(expr, "e.focus()"):
				f.focused = append(f.focused, expr)
				result = `{"result":{"value":true}}`
				if f.noFocus {
					result = `{"result":{"value":false}}`
				}
			case strings.Contains(expr, "e.click()"):
				f.clicked = append(f.clicked, expr)
				result = `{"result":{"value":true}}`
			case strings.Contains(expr, "MutationObserver"):
				result = `{"result":{"value":true}}`
			case strings.Contains(expr, "document.title"):
				result = `{"result":{"value":["Fake-Seite","https://fake.test/seite"]}}`
			}
		}
		writeServerFrame(conn, []byte(fmt.Sprintf(`{"id":%d,"result":%s}`, req.ID, result)))
		if req.Method == "Page.navigate" {
			writeServerFrame(conn, []byte(fmt.Sprintf(`{"method":"Page.loadEventFired","sessionId":%q}`, session)))
		}
	}
}

// readFrameFrom reads one client frame from a buffered reader.
func readFrameFrom(r io.Reader) ([]byte, byte, error) {
	var head [2]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return nil, 0, err
	}
	opcode := head[0] & 0x0F
	masked := head[1]&0x80 != 0
	n := int(head[1] & 0x7F)
	switch n {
	case 126:
		var ext [2]byte
		if _, err := io.ReadFull(r, ext[:]); err != nil {
			return nil, 0, err
		}
		n = int(binary.BigEndian.Uint16(ext[:]))
	case 127:
		var ext [8]byte
		if _, err := io.ReadFull(r, ext[:]); err != nil {
			return nil, 0, err
		}
		n = int(binary.BigEndian.Uint64(ext[:]))
	}
	var mask [4]byte
	if masked {
		if _, err := io.ReadFull(r, mask[:]); err != nil {
			return nil, 0, err
		}
	}
	payload := make([]byte, n)
	if _, err := io.ReadFull(r, payload); err != nil {
		return nil, 0, err
	}
	if masked {
		for i := range payload {
			payload[i] ^= mask[i%4]
		}
	}
	return payload, opcode, nil
}

// writeServerFrame writes one unmasked frame.
func writeServerFrame(w io.Writer, payload []byte) {
	var head []byte
	head = append(head, 0x81)
	n := len(payload)
	switch {
	case n < 126:
		head = append(head, byte(n))
	case n <= 0xFFFF:
		head = append(head, 126, byte(n>>8), byte(n))
	default:
		head = append(head, 127)
		var b [8]byte
		binary.BigEndian.PutUint64(b[:], uint64(n))
		head = append(head, b[:]...)
	}
	w.Write(append(head, payload...))
}

// TestOpenThroughFakeBrowser: the whole way from dial to lines, with the
// protocol faked but the transport real.
func TestOpenThroughFakeBrowser(t *testing.T) {
	f := &fakeBrowser{
		dom: []domLine{
			{Text: "Ein Titel", Level: 1, Tag: "H1"},
			{Text: "Ein Absatz mit Text.", Tag: "P"},
			{Text: "Ein Link", Href: "https://fake.test/ziel", Tag: "A"},
			{Text: "Punkt", List: true, Tag: "LI"},
		},
	}
	base := f.start(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	page, err := Open(ctx, base, "https://fake.test/seite", 40)
	if err != nil {
		t.Fatal(err)
	}
	defer page.Close()
	if page.Title() != "Fake-Seite" {
		t.Fatalf("the title is %q", page.Title())
	}
	if page.URL() != "https://fake.test/seite" {
		t.Fatalf("the address is %q", page.URL())
	}
	lines := page.Lines()
	if len(lines) < 4 {
		t.Fatalf("%d lines: %+v", len(lines), lines)
	}
	if lines[0].Text != "Ein Titel" || lines[0].Level != 1 {
		t.Fatalf("the first line is %+v", lines[0])
	}
	// Blank lines separate the blocks now (suntoad-m0n): the content lines are
	// the ones with text.
	var inhalt []Line
	for _, l := range lines {
		if l.Text != "" {
			inhalt = append(inhalt, l)
		}
	}
	if len(inhalt) != 4 {
		t.Fatalf("the content is %+v", inhalt)
	}
	if inhalt[2].Link != "https://fake.test/ziel" {
		t.Fatalf("the link line is %+v", inhalt[2])
	}
	if !inhalt[3].List {
		t.Fatalf("the list line is %+v", inhalt[3])
	}
}

// TestLinesFromTreeFallback: the accessibility tree is used when the DOM gives
// nothing - InlineTextBox lines win over StaticText paragraphs, and heading
// levels and links come from the parents.
func TestLinesFromTreeFallback(t *testing.T) {
	nodes := []axNode{
		{NodeID: "1", Role: struct{ Value string }{Value: "paragraph"}, BackendID: 10},
		{NodeID: "2", ParentID: "1", Role: struct{ Value string }{Value: "StaticText"}, Name: struct{ Value string }{Value: "ganzer Absatz mit zwei Zeilen"}},
		{NodeID: "3", ParentID: "1", Role: struct{ Value string }{Value: "InlineTextBox"}, Name: struct{ Value string }{Value: "ganzer Absatz"}},
		{NodeID: "4", ParentID: "1", Role: struct{ Value string }{Value: "InlineTextBox"}, Name: struct{ Value string }{Value: "mit zwei Zeilen"}},
		{NodeID: "5", Role: struct{ Value string }{Value: "heading"}, BackendID: 11, Properties: []axProperty{{Name: "level", Value: axValue{Value: float64(3)}}}},
		{NodeID: "6", ParentID: "5", Role: struct{ Value string }{Value: "InlineTextBox"}, Name: struct{ Value string }{Value: "Eine kleine Ueberschrift"}},
	}
	lines := linesFromTree(nodes, map[int]string{})
	if len(lines) != 3 {
		t.Fatalf("%d lines: %+v", len(lines), lines)
	}
	if lines[0].Text != "ganzer Absatz" || lines[1].Text != "mit zwei Zeilen" {
		t.Fatalf("the lines are %+v", lines)
	}
	if lines[2].Level != 3 {
		t.Fatalf("the heading level is %d", lines[2].Level)
	}
}

// TestWrapText: greedy wrapping at spaces, long words broken.
func TestWrapText(t *testing.T) {
	got := wrapText("eins zwei drei vier", 9)
	want := []string{"eins zwei", "drei vier"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("wrapped %v", got)
	}
	// A word is never torn (suntoad-m0n): it stands alone, as long as it is.
	long := wrapText("abcdefghij", 4)
	if len(long) != 1 || long[0] != "abcdefghij" {
		t.Fatalf("long word wrapped %v", long)
	}
	mixed := wrapText("eins Donaudampfschifffahrt zwei", 10)
	if len(mixed) != 3 || mixed[1] != "Donaudampfschifffahrt" {
		t.Fatalf("the long word in a sentence: %v", mixed)
	}
	lines := wrapLines([]Line{{Text: "eins zwei drei", Level: 2, Link: "x"}}, 9)
	if len(lines) != 2 || lines[0].Level != 2 || lines[1].Level != 0 || lines[1].Link != "x" {
		t.Fatalf("wrapLines gave %+v", lines)
	}
}

// TestDialWithoutBrowser: no CDP there is an error, not a hang.
func TestDialWithoutBrowser(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	// A port that is closed: 1 is never a browser.
	_, err := Dial(ctx, "http://127.0.0.1:1")
	if err == nil {
		t.Fatal("dialing a closed port reported success")
	}
}

// TestRefGenCountsTheReads: a read that changes the page counts, a relayout does
// not - the Refs survive a new width (suntoad-6ao.7, platte 2).
func TestRefGenCountsTheReads(t *testing.T) {
	f := &fakeBrowser{dom: []domLine{{Text: "Text", Tag: "P", Ref: 1}}}
	base := f.start(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	page, err := Open(ctx, base, "https://fake.test/seite", 40)
	if err != nil {
		t.Fatal(err)
	}
	defer page.Close()
	first := page.RefGen()
	if first == 0 {
		t.Fatal("the first read did not count")
	}
	if err := page.Relayout(ctx, 60); err != nil {
		t.Fatal(err)
	}
	if page.RefGen() != first {
		t.Fatalf("a relayout counted as a new read: %d, want %d", page.RefGen(), first)
	}
	// A click reads the page again and the DOM may be another one: that counts.
	if err := page.Click(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if page.RefGen() != first+1 {
		t.Fatalf("after the click the generation is %d, want %d", page.RefGen(), first+1)
	}
}

// TestClickAddressesTheRef: a click names the element by its ref, so a key can
// press a button that has no address.
func TestClickAddressesTheRef(t *testing.T) {
	f := &fakeBrowser{dom: []domLine{{Text: "Senden", Tag: "BUTTON", Ref: 5, Click: true}}}
	base := f.start(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	page, err := Open(ctx, base, "https://fake.test/seite", 40)
	if err != nil {
		t.Fatal(err)
	}
	defer page.Close()
	if err := page.Click(ctx, 5); err != nil {
		t.Fatal(err)
	}
	if len(f.clicked) != 1 {
		t.Fatalf("%d clicks went out", len(f.clicked))
	}
	if !strings.Contains(f.clicked[0], "data-st-ref") || !strings.Contains(f.clicked[0], "5") {
		t.Fatalf("the click was %q", f.clicked[0])
	}
}

// mustJSON marshals a fake answer; a test helper may panic on its own data.
func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// TestBlankLinesBetweenParagraphs: a blank line separates paragraphs and
// headings, and never scatters a list or a row of links (suntoad-m0n).
func TestBlankLinesBetweenParagraphs(t *testing.T) {
	lines := wrapLines([]Line{
		{Text: "Titel", Level: 1, Tag: "H1"},
		{Text: "Absatz eins.", Tag: "P"},
		{Text: "Absatz zwei.", Tag: "P"},
		{Text: "Link", Link: "https://x.test/", Tag: "A"},
		{Text: "Punkt eins", List: true, Tag: "LI"},
		{Text: "Punkt zwei", List: true, Tag: "LI"},
		{Text: "Schluss.", Tag: "P"},
	}, 40)
	var shape []string
	for _, l := range lines {
		if l.Text == "" {
			shape = append(shape, "-")
			continue
		}
		shape = append(shape, string(l.Tag))
	}
	got := strings.Join(shape, " ")
	// A link or a list item is a row, not a paragraph: no gap before it, so a
	// navigation stays together.
	want := "H1 - P - P A LI LI - P"
	if got != want {
		t.Fatalf("the shape is %q, want %q", got, want)
	}
}
