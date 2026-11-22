package pdfdoc

// suntoad-aqw: the heading order PDF/UA-1 asks for (7.4.2-1), produced on the
// HTML source so the structure tree comes out ordered while the page itself
// stays as it was written. Off by default.

import (
	"os"
	"strings"
	"testing"
)

func TestHeadingsStartAtOneAndDoNotSkip(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{
			name: "h2 first",
			in:   `<h2>a</h2><p>t</p>`,
			want: `<h1>a</h1><p>t</p>`,
		},
		{
			name: "skipped level",
			in:   `<h1>a</h1><h4>b</h4><h2>c</h2>`,
			want: `<h1>a</h1><h2>b</h2><h2>c</h2>`,
		},
		{
			name: "already ordered stays",
			in:   `<h1>a</h1><h2>b</h2><h3>c</h3>`,
			want: `<h1>a</h1><h2>b</h2><h3>c</h3>`,
		},
		{
			name: "attributes and case are kept",
			in:   `<H3 class="t" id="x">a</H3>`,
			want: `<H1 class="t" id="x">a</H1>`,
		},
		{
			name: "deeper than six is capped",
			in:   `<h1>a</h1><h2>b</h2><h3>c</h3><h4>d</h4><h5>e</h5><h6>f</h6>`,
			want: `<h1>a</h1><h2>b</h2><h3>c</h3><h4>d</h4><h5>e</h5><h6>f</h6>`,
		},
		{
			name: "no headings untouched",
			in:   `<p>a</p><div>b</div>`,
			want: `<p>a</p><div>b</div>`,
		},
	}
	for _, c := range cases {
		if got := normalizeHeadingLevels(c.in); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.want)
		}
	}
}

// TestHeadingsLeaveRawTextAndCommentsAlone: markup that is text stays text. A
// script that writes "<h2>" is not a heading, and a comment is not markup.
func TestHeadingsLeaveRawTextAndCommentsAlone(t *testing.T) {
	in := "<script>var s = \"<h2>x</h2>\";</script>" +
		"<!-- <h5>alt</h5> -->" +
		"<style>h2 { color: red }</style>" +
		"<h2>echt</h2>"
	got := normalizeHeadingLevels(in)
	if !strings.Contains(got, `<script>var s = "<h2>x</h2>";</script>`) {
		t.Errorf("script was rewritten: %s", got)
	}
	if !strings.Contains(got, `<!-- <h5>alt</h5> -->`) {
		t.Errorf("comment was rewritten: %s", got)
	}
	if !strings.Contains(got, `<style>h2 { color: red }</style>`) {
		t.Errorf("style was rewritten: %s", got)
	}
	if !strings.Contains(got, `<h1>echt</h1>`) {
		t.Errorf("the real heading was not renumbered: %s", got)
	}
}

// TestNormalizeIsAnOption: without the option the PDF keeps the page's own
// levels. This is the difference Martin asked for - option, not default.
func TestNormalizeIsAnOption(t *testing.T) {
	src := `<html lang="de"><head><title>Stufen</title></head><body>` +
		`<h2>Zweite Stufe zuerst</h2><p>Ein Absatz.</p>` +
		`<h4>Vierte Stufe</h4></body></html>`
	file := t.TempDir() + "/stufen.html"
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	plain := buildFile(t, file, Options{Tagged: true})
	if !strings.Contains(plain, "/S /H2") {
		t.Error("the untouched export lost the page's own H2")
	}

	fixed := buildFile(t, file, Options{Tagged: true, NormalizeHeadings: true})
	if !strings.Contains(fixed, "/S /H1") {
		t.Error("the renumbered export has no H1")
	}
	if !strings.Contains(fixed, "/S /H2") {
		t.Error("the second heading did not follow as H2")
	}
	if strings.Contains(fixed, "/S /H4") {
		t.Error("the skipped level survived as H4")
	}
}

// buildFile builds a PDF from an existing file and returns its bytes.
func buildFile(t *testing.T, path string, opts Options) string {
	t.Helper()
	out := t.TempDir() + "/out.pdf"
	if _, _, err := BuildWith(path, out, opts); err != nil {
		t.Fatalf("build: %v", err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	return string(b)
}
