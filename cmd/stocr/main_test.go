package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	ocrmodels "github.com/gurucoyote/suntoad/internal/ocr/models"
	"github.com/gurucoyote/suntoad/internal/ocrtest"
)

// TestParsePages: the range is what a person types, and a range that does not
// fit the document has to be an error before any page is rastered.
func TestParsePages(t *testing.T) {
	cases := []struct {
		in          string
		count       int
		first, last int
		ok          bool
	}{
		{"", 5, 1, 5, true},
		{"3", 5, 3, 3, true},
		{"2-4", 5, 2, 4, true},
		{"3-", 5, 3, 5, true},
		{"9", 5, 0, 0, false},
		{"4-2", 5, 0, 0, false},
		{"x", 5, 0, 0, false},
	}
	for _, c := range cases {
		first, last, err := parsePages(c.in, c.count)
		if c.ok && err != nil {
			t.Errorf("%q: unexpected error: %v", c.in, err)
			continue
		}
		if !c.ok {
			if err == nil {
				t.Errorf("%q of %d pages was accepted", c.in, c.count)
			}
			continue
		}
		if first != c.first || last != c.last {
			t.Errorf("%q of %d = %d-%d, want %d-%d", c.in, c.count, first, last, c.first, c.last)
		}
	}
}

// TestScanBecomesReadableText is the whole path in one test: a picture with
// words on it goes in, and a PDF comes out whose words pdftotext finds. It
// needs the models, which are not in the repository, so it skips without them.
func TestScanBecomesReadableText(t *testing.T) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext not installed")
	}
	dir, err := ocrmodels.Dir()
	if err != nil {
		t.Skipf("no model folder: %v", err)
	}
	if err := ocrmodels.Check(dir); err != nil {
		t.Skipf("%v", err)
	}
	out := filepath.Join(t.TempDir(), "scan.pdf")
	if err := run(ocrtest.TextPNG(t, "Hallo Welt"), out, 300, false, ""); err != nil {
		t.Fatalf("run: %v", err)
	}
	text, err := exec.Command("pdftotext", out, "-").Output()
	if err != nil {
		t.Fatalf("pdftotext: %v", err)
	}
	if !strings.Contains(string(text), "Hallo Welt") {
		t.Errorf("the recognised text is not in the written PDF:\n%s", text)
	}
	if info, err := os.Stat(out); err != nil || info.Size() < 2000 {
		t.Errorf("the written PDF is suspiciously small: %v, %v", info, err)
	}
}

// TestNotAPictureAndNotAPDF: a text file is neither, and the error has to say
// that instead of offering an OCR of nonsense.
func TestNotAPictureAndNotAPDF(t *testing.T) {
	in := filepath.Join(t.TempDir(), "note.txt")
	if err := os.WriteFile(in, []byte("nur Text\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := run(in, filepath.Join(t.TempDir(), "out.pdf"), 300, false, "")
	if err == nil || !strings.Contains(err.Error(), "not a picture") {
		t.Errorf("error = %v, want a clear refusal", err)
	}
}
