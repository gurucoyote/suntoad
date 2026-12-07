package main

import (
	"strings"
	"testing"

	"github.com/gurucoyote/suntoad/internal/browser"
)

// TestTitleTextNamesMarkProgramSessionAndPath: "<marke> st <sitzung> <pfad>",
// with every part left out when it is empty.
func TestTitleTextNamesMarkProgramSessionAndPath(t *testing.T) {
	cases := []struct{ mark, name, path, want string }{
		{titleIdle, "Sitzung", "~/suntoad", "✓ st Sitzung ~/suntoad"},
		{titleBusy, "", "~/suntoad", "⏳ st ~/suntoad"},
		{titleWait, "Sitzung", "", "⚠ st Sitzung"},
		{titleIdle, "", "", "✓ st"},
	}
	for _, c := range cases {
		if got := titleText(c.mark, c.name, c.path); got != c.want {
			t.Errorf("titleText(%q,%q,%q) = %q, erwartet %q", c.mark, c.name, c.path, got, c.want)
		}
	}
}

// TestTitlePathKeepsHomeShort: the home directory collapses to "~", and a long
// path keeps its tail.
func TestTitlePathKeepsHomeShort(t *testing.T) {
	if got := displayPath("/root/suntoad", "/root"); got != "~/suntoad" {
		t.Errorf("displayPath = %q", got)
	}
	if got := displayPath("/root", "/root"); got != "~" {
		t.Errorf("Home selbst = %q", got)
	}
	long := "/" + strings.Repeat("tief/", 20) + "ziel"
	got := clipRunes(long, maxTitlePath)
	if !strings.HasSuffix(got, "ziel") || len([]rune(got)) != maxTitlePath {
		t.Errorf("langer Pfad = %q (%d Zeichen)", got, len([]rune(got)))
	}
}

// TestTitleDropsControlCharacters: a page title could carry ESC and start a
// sequence inside the OSC payload.
func TestTitleDropsControlCharacters(t *testing.T) {
	got := sanitizeTitle("seite\x1b]0;boese\x07\tx")
	if strings.ContainsAny(got, "\x1b\x07\t") {
		t.Fatalf("Steuerzeichen blieben: %q", got)
	}
	if !strings.HasPrefix(got, "seite]0;boese") {
		t.Errorf("Text = %q", got)
	}
}

// TestTitleIsWrittenOnce: the same title is not written twice, so the tab bar
// does not flicker while the screen redraws.
func TestTitleIsWrittenOnce(t *testing.T) {
	var b strings.Builder
	w := &titleWriter{out: &b}
	w.Set("✓ st Sitzung ~/suntoad")
	w.Set("✓ st Sitzung ~/suntoad")
	w.Set("⏳ st Sitzung ~/suntoad")
	got := b.String()
	if n := strings.Count(got, oscTitlePrefix); n != 2 {
		t.Fatalf("%d Titel geschrieben, erwartet 2: %q", n, got)
	}
	if !strings.HasPrefix(got, oscTitlePrefix+"✓ st Sitzung ~/suntoad"+oscTitleSuffix) {
		t.Errorf("Beginn = %q", got)
	}
}

// TestTitleMarkFollowsTheState: ⚠ when a permission question waits, ⏳ while the
// agent works, ✓ otherwise.
func TestTitleMarkFollowsTheState(t *testing.T) {
	step := func(a *app) string {
		var b strings.Builder
		a.title = &titleWriter{out: &b}
		a.page = &browser.Page{Title: "Sitzung"}
		a.startDir = "/root/suntoad"
		a.updateTitle()
		return b.String()
	}

	a := &app{live: &liveState{}}
	if got := step(a); !strings.Contains(got, titleIdle) {
		t.Errorf("ruhend: %q", got)
	}

	a.live = &liveState{busy: true, sid: "s1"}
	if got := step(a); !strings.Contains(got, titleBusy) {
		t.Errorf("arbeitend: %q", got)
	}

	a.permDlg = &permDialog{}
	if got := step(a); !strings.Contains(got, titleWait) {
		t.Errorf("wartend: %q", got)
	}
}
