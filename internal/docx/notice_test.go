package docx

import (
	"bytes"
	"strings"
	"testing"
)

// TestLicenceNoticeIsInThePackage: the terms travel with the programs, and the
// content type knows the extension - an unknown one makes Word call the file
// damaged.
func TestLicenceNoticeIsInThePackage(t *testing.T) {
	page := `<html><body><p>Text.</p></body></html>`
	var buf bytes.Buffer
	if err := FromHTML(&buf, []byte(page), "https://example.com/"); err != nil {
		t.Fatalf("FromHTML: %v", err)
	}
	p := parts(t, buf.Bytes())
	notice := p["word/fonts/LICENSES.txt"]
	if notice == "" {
		t.Fatalf("no licence notice in the package: %v", partNames(p))
	}
	for _, want := range []string{"Schriften in diesem Dokument", "Lora", "Go Mono", "Lizenz:"} {
		if !strings.Contains(notice, want) {
			t.Errorf("notice lacks %q", want)
		}
	}
	if !strings.Contains(p["[Content_Types].xml"], `Extension="txt" ContentType="text/plain"`) {
		t.Errorf("the txt extension has no content type")
	}
}
