package main

import "testing"

// TestSplitFlags: the file may come before or after -o. A person writes
// "st any2html bericht.pdf -o b.html" and should not be told to reorder it.
func TestSplitFlags(t *testing.T) {
	cases := []struct {
		args []string
		out  string
		rest []string
	}{
		{[]string{"a.pdf", "-o", "b.html"}, "b.html", []string{"a.pdf"}},
		{[]string{"-o", "b.html", "a.pdf"}, "b.html", []string{"a.pdf"}},
		{[]string{"a.pdf"}, "", []string{"a.pdf"}},
		{[]string{"-o"}, "", []string{}},
		{[]string{"--o", "b.html", "a.pdf", "c.pdf"}, "b.html", []string{"a.pdf", "c.pdf"}},
	}
	for _, c := range cases {
		out, rest := splitFlags(c.args)
		if out != c.out {
			t.Errorf("%v: out = %q, want %q", c.args, out, c.out)
		}
		if len(rest) != len(c.rest) {
			t.Errorf("%v: rest = %v, want %v", c.args, rest, c.rest)
			continue
		}
		for i := range rest {
			if rest[i] != c.rest[i] {
				t.Errorf("%v: rest = %v, want %v", c.args, rest, c.rest)
			}
		}
	}
}

// TestPictureDir: pictures go next to the output, named after it.
func TestPictureDir(t *testing.T) {
	if got := pictureDir("/tmp/buch.html"); got != "/tmp/buch-bilder" {
		t.Errorf("pictureDir = %q", got)
	}
}
