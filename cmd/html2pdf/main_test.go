package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gurucoyote/suntoad/internal/pdfmd"
)

// runWith calls the same function main calls and gives back its exit code and
// what it said. The signature takes an *os.File, so the words are read back
// from a file instead of guessed.
func runWith(t *testing.T, args ...string) (int, string) {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "stderr-*.txt")
	if err != nil {
		t.Fatalf("temp stderr: %v", err)
	}
	defer f.Close()
	code := run(args, f)
	out, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatalf("read stderr: %v", err)
	}
	return code, string(out)
}

// writePage puts a page with a text of its own into a file, so a test can tell
// "the file was read" from "the default page was built".
func writePage(t *testing.T) string {
	t.Helper()
	page := filepath.Join(t.TempDir(), "seite.html")
	body := `<html lang="de"><head><title>Probe</title></head><body>
<h1>Kapitel eins</h1><p>Ein Absatz mit einem eigenen Wort: Zimtschnecke.</p></body></html>`
	if err := os.WriteFile(page, []byte(body), 0o644); err != nil {
		t.Fatalf("write page: %v", err)
	}
	return page
}

// TestRunRejectsABadFlag: a wrong call exits 2, the convention of cmd/render,
// and says why.
func TestRunRejectsABadFlag(t *testing.T) {
	code, said := runWith(t, "-nope")
	if code != 2 {
		t.Errorf("exit code %d for an unknown flag, want 2", code)
	}
	if !strings.Contains(said, "flag provided but not defined") {
		t.Errorf("the reason is missing from: %q", said)
	}
}

// TestRunReportsAMissingFile: a file that is not there is exit 1 with a
// message that names html2pdf, and no PDF appears. The missing PDF is the
// positive control for "nothing was written" - an empty file would pass a
// size check.
func TestRunReportsAMissingFile(t *testing.T) {
	out := filepath.Join(t.TempDir(), "fehlt.pdf")
	code, said := runWith(t, "--file", filepath.Join(t.TempDir(), "gibtsnicht.html"), "--out", out)
	if code != 1 {
		t.Errorf("exit code %d for a missing file, want 1", code)
	}
	if !strings.Contains(said, "html2pdf:") {
		t.Errorf("the message does not name the tool: %q", said)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Errorf("a PDF was written for a source that does not exist: %v", err)
	}
}

// TestTagFlagReachesTheBuilder is the wiring claim of this command: --tag=false
// must produce a PDF without a structure tree, while the default run produces
// one. Both runs happen here, so "no tree" cannot be confused with "no file".
func TestTagFlagReachesTheBuilder(t *testing.T) {
	page := writePage(t)
	dir := t.TempDir()

	tagged := filepath.Join(dir, "getaggt.pdf")
	code, said := runWith(t, "--file", page, "--out", tagged, "--bare")
	if code != 0 {
		t.Fatalf("exit code %d for a plain run: %s", code, said)
	}
	data, err := os.ReadFile(tagged)
	if err != nil {
		t.Fatalf("no tagged PDF: %v", err)
	}
	if !strings.HasPrefix(string(data), "%PDF") || len(data) < 1000 {
		t.Fatalf("the tagged output is no PDF (%d bytes)", len(data))
	}
	if !strings.Contains(string(data), "/StructTreeRoot") {
		t.Error("the default run wrote a PDF without a structure tree")
	}
	if !strings.Contains(said, "tagged=true") {
		t.Errorf("the report does not say tagged=true: %q", said)
	}

	untagged := filepath.Join(dir, "offen.pdf")
	code, said = runWith(t, "--file", page, "--out", untagged, "--bare", "--tag=false")
	if code != 0 {
		t.Fatalf("exit code %d with --tag=false: %s", code, said)
	}
	data, err = os.ReadFile(untagged)
	if err != nil {
		t.Fatalf("no PDF with --tag=false: %v", err)
	}
	if !strings.HasPrefix(string(data), "%PDF") || len(data) < 1000 {
		t.Fatalf("--tag=false wrote no PDF (%d bytes)", len(data))
	}
	if strings.Contains(string(data), "/StructTreeRoot") {
		t.Error("--tag=false still wrote a structure tree")
	}
	if !strings.Contains(said, "tagged=false") {
		t.Errorf("the report does not say tagged=false: %q", said)
	}
}

// TestTheReadFileIsThePage: the text of the file given with --file is the text
// of the PDF. A silent fall-back to testdata/probe.html would still write a
// valid PDF - with other words. So the word is read back out of the written
// document through our own reader, never through a byte search in a packed
// stream.
func TestTheReadFileIsThePage(t *testing.T) {
	page := writePage(t)
	out := filepath.Join(t.TempDir(), "seite.pdf")
	if code, said := runWith(t, "--file", page, "--out", out, "--bare"); code != 0 {
		t.Fatalf("exit code %d: %s", code, said)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("no PDF: %v", err)
	}
	read, err := pdfmd.HTML(data)
	if err != nil {
		t.Fatalf("the written PDF cannot be read back: %v", err)
	}
	if !strings.Contains(read, "Zimtschnecke") {
		t.Errorf("the word of the given file is not in the PDF; read back:\n%s", read)
	}
}

// TestUaNoteRefusesWithoutTag: the note is the text a blind reader hears when
// a PDF/UA claim was asked for and dropped.
func TestUaNoteRefusesWithoutTag(t *testing.T) {
	if got := uaNote(true); got != "" {
		t.Errorf("uaNote(true) = %q, want no note", got)
	}
	got := uaNote(false)
	if !strings.Contains(got, "refused") || !strings.Contains(got, "structure tree") {
		t.Errorf("uaNote(false) = %q, want the refusal and its reason", got)
	}
}
