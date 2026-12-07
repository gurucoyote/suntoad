package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gurucoyote/suntoad/internal/browser"
)

// TestSplitCommand is the shape of a colon line: the command word, then the
// rest untouched - an address must survive intact.
func TestSplitCommand(t *testing.T) {
	cases := []struct{ line, name, rest string }{
		{"open example.com", "open", "example.com"},
		{"open  example.com", "open", "example.com"}, // extra spaces collapse
		{"Open https://example.com/a?b=1", "open", "https://example.com/a?b=1"},
		{"prev 3", "prev", "3"},
		{"saveHtml /tmp/x.html", "savehtml", "/tmp/x.html"},
		{"quit", "quit", ""},
		{"   q   ", "q", ""},
	}
	for _, c := range cases {
		n, r := splitCommand(c.line)
		if n != c.name || r != c.rest {
			t.Errorf("splitCommand(%q) = %q, %q; want %q, %q", c.line, n, r, c.name, c.rest)
		}
	}
}

// TestLooksLikeAddress decides when a colon line may skip the command word.
func TestLooksLikeAddress(t *testing.T) {
	yes := []string{"example.com", "https://example.com", "www.example.com/x", "de.wikipedia.org/wiki/X"}
	no := []string{"open", "example com", "help", "3"}
	for _, s := range yes {
		if !looksLikeAddress(s) {
			t.Errorf("%q should count as an address", s)
		}
	}
	for _, s := range no {
		if looksLikeAddress(s) {
			t.Errorf("%q should not count as an address", s)
		}
	}
}

// TestSaveName covers the file naming: default from the title, the extension
// added, ~ expanded.
func TestSaveName(t *testing.T) {
	dir := t.TempDir()
	got, err := saveName(dir+"/seite", "Titel", ".pdf")
	if err != nil {
		t.Fatalf("saveName: %v", err)
	}
	if got != dir+"/seite.pdf" {
		t.Errorf("got %q, want %q", got, dir+"/seite.pdf")
	}
	// Without a name the suggestion is used, extension included.
	got, err = saveName("", "Titel", ".html")
	if err != nil {
		t.Fatalf("saveName: %v", err)
	}
	if want := "Titel.html"; got[len(got)-len(want):] != want {
		t.Errorf("got %q, want it to end in %q", got, want)
	}
	// A name that already carries a different extension is left alone.
	got, err = saveName(dir+"/seite.htm", "Titel", ".html")
	if err != nil {
		t.Fatalf("saveName: %v", err)
	}
	if got != dir+"/seite.htm" {
		t.Errorf("got %q, want %q", got, dir+"/seite.htm")
	}
}

