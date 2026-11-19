package main

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// buildForTest writes the PDF of probe.html and returns it as text. The
// document is uncompressed, so the structure is readable in the bytes.
func buildForTest(t *testing.T, tagged bool) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "probe.pdf")
	if _, _, err := build("../../testdata/probe.html", out, tagged); err != nil {
		t.Fatalf("build: %v", err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read %s: %v", out, err)
	}
	return string(b)
}

var roleRE = regexp.MustCompile(`/S /([A-Za-z0-9]+)`)

// roles counts the structure types in an uncompressed PDF.
func roles(pdf string) map[string]int {
	m := map[string]int{}
	for _, sub := range roleRE.FindAllStringSubmatch(pdf, -1) {
		m[sub[1]]++
	}
	return m
}

// TestStructureFollowsTheDocument checks the promise, not a sample: every
// heading, paragraph, list item and cell of probe.html appears in the tree,
// with the counts the document implies. A test that only looks for one H1
// would pass on a document whose other paragraphs were dropped.
func TestStructureFollowsTheDocument(t *testing.T) {
	pdf := buildForTest(t, true)
	got := roles(pdf)

	want := map[string]int{
		"Document": 1,
		"H1":       1,
		"H2":       1,
		"P":        2,
		"L":        1,
		"LI":       2,
		"Lbl":      2,
		"LBody":    2,
		"Link":     1,
		"Table":    1,
		"TR":       3, // one header row, two data rows
		"TH":       2,
		"TD":       4,
	}
	for role, n := range want {
		if got[role] != n {
			t.Errorf("role %s: got %d, want %d (all roles: %v)", role, got[role], n, got)
		}
	}
	for role := range got {
		if _, ok := want[role]; !ok {
			t.Errorf("unexpected role %s in the tree", role)
		}
	}

	if !hasStructureRoot(pdf) {
		t.Error("no /StructTreeRoot with /ParentTree: the PDF is not tagged")
	}
}

// TestUntaggedHasNoStructure is the lock: without Tag the same document must
// come out without a structure tree. Without it TestStructureFollowsTheDocument
// stays green even if tagging is always on.
func TestUntaggedHasNoStructure(t *testing.T) {
	pdf := buildForTest(t, false)
	if hasStructureRoot(pdf) {
		t.Error("untagged PDF still has /StructTreeRoot")
	}
	if got := roles(pdf); len(got) != 0 {
		t.Errorf("untagged PDF still has structure roles: %v", got)
	}
}

// TestTextSurvives checks the other half: the words must be extractable. Glyphs
// are written by ID, so the file needs its /ToUnicode map and embedded font
// subsets; pdftotext reads the result (checked by hand, see README).
func TestTextSurvives(t *testing.T) {
	pdf := buildForTest(t, true)
	if n := len(regexp.MustCompile(`/ToUnicode`).FindAllString(pdf, -1)); n < 1 {
		t.Errorf("no /ToUnicode map: glyph IDs cannot be extracted without it, got %d", n)
	}
	if n := len(regexp.MustCompile(`/FontFile2`).FindAllString(pdf, -1)); n < 1 {
		t.Errorf("no embedded TrueType font (/FontFile2), got %d", n)
	}
}

func hasStructureRoot(pdf string) bool {
	return regexp.MustCompile(`/StructTreeRoot`).MatchString(pdf) && regexp.MustCompile(`/ParentTree`).MatchString(pdf)
}
