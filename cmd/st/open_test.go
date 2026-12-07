package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/gurucoyote/suntoad/fetch"
)

// TestFuzzySubsequence: the query letters have to appear in order, case does
// not matter, an empty query matches everything.
func TestFuzzySubsequence(t *testing.T) {
	cases := []struct {
		haystack, needle string
		want             bool
	}{
		{"testdata/probe.html", "probe", true},
		{"testdata/probe.html", "tdprb", true},
		{"testdata/probe.html", "PROB", true},
		{"testdata/probe.html", "zzz", false},
		{"testdata/probe.html", "", true},
		{"a/b/c", "abc", true},
		{"a/b/c", "cba", false},
	}
	for _, c := range cases {
		if got := fuzzySubsequence(c.haystack, c.needle); got != c.want {
			t.Errorf("fuzzySubsequence(%q, %q) = %v, want %v", c.haystack, c.needle, got, c.want)
		}
	}
}

// TestFzWalkSkipsIgnoredDirs: the walk finds files, never descends into .git or
// node_modules, and never follows a symlink.
func TestFzWalkSkipsIgnoredDirs(t *testing.T) {
	dir := t.TempDir()
	must := func(rel string) {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	must("probe.html")
	must("unter/tief.md")
	must(".git/config")
	must("node_modules/pkg/index.js")

	got, capped := fzWalk(dir, "", 200, 20000)
	if capped {
		t.Fatal("a small tree was reported as capped")
	}
	joined := strings.Join(got, " ")
	for _, want := range []string{"probe.html", "unter/tief.md"} {
		if !strings.Contains(joined, want) {
			t.Errorf("walk missed %q: %v", want, got)
		}
	}
	for _, unwanted := range []string{".git", "node_modules"} {
		if strings.Contains(joined, unwanted) {
			t.Errorf("walk descended into %q: %v", unwanted, got)
		}
	}
}

// TestShowOpenDirListsAndDescends: the dialog has a heading, ".." and the
// entries, directories first; Enter on a directory shows that directory.
func TestShowOpenDirListsAndDescends(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "unter"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newTestApp(t, textLines(2))
	a.showOpenDir(dir)

	lines := make([]string, len(a.page.Lines))
	for i, l := range a.page.Lines {
		lines[i] = l.Text
	}
	text := strings.Join(lines, "|")
	for _, want := range []string{"Verzeichnis:", "..", "unter/", "a.txt"} {
		if !strings.Contains(text, want) {
			t.Errorf("dialog misses %q: %s", want, text)
		}
	}
	if !strings.HasPrefix(lines[1], "..") {
		t.Errorf("row 1 is %q, want the way up", lines[1])
	}

	// Enter on "unter/" goes one level deeper, the heading stays the same kind.
	a.view.CursorRow = 2
	if err := a.dialogEnter(a.curCtx); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(a.page.Lines[0].Text, "unter") {
		t.Fatalf("did not descend: %q", a.page.Lines[0].Text)
	}
}

// TestOpenDialogOpensAFile: Enter on a file loads it with the normal reader.
func TestOpenDialogOpensAFile(t *testing.T) {
	a := newTestApp(t, textLines(2))
	a.sess = fetch.New()
	a.showOpenDir("../../testdata")

	want := -1
	for i, l := range a.page.Lines {
		if l.Text == "form.html" {
			want = i
			break
		}
	}
	if want < 0 {
		t.Fatalf("form.html is not in the dialog: %d rows", len(a.page.Lines))
	}
	a.view.CursorRow = want
	if err := a.dialogEnter(a.curCtx); err != nil {
		t.Fatalf("open: %v", err)
	}
	if !strings.HasSuffix(a.page.URL, "testdata/form.html") {
		t.Fatalf("the dialog opened %q", a.page.URL)
	}
	if a.dlg != nil {
		t.Fatal("the dialog stayed open after opening a file")
	}
}

// TestEscapeClosesADialog: Esc goes back to the page the dialog was opened
// from, without loading anything.
func TestEscapeClosesADialog(t *testing.T) {
	a := newTestApp(t, textLines(4))
	before := a.page
	a.showOpenDir("../../testdata")
	if a.page == before {
		t.Fatal("the dialog did not open")
	}
	a.dispatch(tcell.NewEventKey(tcell.KeyEscape, 0, tcell.ModNone))
	if a.page != before {
		t.Fatal("Esc did not close the dialog")
	}
	if a.dlg != nil {
		t.Fatal("the dialog state survived Esc")
	}
}

// TestEscapeLeavesAFetchedPage: Esc is not "back" on a page from the network.
func TestEscapeLeavesAFetchedPage(t *testing.T) {
	a := newTestApp(t, textLines(3))
	before := a.page
	a.escape(a.curCtx)
	if a.page != before {
		t.Fatal("Esc moved away from a fetched page")
	}
}
