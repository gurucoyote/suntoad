package pdfdoc

// suntoad-ni8: a /Lang that is not an RFC 3066 tag fails PDF/UA-1 (rule 7.2-29).
// The page's "de_DE" becomes "de-DE" when the caller asks for it, and nothing
// else in the source is touched.

import (
	"os"
	"strings"
	"testing"
)

func TestLangValuesBecomeTags(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"underscore", `<div lang="de_DE">x</div>`, `<div lang="de-DE">x</div>`},
		{"xml:lang", `<div xml:lang="de_DE">x</div>`, `<div xml:lang="de-DE">x</div>`},
		{"single quotes", `<div lang='de_AT'>x</div>`, `<div lang='de-AT'>x</div>`},
		{"no space around =", `<div lang="de_CH"/>`, `<div lang="de-CH"/>`},
		{"valid stays", `<div lang="de-DE">x</div>`, `<div lang="de-DE">x</div>`},
		{"plain stays", `<div lang="de">x</div>`, `<div lang="de">x</div>`},
		{"two on one line", `<p lang="de_DE"><span lang="en_US">y</span></p>`,
			`<p lang="de-DE"><span lang="en-US">y</span></p>`},
	}
	for _, c := range cases {
		if got := normalizeLangTags(c.in); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.want)
		}
	}
}

// TestLangLeavesWhatItCannotRepair: a value that is no tag even with a hyphen
// keeps the page's own text, and names that merely contain "lang" are not
// attributes of this kind.
func TestLangLeavesWhatItCannotRepair(t *testing.T) {
	for _, in := range []string{
		`<p lang="deutsch bitte">x</p>`,
		`<p data-lang="de_DE">x</p>`,
		`<p language="de_DE">x</p>`,
		`<p>Hier steht lang="de_DE" als Text.</p>`,
		`<script>var s = 'lang="de_DE"';</script>`,
	} {
		if got := normalizeLangTags(in); got != in {
			t.Errorf("%s\n got %s\nwant unchanged", in, got)
		}
	}
}

// TestLangIsAnOption: without the option the structure keeps the page's value,
// so the default export stays true to the page.
func TestLangIsAnOption(t *testing.T) {
	src := `<html lang="de_DE"><head><title>Sprache</title></head><body>` +
		`<h1>Titel</h1><p lang="de_DE">Text.</p></body></html>`
	file := t.TempDir() + "/sprache.html"
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	plain := buildFile(t, file, Options{Tagged: true})
	if !strings.Contains(plain, "/Lang (de_DE)") {
		t.Error("the untouched export lost the page's own lang value")
	}

	fixed := buildFile(t, file, Options{Tagged: true, NormalizeLang: true})
	if strings.Contains(fixed, "de_DE") {
		t.Error("the normalized export still carries de_DE")
	}
	if !strings.Contains(fixed, "/Lang (de-DE)") {
		t.Error("the normalized export has no de-DE")
	}
}