// TestSaveNameExpandsTheHomeShortcut: "~/x.pdf" lands in the home directory,
// not in a directory literally named "~" next to where the browser started.
func TestSaveNameExpandsTheHomeShortcut(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	got, err := saveName("~/unter/seite", "Titel", ".pdf")
	if err != nil {
		t.Fatalf("saveName: %v", err)
	}
	if want := filepath.Join(home, "unter", "seite.pdf"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	// The directory has to exist, or the write fails with a message that
	// points at the file and not at the missing directory.
	if fi, err := os.Stat(filepath.Join(home, "unter")); err != nil || !fi.IsDir() {
		t.Errorf("the target directory was not created: %v", err)
	}
}

// TestSaveNameKeepsAnExtensionInAnyCase: "Seite.PDF" is already named; adding
// ".pdf" would leave Seite.PDF.pdf, which no reader expects.
func TestSaveNameKeepsAnExtensionInAnyCase(t *testing.T) {
	dir := t.TempDir()
	got, err := saveName(dir+"/Seite.PDF", "Titel", ".pdf")
	if err != nil {
		t.Fatalf("saveName: %v", err)
	}
	if want := dir + "/Seite.PDF"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestSaveNameCreatesTheDirectoriesOnTheWay: a path with a directory that does
// not exist yet is made, not refused.
func TestSaveNameCreatesTheDirectoriesOnTheWay(t *testing.T) {
	dir := t.TempDir()
	got, err := saveName(dir+"/a/b/c/seite", "Titel", ".html")
	if err != nil {
		t.Fatalf("saveName: %v", err)
	}
	if want := dir + "/a/b/c/seite.html"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if fi, err := os.Stat(dir + "/a/b/c"); err != nil || !fi.IsDir() {
		t.Errorf("the nested directory was not created: %v", err)
	}
}

// TestSuggestNameIsUsableAsAFileName: the page's own words become a name in
// one directory. A title with a separator ("TCP/IP" is a common one) used to
// write into a subdirectory and leave the file elsewhere.
func TestSuggestNameIsUsableAsAFileName(t *testing.T) {
	cases := []struct{ title, url, want string }{
		{"TCP/IP", "https://example.com/", "TCP-IP"},
		{"Kapitel: eins", "https://example.com/", "Kapitel- eins"},
		{"", "https://example.com/pfad", "example.com-pfad"},
		{"", "", "seite"},
		{"..", "", "seite"},
	}
	for _, c := range cases {
		a := &app{page: &browser.Page{Title: c.title, URL: c.url}}
		got := a.suggestName()
		if got != c.want {
			t.Errorf("suggestName(title %q, url %q) = %q, want %q", c.title, c.url, got, c.want)
		}
		if strings.ContainsAny(got, `/\`) {
			t.Errorf("suggestName(%q) still carries a path separator: %q", c.title, got)
		}
	}
}

// TestHelpPageListsTheCommands keeps :help honest: every command that exists
// is named there.
func TestHelpPageListsTheCommands(t *testing.T) {
	p := helpPage()
	var all string
	for _, l := range p.Lines {
		all += l.Text + "\n"
	}
	for _, want := range []string{":open", ":reload", ":prev", ":next", ":removeHistory", ":saveHtml", ":savePdf", ":help", ":quit"} {
		if !contains(all, want) {
			t.Errorf(":help does not mention %s", want)
		}
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// TestColonIsTheCommandLineInAConversation: ':' opens the command line
// everywhere, also while an agent is attached. A word that is no command is
// reported as one instead of going to the agent, and :help opens the list
// (Martin, 07.12.: the '!' prefix is gone).
func TestColonIsTheCommandLineInAConversation(t *testing.T) {
	a := newTestApp(t, textLines(2))
	a.live = &liveState{}
	if _, err := a.command(context.Background(), "hallo, mach weiter"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(a.msg, "unknown command") {
		t.Fatalf("msg = %q", a.msg)
	}
	if _, err := a.command(context.Background(), "help"); err != nil {
		t.Fatal(err)
	}
	if a.page == nil || len(a.page.Lines) == 0 {
		t.Fatal("help hat keine Seite gesetzt")
	}
	// The old '!' habit gets a pointer, not "unknown command".
	if _, err := a.command(context.Background(), "!help"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(a.msg, "no '!' needed") {
		t.Fatalf(":!help said %q", a.msg)
	}
}

// TestMsgSendsTheMessage: with an agent attached :msg sends what follows,
// keeping the text as it is typed. Without one it names the way to get one,
// and without text it asks for some (Martin, 07.12.).
func TestMsgSendsTheMessage(t *testing.T) {
	a := newTestApp(t, textLines(2))
	if _, err := a.command(context.Background(), "msg hallo"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(a.msg, "no agent here") {
		t.Fatalf("without an agent msg = %q", a.msg)
	}

	a.live = &liveState{} // attached, no connection yet
	if _, err := a.command(context.Background(), "msg hallo du"); err != nil {
		t.Fatal(err)
	}
	if a.msg != "the connection is not ready yet" {
		t.Fatalf("msg with an agent = %q, want the send attempt", a.msg)
	}
	if _, err := a.command(context.Background(), "msg"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(a.msg, ":msg <text>") {
		t.Fatalf("bare msg = %q", a.msg)
	}
}

// TestMessageLinesKeepTheirBreaks: :msg is prose, so a line break typed into
// the multi-line command line stays; a command line is still joined.
func TestMessageLinesKeepTheirBreaks(t *testing.T) {
	if !isMessageLine("msg zeile eins\nzeile zwei") {
		t.Error("a :msg line was not recognised")
	}
	if isMessageLine("help") || isMessageLine("msgo") {
		t.Error("a command was taken for a message")
	}
}

// TestStoredSessionKeepsRealCommands: the hint must not swallow a command that
// exists - :help still opens the list.
func TestStoredSessionKeepsRealCommands(t *testing.T) {
	a := newTestApp(t, textLines(2))
	a.ai = &aiView{id: "local-56"}
	if _, err := a.command(context.Background(), "help"); err != nil {
		t.Fatal(err)
	}
	if a.page == nil || len(a.page.Lines) == 0 {
		t.Fatal("help hat keine Seite gesetzt")
	}
}
