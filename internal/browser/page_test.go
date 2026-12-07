package browser

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/gurucoyote/suntoad/fetch"
)

func load(t *testing.T, target string, cols int) *Page {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	p, err := Load(ctx, fetch.New(), target, cols)
	if err != nil {
		t.Fatalf("Load(%s): %v", target, err)
	}
	return p
}

func text(p *Page) string {
	var b strings.Builder
	for _, l := range p.Lines {
		b.WriteString(l.Text)
		b.WriteString("\n")
	}
	return b.String()
}

// TestProbePageIsReadable is the promise of the display: the probe's text
// comes out in reading order, headings marked, blocks apart.
func TestProbePageIsReadable(t *testing.T) {
	p := load(t, "../../testdata/probe.html", 60)
	got := text(p)

	for _, want := range []string{
		"Kapitel eins",
		"Der erste Absatz steht unter der Ueberschrift.",
		"Unterkapitel",
		"Erster Punkt",
		"Alpha",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("display text lacks %q:\n%s", want, got)
		}
	}
	// Blocks are apart: a blank line between the heading and the paragraph.
	if !strings.Contains(got, "Kapitel eins\n\nDer erste Absatz") {
		t.Errorf("no blank line between blocks:\n%s", got)
	}
	if strings.Contains(got, "\n\n\n") {
		t.Errorf("more than one blank line between blocks:\n%s", got)
	}
}

// TestLinkSitsOnItsOwnLine checks the mapping the keys depend on: following
// a link means knowing which line carries it.
func TestLinkSitsOnItsOwnLine(t *testing.T) {
	p := load(t, "../../testdata/probe.html", 60)

	var found *LinkRef
	for _, l := range p.Lines {
		for i := range l.Links {
			if l.Links[i].Text == "Verweis" {
				found = &l.Links[i]
				if !strings.Contains(l.Text, "Verweis") {
					t.Errorf("line %q does not carry the link text", l.Text)
				}
				runes := []rune(l.Text)
				if got := string(runes[found.Col:min(len(runes), found.Col+len([]rune("Verweis")))]); got != "Verweis" {
					t.Errorf("column %d does not point at the link: found %q in %q", found.Col, got, l.Text)
				}
			}
		}
	}
	if found == nil {
		t.Fatal("the link was not attached to any line")
	}
	if found.Href != "https://example.com/" {
		t.Errorf("href: got %q, want https://example.com/", found.Href)
	}
}

// TestRelayoutRewraps proves the resize path: the same source at a wider
// terminal gives fewer lines.
func TestRelayoutRewraps(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	s := fetch.New()

	narrow, err := Load(ctx, s, "../../testdata/probe.html", 30)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if err := narrow.Relayout(ctx, s, 100); err != nil {
		t.Fatalf("Relayout: %v", err)
	}
	wide := narrow

	if len(wide.Lines) >= 30 {
		t.Errorf("after relayout at 100 columns: %d lines, want fewer than 30", len(wide.Lines))
	}
	if !strings.Contains(text(wide), "Der erste Absatz steht unter der Ueberschrift.") {
		t.Errorf("relayout lost the text:\n%s", text(wide))
	}
}
