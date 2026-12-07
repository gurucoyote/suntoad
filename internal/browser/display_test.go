package browser

// The three views and what search finds in them (suntoad-ra7).

import (
	"context"
	"strings"
	"testing"

	"github.com/gurucoyote/suntoad/fetch"
)

// lineTexts are the texts of a page's lines, one per line.
func lineTexts(lines []Line) []string {
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		out = append(out, l.Text)
	}
	return out
}

// displayPage loads the probe page and gives it back.
func displayPage(t *testing.T) (*Page, *fetch.Session) {
	t.Helper()
	sess := fetch.New()
	p, err := LoadWith(context.Background(), sess, "../../testdata/probe.html", 60, nil)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return p, sess
}

// TestViewsShowWhatTheyName: the read view has no markup, the markdown view has
// # and -, the html view has tags.
func TestViewsShowWhatTheyName(t *testing.T) {
	p, sess := displayPage(t)
	read := strings.Join(lineTexts(p.Lines), "\n")
	if strings.Contains(read, "<h1") {
		t.Errorf("the read view carries markup:\n%s", read)
	}
	if err := p.SetDisplay(DisplayMD, sess, context.Background(), 60); err != nil {
		t.Fatalf("md: %v", err)
	}
	md := strings.Join(lineTexts(p.Lines), "\n")
	if !strings.Contains(md, "# ") {
		t.Errorf("the markdown view has no heading marker:\n%s", md)
	}
	if err := p.SetDisplay(DisplayHTML, sess, context.Background(), 60); err != nil {
		t.Fatalf("html: %v", err)
	}
	html := strings.Join(lineTexts(p.Lines), "\n")
	if !strings.Contains(html, "<h1") {
		t.Errorf("the html view has no tags:\n%s", html)
	}
	if err := p.SetDisplay(DisplayRead, sess, context.Background(), 60); err != nil {
		t.Fatalf("read: %v", err)
	}
	if !strings.Contains(strings.Join(lineTexts(p.Lines), "\n"), "Kapitel eins") {
		t.Error("the way back to the read view lost the text")
	}
}

// TestSearchFindsWhatIsOnTheScreen: the search runs over the lines of the view,
// so a tag is found in the html view and in no other. That is the rule a visitor
// can predict: what is on the screen is what can be found (Martin, 2026-11-25).
func TestSearchFindsWhatIsOnTheScreen(t *testing.T) {
	p, sess := displayPage(t)
	hasTag := func() bool { return strings.Contains(strings.Join(lineTexts(p.Lines), "\n"), "<h1") }
	if hasTag() {
		t.Fatal("the read view already shows a tag")
	}
	if err := p.SetDisplay(DisplayMD, sess, context.Background(), 60); err != nil {
		t.Fatalf("md: %v", err)
	}
	if hasTag() {
		t.Error("the markdown view shows html tags")
	}
	if err := p.SetDisplay(DisplayHTML, sess, context.Background(), 60); err != nil {
		t.Fatalf("html: %v", err)
	}
	if !hasTag() {
		t.Error("the html view does not show the tags, so <h1 could not be found there")
	}
}

// TestViewsKeepTheJumpIndex: every view marks its headings, so 1-6 and h/H move
// in all of them - the navigation belongs to the view, not beside it.
func TestViewsKeepTheJumpIndex(t *testing.T) {
	p, sess := displayPage(t)
	if err := p.SetDisplay(DisplayHTML, sess, context.Background(), 60); err != nil {
		t.Fatalf("html: %v", err)
	}
	found := false
	for i, l := range p.Lines {
		if l.Heading == 1 {
			found = true
			if !strings.Contains(l.Text, "<h1") {
				t.Errorf("line %d is marked as a heading but is %q", i, l.Text)
			}
		}
	}
	if !found {
		t.Error("no heading marked in the html view")
	}
}
