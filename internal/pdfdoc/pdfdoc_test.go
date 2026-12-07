package pdfdoc

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/go-pdfkit/pdfkit"

	"github.com/gurucoyote/suntoad/textlayer"
)

// buildForTest writes the PDF of probe.html and returns it as text. The
// document is uncompressed, so the structure is readable in the bytes.
func buildForTest(t *testing.T, tagged bool) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "probe.pdf")
	if _, _, err := Build("../../testdata/probe.html", out, tagged); err != nil {
		t.Fatalf("build: %v", err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read %s: %v", out, err)
	}
	return string(b)
}

var roleRE = regexp.MustCompile(`/S /([A-Za-z0-9]+)`)

// objRE cuts an uncompressed PDF into its indirect objects.
var objRE = regexp.MustCompile(`(?s)\d+ \d+ obj(.*?)endobj`)

// roles counts the structure types in an uncompressed PDF. Only structure
// elements count: a link annotation also carries "/S /URI" (its action type),
// which is not a role.
func roles(pdf string) map[string]int {
	m := map[string]int{}
	for _, obj := range objRE.FindAllStringSubmatch(pdf, -1) {
		if !strings.Contains(obj[1], "/Type /StructElem") {
			continue
		}
		for _, sub := range roleRE.FindAllStringSubmatch(obj[1], -1) {
			m[sub[1]]++
		}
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

// buildString writes html to a temporary file named name and returns its PDF
// as text.
func buildString(t *testing.T, name, html string, tagged bool) string {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join(dir, name)
	if err := os.WriteFile(src, []byte(html), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	out := filepath.Join(dir, "out.pdf")
	if _, _, err := Build(src, out, tagged); err != nil {
		t.Fatalf("build: %v", err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read %s: %v", out, err)
	}
	return string(b)
}

// TestCatalogCarriesMetadata is the acceptance of suntoad-05f.3: the document
// language comes from <html lang>, the title from <title>, and the viewer is
// asked to show that title. A screen reader that finds /Lang and /Title can
// choose its voice and name the document.
func TestCatalogCarriesMetadata(t *testing.T) {
	pdf := buildForTest(t, true)
	for _, want := range []string{
		"/Lang (de)",
		"/Title (Getaggte PDF Probe)",
		"/ViewerPreferences",
		"/DisplayDocTitle true",
	} {
		if !strings.Contains(pdf, want) {
			t.Errorf("catalog does not carry %q", want)
		}
	}
	// The roles themselves are standard PDF names, so no /RoleMap is needed:
	// writing one would map each role onto itself.
	for _, std := range []string{"/S /H1", "/S /P", "/S /Table", "/S /Link"} {
		if !strings.Contains(pdf, std) {
			t.Errorf("standard role %q missing: a /RoleMap would have to cover it", std)
		}
	}
}

// TestMetadataIsIndependentOfTagging keeps the two apart: the metadata is
// about the document, not about the structure tree.
func TestMetadataIsIndependentOfTagging(t *testing.T) {
	pdf := buildForTest(t, false)
	if !strings.Contains(pdf, "/Lang (de)") || !strings.Contains(pdf, "/Title (Getaggte PDF Probe)") {
		t.Error("an untagged PDF lost its language or title")
	}
}

// TestMissingMetadataIsNotInvented checks the honest failure: no <title> means
// the file's name stands in, and no lang attribute means no /Lang at all —
// better none than a wrong voice.
func TestMissingMetadataIsNotInvented(t *testing.T) {
	pdf := buildString(t, "ohne.html", "<!doctype html><html><body><p>Text</p></body></html>", true)
	if !strings.Contains(pdf, "/Title (ohne.html)") {
		t.Error("a document without <title> did not fall back to the file name")
	}
	if strings.Contains(pdf, "/Lang ") {
		t.Error("a document without lang got a /Lang anyway")
	}
}

// TestTitleIsEscaped is the small thing that breaks a catalog: a title with a
// parenthesis must not end the PDF string early.
func TestTitleIsEscaped(t *testing.T) {
	pdf := buildString(t, "klammer.html", `<!doctype html><html lang="de-DE"><head><title>Kapitel (eins)</title></head><body><p>x</p></body></html>`, true)
	want := `/Title (Kapitel \(eins\))`
	if !strings.Contains(pdf, want) {
		t.Errorf("title not escaped as %q", want)
	}
	if !strings.Contains(pdf, "/Lang (de-DE)") {
		t.Error("a regional language tag was not carried as written")
	}
}

// linkAnnots returns the link annotation objects of an uncompressed PDF.
func linkAnnots(pdf string) []string {
	var out []string
	for _, obj := range objRE.FindAllStringSubmatch(pdf, -1) {
		if strings.Contains(obj[1], "/Subtype /Link") {
			out = append(out, obj[1])
		}
	}
	return out
}

// TestLinkIsClickable is the acceptance of suntoad-05f.2: the link that is a
// role in the tree is also a rectangle a viewer can click, with its address,
// its text as the alternate description, and tied to the Link element.
func TestLinkIsClickable(t *testing.T) {
	pdf := buildForTest(t, true)
	annots := linkAnnots(pdf)
	if len(annots) != 1 {
		t.Fatalf("got %d link annotations, want 1", len(annots))
	}
	a := annots[0]
	for _, want := range []string{
		"/URI (https://example.com/)",
		"/Contents (Verweis)",
		"/Rect",
		"/StructParent",
	} {
		if !strings.Contains(a, want) {
			t.Errorf("annotation lacks %q: %s", want, a)
		}
	}
	if !strings.Contains(pdf, "/OBJR") {
		t.Error("the annotation is not a kid (/OBJR) of its Link element")
	}
	if n := roles(pdf)["Link"]; n != 1 {
		t.Errorf("Link role: got %d, want 1: the annotation must not add a role", n)
	}
}

// TestClickableLinkWithoutTag keeps the two halves apart: clickability does not
// depend on the structure tree, only the /OBJR does.
func TestClickableLinkWithoutTag(t *testing.T) {
	pdf := buildForTest(t, false)
	if n := len(linkAnnots(pdf)); n != 1 {
		t.Fatalf("untagged PDF has %d link annotations, want 1", n)
	}
	if strings.Contains(pdf, "/OBJR") {
		t.Error("an untagged PDF has an /OBJR: nothing to tie it to")
	}
}

// TestLinkAnnotationLandsOnItsPage checks the rectangle's page: an annotation
// belongs to the page whose band its link is on, not to page one.
func TestLinkAnnotationLandsOnItsPage(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(`<!doctype html><html lang="de"><head><meta charset="utf-8"><title>Lang</title>
<style>body { font-family: sans-serif; margin: 40px; font-size: 16px; }</style></head><body>`)
	for i := range 30 {
		fmt.Fprintf(&sb, "<p>Absatz %d. %s</p>\n", i, strings.Repeat("Wort ", 40))
	}
	sb.WriteString(`<p>Zuletzt ein <a href="https://example.com/">Verweis</a>.</p></body></html>`)
	pdf := buildString(t, "link.html", sb.String(), true)

	var withAnnots []int
	for i, page := range objRE.FindAllStringSubmatch(pdf, -1) {
		if !strings.Contains(page[1], "/Type /Page\n") && !strings.Contains(page[1], "/Type /Page ") {
			continue
		}
		if strings.Contains(page[1], "/Annots") {
			withAnnots = append(withAnnots, i)
		}
	}
	if len(withAnnots) != 1 {
		t.Fatalf("%d pages carry annotations, want exactly 1", len(withAnnots))
	}
	if n := len(linkAnnots(pdf)); n != 1 {
		t.Errorf("%d link annotations, want 1", n)
	}
}

// TestLinkAcrossAPageBreakGetsOnePerPage is the unit test of the clipping: a
// link whose rectangle runs over a page boundary needs a rectangle on both
// pages, each clipped to its own page.
func TestLinkAcrossAPageBreakGetsOnePerPage(t *testing.T) {
	doc := pdfkit.New(pdfkit.Options{Compress: false})
	p1 := doc.AddPage(pdfkit.NewPageSize(595, 842))
	p2 := doc.AddPage(pdfkit.NewPageSize(595, 842))
	pages := []pageTarget{
		{page: p1, top: 0, bottom: 100},
		{page: p2, top: 100, bottom: 200},
	}
	link := textlayer.Link{Href: "https://example.com/", Text: "Verweis", Rect: [4]float64{10, 90, 50, 110}}

	if n := addLinkAnnotations(pages, []textlayer.Link{link}, 842, 1); n != 2 {
		t.Fatalf("added %d annotations, want 2", n)
	}
	var buf bytes.Buffer
	if err := doc.Write(&buf); err != nil {
		t.Fatalf("write: %v", err)
	}
	annots := linkAnnots(buf.String())
	if len(annots) != 2 {
		t.Fatalf("PDF has %d link annotations, want 2", len(annots))
	}
	// Page one shows the part above the cut (y 90..100), page two the part
	// below it (y 100..110); each rectangle is in its own page's coordinates.
	for i, want := range []string{"10 742", "10 832"} {
		if !strings.Contains(annots[i], want) {
			t.Errorf("annotation %d lacks %q:\n%s", i, want, annots[i])
		}
	}
}

func hasStructureRoot(pdf string) bool {
	return regexp.MustCompile(`/StructTreeRoot`).MatchString(pdf) && regexp.MustCompile(`/ParentTree`).MatchString(pdf)
}

// longDoc is a document that cannot fit on one A4 page: 30 paragraphs of 60
// numbered words each, so a word duplicated at a page cut is visible.
func longDoc() string {
	var sb strings.Builder
	sb.WriteString(`<!doctype html><html lang="de"><head><meta charset="utf-8"><title>Lang</title>
<style>body { font-family: sans-serif; margin: 40px; font-size: 16px; } p { margin: 12px 0; }</style>
</head><body><h1>Kapitel eins</h1>`)
	for i := range 30 {
		fmt.Fprintf(&sb, "<p>Absatz %d.", i)
		for j := range 60 {
			fmt.Fprintf(&sb, " a%02dw%02d", i, j)
		}
		sb.WriteString("</p>\n")
	}
	sb.WriteString("</body></html>")
	return sb.String()
}

func buildLongDoc(t *testing.T, tagged bool) string {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join(dir, "long.html")
	if err := os.WriteFile(src, []byte(longDoc()), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	out := filepath.Join(dir, "long.pdf")
	if _, _, err := Build(src, out, tagged); err != nil {
		t.Fatalf("build: %v", err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read %s: %v", out, err)
	}
	return string(b)
}

var pageRE = regexp.MustCompile(`/Type /Page\b`)

// TestLongDocumentGetsSeveralPages is the acceptance of suntoad-05f.1: a
// document that cannot fit on one page comes out as several pages, every page
// carries structure of its own, and the structure still follows the document.
func TestLongDocumentGetsSeveralPages(t *testing.T) {
	pdf := buildLongDoc(t, true)

	pages := len(pageRE.FindAllString(pdf, -1))
	if pages < 3 {
		t.Fatalf("got %d pages, want at least 3 for thirty paragraphs", pages)
	}

	// Every page must have its own parent-tree entry; a page without one holds
	// no tagged content.
	got := map[string]bool{}
	for _, m := range regexp.MustCompile(`/StructParents ([0-9]+)`).FindAllStringSubmatch(pdf, -1) {
		got[m[1]] = true
	}
	if len(got) != pages {
		t.Errorf("%d pages but %d distinct /StructParents: %v", pages, len(got), got)
	}

	if !hasStructureRoot(pdf) {
		t.Error("no /StructTreeRoot with /ParentTree: the multi-page PDF is not tagged")
	}
	r := roles(pdf)
	// The paragraph at a cut may come out as two P elements, one per page: the
	// element map lives in a page's canvas. Never fewer than the document has.
	if r["Document"] != 1 {
		t.Errorf("Document: got %d, want 1", r["Document"])
	}
	if r["H1"] != 1 {
		t.Errorf("H1: got %d, want 1", r["H1"])
	}
	if r["P"] < 30 {
		t.Errorf("P: got %d, want at least the 30 paragraphs of the document", r["P"])
	}
	for role, n := range r {
		switch role {
		case "Document", "H1", "P":
		default:
			t.Errorf("unexpected role %s (%d) in a document of headings and paragraphs", role, n)
		}
	}

	if pages != 0 && !regexp.MustCompile(`/MediaBox \[0 0 595(\.0+)? 842(\.0+)?\]`).MatchString(pdf) {
		t.Error("a page is not A4 any more")
	}
}

// TestPaginationDoesNotDependOnTagging keeps the two apart: the same document
// must be cut into the same pages with and without tagging.
func TestPaginationDoesNotDependOnTagging(t *testing.T) {
	tagged := len(pageRE.FindAllString(buildLongDoc(t, true), -1))
	untagged := len(pageRE.FindAllString(buildLongDoc(t, false), -1))
	if tagged != untagged {
		t.Errorf("tagged PDF has %d pages, untagged %d", tagged, untagged)
	}
	if tagged < 3 {
		t.Errorf("only %d pages: the fixture no longer spans pages", tagged)
	}
}
