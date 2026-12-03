package acp

import (
	"encoding/json"
	"testing"
)

// TestDecodeContentReadsPictures: an agent's answer can be a picture, not prose.
// st must recognise it, because otherwise the block falls away silently and a
// blind reader never learns that something was sent (docs/acp-live.md).
func TestDecodeContentReadsPictures(t *testing.T) {
	cases := []struct {
		name  string
		raw   string
		text  string
		image bool
		data  string
		uri   string
		mime  string
	}{
		{
			name: "text block",
			raw:  `{"type":"text","text":"zwei Worte"}`,
			text: "zwei Worte",
		},
		{
			name:  "image block with bytes",
			raw:   `{"type":"image","data":"aGVsbG8=","mimeType":"image/png"}`,
			image: true, data: "aGVsbG8=", mime: "image/png",
		},
		{
			name:  "image block as file",
			raw:   `{"type":"image","uri":"file:///tmp/bild.png","mimeType":"image/png"}`,
			image: true, uri: "file:///tmp/bild.png", mime: "image/png",
		},
		{
			name:  "list of blocks",
			raw:   `[{"type":"text","text":"hier:"},{"type":"image","uri":"file:///tmp/a.jpg"}]`,
			text:  "hier:",
			image: true, uri: "file:///tmp/a.jpg",
		},
		{
			name: "image without content is text, not an error",
			raw:  `{"type":"image"}`,
			text: "",
		},
		{
			name: "empty",
			raw:  ``,
			text: "",
		},
		{
			name: "not json",
			raw:  `"nur ein Wort"`,
			text: "",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			text, img := decodeContent(json.RawMessage(c.raw))
			if text != c.text {
				t.Errorf("Text: %q, erwartet %q", text, c.text)
			}
			if (img != nil) != c.image {
				t.Fatalf("Bild: %v, erwartet %v", img != nil, c.image)
			}
			if img == nil {
				return
			}
			if img.Data != c.data || img.URI != c.uri || img.MimeType != c.mime {
				t.Errorf("Bild: %+v", *img)
			}
		})
	}
}
