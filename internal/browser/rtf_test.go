package browser

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gurucoyote/suntoad/fetch"
)

// rtfFile writes a small word processor document: one heading, one paragraph
// with a bold word, one list. The test must not depend on a converter being
// installed - that is exactly what the reader is for.
func rtfFile(t *testing.T) string {
	t.Helper()
	body := `{\rtf1\ansi\ansicpg1252\deff0{\fonttbl{\f0 Lora;}}` +
		`{\stylesheet{\s1 heading 1;}}` +
		`\pard\plain \s1 Kurzer Bericht\par` +
		`\pard Ein \b wichtiges\b0  Wort.\par` +
		`\pard{\pntext\f0 "\tab}\pn\pnlvlblt\li360 Erster Punkt\par`
	path := filepath.Join(t.TempDir(), "bericht.rtf")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestRTFFileIsReadAsAPage: RTF used to be shown as markup. Now it is a page
// like a Markdown file - the heading carries its level, the list is a list.
func TestRTFFileIsReadAsAPage(t *testing.T) {
	path := rtfFile(t)
	// A session is needed even for a local file: it carries the file root the
	// engine resolves relative pictures with.
	p, err := Load(context.Background(), fetch.New(), path, 60)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if p.Title != "Kurzer Bericht" {
		t.Errorf("title = %q, want the heading", p.Title)
	}
	text := pageText(p)
	for _, want := range []string{"Kurzer Bericht", "Ein wichtiges Wort.", "Erster Punkt"} {
		if !strings.Contains(text, want) {
			t.Errorf("the page does not show %q:\n%s", want, text)
		}
	}
	// The markup must not leak into the page: no control words, no braces.
	if strings.Contains(text, `\pard`) || strings.Contains(text, `\s1`) {
		t.Errorf("the page still contains RTF markup:\n%s", text)
	}
}
