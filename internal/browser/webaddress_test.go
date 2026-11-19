package browser

import "testing"

func TestWebAddress(t *testing.T) {
	cases := []struct{ in, want string }{
		{"example.com", "https://example.com"},
		{"lite.duckduckgo.com/lite/?q=vt100", "https://lite.duckduckgo.com/lite/?q=vt100"},
		{"https://example.com/x", "https://example.com/x"},
		{"testdata/probe.html", "testdata/probe.html"},
		{"page.go", "page.go"}, // eine Datei, die es gibt
		{"/tmp/x.html", "/tmp/x.html"},
		{"localhost:8099/x", "localhost:8099/x"},
	}
	for _, c := range cases {
		if got := WebAddress(c.in); got != c.want {
			t.Errorf("WebAddress(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
