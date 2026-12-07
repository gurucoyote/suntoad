package browser

// Reading the text in a picture, on request (suntoad-rnj).

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gurucoyote/suntoad/fetch"
	"github.com/gurucoyote/suntoad/internal/ocrtest"
)

// TestPictureTextReadsAPicture: the words in an image arrive as HTML paragraphs,
// and the same picture read again comes from the cache.
func TestPictureTextReadsAPicture(t *testing.T) {
	requireModels(t)
	t.Setenv("SUNTOAD_STATE_HOME", t.TempDir())
	NoOCRCache = false
	defer func() { NoOCRCache = false }()
	addr := "file://" + ocrtest.TextPNG(t, "Hallo Welt", "Zweite Zeile")
	var said []string
	html, err := PictureText(context.Background(), fetch.New(), addr, func(msg string) { said = append(said, msg) })
	if err != nil {
		t.Fatalf("PictureText: %v", err)
	}
	if !strings.Contains(html, "Hallo Welt") {
		t.Errorf("the words in the picture are not in the page:\n%s", html)
	}
	// It says what it is doing: a second of silence is fine, an unexplained one
	// is not.
	joined := strings.Join(said, " ")
	if !strings.Contains(joined, "reading the picture") {
		t.Errorf("nothing was said about reading the picture: %v", said)
	}
	// The second time costs nothing.
	said = nil
	if _, err := PictureText(context.Background(), fetch.New(), addr, func(msg string) { said = append(said, msg) }); err != nil {
		t.Fatalf("second PictureText: %v", err)
	}
	if !strings.Contains(strings.Join(said, " "), "from the cache") {
		t.Errorf("the second read did not come from the cache: %v", said)
	}
}

// TestPictureTextOnAHtmlPage: the same for a picture a page points at - the
// address a line carries is what the key works with.
func TestPictureTextRefusesSomethingThatIsNotAPicture(t *testing.T) {
	requireModels(t)
	t.Setenv("SUNTOAD_STATE_HOME", t.TempDir())
	raw := filepath.Join("..", "..", "testdata", "probe.html")
	abs, err := filepath.Abs(raw)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := PictureText(context.Background(), fetch.New(), "file://"+abs, nil); err == nil {
		t.Error("a html file was accepted as a picture")
	}
}
