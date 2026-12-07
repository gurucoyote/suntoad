package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gurucoyote/suntoad/internal/browser"
)

// shellText is the page as one string, for the tests.
func shellText(p *browser.Page) string {
	var b strings.Builder
	for _, l := range p.Lines {
		b.WriteString(l.Text)
		b.WriteString("\n")
	}
	return b.String()
}

// TestShellRunsAnExternalProgram: the shell buffer runs the command it is given
// and the output becomes the page (suntoad-shell).
func TestShellRunsAnExternalProgram(t *testing.T) {
	r := &shellRenderer{}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "notiz.txt"), []byte("hallo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	page, err := r.Load(context.Background(), "cat notiz.txt", dir, 80, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(shellText(page), "hallo") {
		t.Fatalf("die Ausgabe fehlt: %q", shellText(page))
	}
	if !strings.Contains(page.Title, "cat notiz.txt") {
		t.Fatalf("Titel %q", page.Title)
	}
}

// TestShellSaysWhenACommandFails: a failing command shows its error instead of
// an empty page.
func TestShellSaysWhenACommandFails(t *testing.T) {
	r := &shellRenderer{}
	page, err := r.Load(context.Background(), "ls /gibt/es/nicht", t.TempDir(), 80, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.ToLower(shellText(page)), "no such file") {
		t.Fatalf("Ausgabe %q", shellText(page))
	}
}

// TestShellChangeDirMovesTheBuffer: cd moves the shell buffer, and a following
// command runs there.
func TestShellChangeDirMovesTheBuffer(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "unter")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	a := &app{bufs: []*buffer{{page: shellWelcome(dir), name: "shell", way: "shell", dir: dir}}}
	a.shellChangeDir("unter")
	if a.bufs[0].dir != sub {
		t.Fatalf("Ordner %q, want %q", a.bufs[0].dir, sub)
	}
	a.shellChangeDir("../gibtsnicht")
	if a.bufs[0].dir != sub {
		t.Fatalf("der Puffer wechselte trotz Fehler nach %q", a.bufs[0].dir)
	}
}
