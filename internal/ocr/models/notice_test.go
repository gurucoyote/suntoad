package models

// The OFL asks for the copyright line and the licence to travel with the font.
// We do not type them: they are read from the font program's own name table, so a
// different face brings its own terms.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestFontNoticeNamesTheFace: the notice names the face, its licence and the
// copyright line, taken from the program itself.
func TestFontNoticeNamesTheFace(t *testing.T) {
	dir, err := Dir()
	if err != nil {
		t.Skipf("no model folder: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "NotoSansSC.ttf")); err != nil {
		t.Skip("the chinese face is not there")
	}
	writeFontNotice(dir, nil)
	raw, err := os.ReadFile(filepath.Join(dir, NoticeName))
	if err != nil {
		t.Fatalf("no notice written: %v", err)
	}
	text := string(raw)
	for _, want := range []string{"Noto Sans SC", "SIL Open Font License", "Copyright", "Reserved Font Name"} {
		if !strings.Contains(text, want) {
			t.Errorf("the notice does not carry %q:\n%s", want, text)
		}
	}
}

// TestFontNoticeWithoutFaces: a folder without faces gets no file - an empty
// notice would claim something nobody can check.
func TestFontNoticeWithoutFaces(t *testing.T) {
	dir := t.TempDir()
	writeFontNotice(dir, nil)
	if _, err := os.Stat(filepath.Join(dir, NoticeName)); err == nil {
		t.Error("a notice was written for a folder without faces")
	}
}
