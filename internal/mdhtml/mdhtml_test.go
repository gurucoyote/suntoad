package mdhtml

import (
	"strings"
	"testing"
)

const sample = `---
title: ignoriert
lang: de
---

# Erste Überschrift

Ein Absatz mit [relativ](zwei.md) und [absolut](https://example.com/x).

## Zweite

- Punkt
`

// TestConvertMakesAPage checks what the browser needs from the converted
// document: a title, heading ids, no front matter, and text that is text.
func TestConvertMakesAPage(t *testing.T) {
	out, err := ConvertWithBase([]byte(sample), "file:///tmp/doc/seite.md")
	if err != nil {
		t.Fatalf("Convert: %v", err)
	}
	html := string(out)
	for _, want := range []string{
		`<html lang="de">`,
		"<title>Erste Überschrift</title>",
		`<h1 id="erste-überschrift">`,
		"<li>Punkt</li>",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("HTML lacks %q:\n%s", want, html)
		}
	}
	if strings.Contains(html, "lang: de") || strings.Contains(html, "title: ignoriert") {
		t.Errorf("front matter leaked into the body:\n%s", html)
	}
	if !strings.Contains(html, `href="https://example.com/x"`) {
		t.Errorf("absolute link changed:\n%s", html)
	}
	if !strings.Contains(html, `href="file:///tmp/doc/zwei.md"`) {
		t.Errorf("relative link not resolved:\n%s", html)
	}
}

// TestLinksResolvesRelative covers the list the browser attaches by hand,
// because the engine drops everything that is not http(s).
func TestLinksResolvesRelative(t *testing.T) {
	links := Links([]byte(sample), "file:///tmp/doc/seite.md")
	if len(links) != 2 {
		t.Fatalf("links: %d, want 2 (%v)", len(links), links)
	}
	if links[0].Text != "relativ" || links[0].Href != "file:///tmp/doc/zwei.md" {
		t.Errorf("first link: %+v", links[0])
	}
	if links[1].Href != "https://example.com/x" {
		t.Errorf("second link: %+v", links[1])
	}
	// Without a base, relative targets stay as written.
	bare := Links([]byte(sample), "")
	if bare[0].Href != "zwei.md" {
		t.Errorf("without base: %+v", bare[0])
	}
}

// TestIsMarkdownFile keeps detection to known endings; an .html file must not
// be read as Markdown even when it starts with a heading.
func TestIsMarkdownFile(t *testing.T) {
	yes := []string{"a.md", "A.MARKDOWN", "x/y/z.mkd", "readme.md#abschnitt", "d.md?x=1"}
	no := []string{"a.html", "a.htm", "a.txt", "md", "a.mdx"}
	for _, s := range yes {
		if !IsMarkdownFile(s) {
			t.Errorf("%q should count as Markdown", s)
		}
	}
	for _, s := range no {
		if IsMarkdownFile(s) {
			t.Errorf("%q should not count as Markdown", s)
		}
	}
}
