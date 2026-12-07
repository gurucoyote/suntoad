package textpdf

// The fallback face closes the gap suntoad-dkj found - and it does it per
// character: a German line with one Chinese character keeps the German face for
// everything except that character. Switching the whole line would change the
// look of the words beside the gap, which have no part in it.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gurucoyote/suntoad/internal/ocr/blocks"
	ocrmodels "github.com/gurucoyote/suntoad/internal/ocr/models"
	"github.com/gurucoyote/suntoad/internal/webfonts"
)

// askFor reads the face of a script out of the model folder, like stocr does,
// but without any network.
func askFor(t *testing.T) func(missing []rune) ([]byte, string, error) {
	t.Helper()
	dir, err := ocrmodels.Dir()
	if err != nil {
		t.Skipf("no model folder: %v", err)
	}
	return func(missing []rune) ([]byte, string, error) {
		script := webfonts.ScriptOf(missing[0])
		face, ok := ocrmodels.FaceForScript(script)
		if !ok {
			t.Fatalf("no face for script %q", script)
		}
		raw, err := os.ReadFile(filepath.Join(dir, face.Name))
		if err != nil {
			t.Skipf("the face %s is not there: %v", face.Name, err)
		}
		return raw, face.Label, nil
	}
}

// TestFallbackIsPerCharacter: the Latin words stay in the embedded face, only
// the Chinese character comes from the fallback, and the line is whole in the
// text layer.
func TestFallbackIsPerCharacter(t *testing.T) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext is not installed")
	}
	opts := DefaultOptions()
	opts.Fallback = askFor(t)
	b := []blocks.Block{{Box: [4]int{10, 10, 990, 60}, Lines: []string{"Ein Wort 冰 und mehr"}}}
	data, report, err := Build(page(1000, 200), b, opts)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if report.MissingTotal() != 0 {
		t.Errorf("characters were lost: %v", report)
	}
	if len(report.Faces) != 1 || !strings.Contains(report.Faces[0], "SC") {
		t.Errorf("the report names %v, want the Chinese face", report.Faces)
	}
	text := pdfText(t, data)
	if !strings.Contains(text, "Ein Wort 冰 und mehr") {
		t.Errorf("the mixed line is not whole in the text layer:\n%q", text)
	}
}

// TestFallbackIsNotAskedForLatinText: a scan of Latin text must not pay for a
// typeface it never needs - not the download, not the loading.
func TestFallbackIsNotAskedForLatinText(t *testing.T) {
	b := []blocks.Block{{Box: [4]int{10, 10, 990, 60}, Lines: []string{"Grüße aus der Erkennung"}}}
	opts := DefaultOptions()
	opts.Fallback = func([]rune) ([]byte, string, error) {
		t.Error("a fallback was asked for a latin-only page")
		return nil, "", nil
	}
	_, report, err := Build(page(1000, 200), b, opts)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if len(report.Faces) != 0 {
		t.Errorf("a fallback face was used: %v", report.Faces)
	}
}

// TestNoFaceAtAllIsReported: without a fallback the character is named, not
// silently dropped - and the rest of the line survives.
func TestNoFaceAtAllIsReported(t *testing.T) {
	b := []blocks.Block{{Box: [4]int{10, 10, 990, 60}, Lines: []string{"Ein Wort 冰 und mehr"}}}
	if _, report, err := Build(page(1000, 200), b, DefaultOptions()); err != nil {
		t.Fatalf("Build: %v", err)
	} else if report.MissingTotal() != 1 {
		t.Errorf("missing = %d, want the one character: %v", report.MissingTotal(), report)
	}
}

// TestRightToLeftComesOutInLogicalOrder: an Arabic or Hebrew line is placed in
// visual order and the reader mirrors it back. Written in logical order the
// extraction came out reversed ("ابحرم" for "مرحبا") - the characters were there,
// but in the wrong reading order, which for a screenreader is the same as wrong.
func TestRightToLeftComesOutInLogicalOrder(t *testing.T) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext is not installed")
	}
	dir, err := ocrmodels.Dir()
	if err != nil {
		t.Skipf("no model folder: %v", err)
	}
	for _, c := range []struct{ script, text string }{
		{"arabic", "مرحبا"},
		{"hebrew", "שלום"},
	} {
		face, ok := ocrmodels.FaceForScript(c.script)
		if !ok {
			t.Fatalf("no face for %s", c.script)
		}
		raw, err := os.ReadFile(filepath.Join(dir, face.Name))
		if err != nil {
			t.Skipf("%s is not there", face.Name)
		}
		opts := DefaultOptions()
		opts.Fallback = func([]rune) ([]byte, string, error) { return raw, face.Label, nil }
		b := []blocks.Block{{Box: [4]int{10, 10, 990, 60}, Lines: []string{c.text}}}
		data, _, err := Build(page(1000, 200), b, opts)
		if err != nil {
			t.Fatalf("%s: %v", c.script, err)
		}
		text := strings.TrimSpace(strings.Trim(pdfText(t, data), "\f"))
		if !strings.Contains(text, c.text) {
			t.Errorf("%s: %q, want the word in reading order %q", c.script, text, c.text)
		}
	}
}
