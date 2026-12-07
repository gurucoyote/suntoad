package main

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gurucoyote/suntoad/internal/acp"
	"github.com/gurucoyote/suntoad/internal/transcript"
	"github.com/gurucoyote/suntoad/profile"
)

// TestSaveImageStoresOnce: a picture the agent sends is stored where a reader
// can open it, and the same bytes twice cost one file, not two.
func TestSaveImageStoresOnce(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "images")
	data := base64.StdEncoding.EncodeToString([]byte("nicht wirklich ein PNG"))

	path, size, err := saveImage(dir, data, "image/png")
	if err != nil {
		t.Fatalf("saveImage: %v", err)
	}
	if size != 22 {
		t.Errorf("Groesse %d, erwartet 22", size)
	}
	if !strings.HasSuffix(path, ".png") {
		t.Errorf("Name ohne .png: %s", path)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "nicht wirklich ein PNG" {
		t.Fatalf("Datei: %q, %v", got, err)
	}

	again, size2, err := saveImage(dir, data, "image/png")
	if err != nil || again != path || size2 != size {
		t.Fatalf("zweiter Aufruf: %q %d %v", again, size2, err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("%d Dateien, erwartet 1", len(entries))
	}
}

// TestSaveImageRejectsBrokenData: broken base64 is said, not guessed.
func TestSaveImageRejectsBrokenData(t *testing.T) {
	if _, _, err := saveImage(t.TempDir(), "###", "image/png"); err == nil {
		t.Fatal("kaputte Daten ohne Fehler")
	}
}

// TestImageLineIsShortAndHearable: the line is the whole answer, so it carries
// path and size and nothing a screenreader reads twice.
func TestImageLineIsShortAndHearable(t *testing.T) {
	cases := []struct {
		path string
		size int
		want string
	}{
		{"/tmp/a.png", 0, "Image: /tmp/a.png"},
		{"/tmp/a.png", 512, "Image: /tmp/a.png, 512 B"},
		{"/tmp/a.png", 43 * 1024, "Image: /tmp/a.png, 43 KB"},
		{"/tmp/a.png", 3 * 1024 * 1024, "Image: /tmp/a.png, 3.0 MB"},
	}
	for _, c := range cases {
		if got := imageLine(c.path, c.size); got != c.want {
			t.Errorf("imageLine(%d) = %q, erwartet %q", c.size, got, c.want)
		}
	}
}

// TestShowAgentImageFromBytes: a picture with bytes lands in the profile's
// images folder, and the conversation gets its line.
func TestShowAgentImageFromBytes(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	prof, err := profile.Open("test")
	if err != nil {
		t.Fatal(err)
	}
	dir := prof.Dir()
	a := &app{prof: prof}
	sess := &transcript.Session{}
	a.showAgentImage(sess, &acp.Image{
		Data:     base64.StdEncoding.EncodeToString([]byte("bytes")),
		MimeType: "image/jpeg",
	})
	if len(sess.Blocks) != 1 {
		t.Fatalf("%d Bloecke, erwartet 1", len(sess.Blocks))
	}
	text := sess.Blocks[0].Text
	if !strings.HasPrefix(text, "Image: "+filepath.Join(dir, "images")+string(os.PathSeparator)) {
		t.Errorf("Zeile: %q", text)
	}
	if !strings.HasSuffix(text, ", 5 B") {
		t.Errorf("Groesse fehlt: %q", text)
	}
	// Prose after the picture must not grow onto its line.
	appendToBlock(sess, transcript.KindAssistant, "hier die Beschreibung")
	if len(sess.Blocks) != 2 || sess.Blocks[1].Text != "hier die Beschreibung" {
		t.Fatalf("Prosa haengt am Bild: %+v", sess.Blocks)
	}
}

// TestShowAgentImageFromFile: a picture the agent points at is named with its
// size, and nothing is copied.
func TestShowAgentImageFromFile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "bild.png")
	if err := os.WriteFile(file, make([]byte, 2048), 0o644); err != nil {
		t.Fatal(err)
	}
	a := &app{}
	sess := &transcript.Session{}
	a.showAgentImage(sess, &acp.Image{URI: "file://" + file})
	if len(sess.Blocks) != 1 {
		t.Fatalf("%d Bloecke", len(sess.Blocks))
	}
	if got, want := sess.Blocks[0].Text, "Image: "+file+", 2 KB"; got != want {
		t.Errorf("Zeile %q, erwartet %q", got, want)
	}
}
