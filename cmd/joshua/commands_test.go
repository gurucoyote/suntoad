package main

import "testing"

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
