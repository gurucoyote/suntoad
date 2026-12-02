package sessions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sessionJSONL = `{"type":"ai-title","aiTitle":"Titel aus der Datei","sessionId":"s-1"}
{"parentUuid":null,"isSidechain":false,"type":"user","message":{"role":"user","content":"erster Prompt"},"uuid":"u1","timestamp":"2026-11-26T13:56:00Z","cwd":"/home/martin/projekt","gitBranch":"b1","sessionId":"s-1"}
{"parentUuid":"u1","isSidechain":false,"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"Erste Antwort."}]},"uuid":"a1","timestamp":"2026-11-26T13:57:00Z","sessionId":"s-1"}
{"parentUuid":"a1","isSidechain":false,"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"Letzte Antwort, die die Sitzung ausmacht."}]},"uuid":"a2","timestamp":"2026-11-26T13:58:00Z","sessionId":"s-1"}
`

// TestProjectDirIsHowClaudeNamesAProject: the directory name is derived from
// the working directory, so the picker can look one project up directly.
func TestProjectDirIsHowClaudeNamesAProject(t *testing.T) {
	got := ProjectDir("/home/martin/dpl_server_dmvc")
	if got != "-home-martin-dpl-server-dmvc" {
		t.Fatalf("ProjectDir = %q", got)
	}
}

// TestClaudeListsByProjectAndShowsTheLastWord: the entry carries the last
// answer, not the first - that is what identifies a session.
func TestClaudeListsByProjectAndShowsTheLastWord(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ProjectDir("/home/martin/projekt"))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "s-1.jsonl"), []byte(sessionJSONL), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SUNTOAD_CLAUDE_DIR", root)

	entries, err := Claude{}.List("/home/martin/projekt", false)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("%d entries, want 1", len(entries))
	}
	e := entries[0]
	if e.ID != "s-1" {
		t.Errorf("id = %q", e.ID)
	}
	if !strings.Contains(e.LastText, "Letzte Antwort") {
		t.Errorf("last text = %q", e.LastText)
	}
	if strings.Contains(e.LastText, "Erste Antwort") {
		t.Error("the entry shows the first answer instead of the last")
	}
	if e.Cwd != "/home/martin/projekt" || e.Branch != "b1" {
		t.Errorf("cwd/branch = %q/%q", e.Cwd, e.Branch)
	}
}

// TestClaudeIgnoresAnotherDirectory: with cwd as default, another project's
// sessions stay out of the list.
func TestClaudeIgnoresAnotherDirectory(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ProjectDir("/home/martin/anders"))
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "s-9.jsonl"), []byte(sessionJSONL), 0o644)
	t.Setenv("SUNTOAD_CLAUDE_DIR", root)

	entries, err := Claude{}.List("/home/martin/projekt", false)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("%d entries for a project that has none", len(entries))
	}
	all, err := Claude{}.List("/home/martin/projekt", true)
	if err != nil {
		t.Fatalf("List all: %v", err)
	}
	if len(all) != 1 {
		t.Fatalf("all: %d entries, want 1", len(all))
	}
}

// TestUnknownHarnessIsNamed: a name the picker does not know says so.
func TestUnknownHarnessIsNamed(t *testing.T) {
	if _, err := New("cursor"); err == nil {
		t.Fatal("an unknown harness was accepted")
	}
}
