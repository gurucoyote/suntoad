package transcript

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestParseLaitReadsARealSession: the fixture proves the shape, but lait's own
// database is the only proof the reading works on what lait really writes. It is
// skipped where lait has never run.
func TestParseLaitReadsARealSession(t *testing.T) {
	bin, err := exec.LookPath("sqlite3")
	if err != nil {
		t.Skip("sqlite3 fehlt")
	}
	home, _ := os.UserHomeDir()
	db := filepath.Join(home, ".config", "lait", "data", "state", "search.db")
	if _, err := os.Stat(db); err != nil {
		t.Skip("keine lait-Datenbank")
	}
	out, err := exec.Command(bin, "-readonly", db,
		"SELECT session_id FROM messages GROUP BY session_id ORDER BY COUNT(*) DESC LIMIT 1;").Output()
	if err != nil {
		t.Skipf("lait-Datenbank nicht lesbar: %v", err)
	}
	id := strings.TrimSpace(string(out))
	if id == "" {
		t.Skip("keine Sitzung")
	}
	s, err := ParseLait(db, id)
	if err != nil {
		t.Fatalf("ParseLait: %v", err)
	}
	if len(s.Blocks) == 0 {
		t.Fatal("keine Blöcke aus einer echten Sitzung")
	}
	user, tool := 0, 0
	for _, b := range s.Blocks {
		switch b.Kind {
		case KindUser:
			user++
			if isLaitBookkeeping(b.Text) {
				t.Errorf("Buchhaltung im Verlauf: %.60q", b.Text)
			}
		case KindToolCall:
			tool++
		}
	}
	if user == 0 || tool == 0 {
		t.Fatalf("Nutzer %d, Werkzeug %d - eine echte Sitzung hat beides", user, tool)
	}
}

// TestParseLaitKeepsResultsAndDropsBookkeeping: lait stores the tool result as
// its own row and the call not at all, and it feeds itself a memory block that
// no reader wants in the conversation.
func TestParseLaitKeepsResultsAndDropsBookkeeping(t *testing.T) {
	bin, err := exec.LookPath("sqlite3")
	if err != nil {
		t.Skip("sqlite3 fehlt")
	}
	db := filepath.Join(t.TempDir(), "search.db")
	setup := `
CREATE TABLE sessions (id TEXT PRIMARY KEY, created_at INTEGER, title TEXT, model_name TEXT, skill_names TEXT, exit_reason TEXT);
CREATE TABLE messages (id INTEGER PRIMARY KEY AUTOINCREMENT, session_id TEXT, role TEXT,
  content TEXT, ts INTEGER, token_count INTEGER, duration_ms INTEGER, prompt_tokens INTEGER,
  completion_tokens INTEGER, tool_use_id TEXT);
INSERT INTO sessions VALUES ('s1', 1764684000, '', '', '', '');
INSERT INTO messages (session_id, role, content, ts, tool_use_id) VALUES
  ('s1','user','<memory stand="x">Gedaechtnis</memory>', 1764684000, ''),
  ('s1','user','welche ordner?', 1764684010, ''),
  ('s1','assistant','', 1764684020, ''),
  ('s1','tool','a.txt
b.txt', 1764684030, 'call_1'),
  ('s1','assistant','Zwei Dateien.', 1764684040, '');
`
	if out, err := exec.Command(bin, db, setup).CombinedOutput(); err != nil {
		t.Fatalf("Fixture: %v: %s", err, out)
	}
	s, err := ParseLait(db, "s1")
	if err != nil {
		t.Fatalf("ParseLait: %v", err)
	}
	var kinds []string
	for _, b := range s.Blocks {
		kinds = append(kinds, b.Kind.Name())
	}
	want := []string{"user", "tool", "assistant"}
	if len(kinds) != len(want) {
		t.Fatalf("Blöcke %v, want %v", kinds, want)
	}
	for i := range want {
		if kinds[i] != want[i] {
			t.Fatalf("Block %d ist %q, want %q", i, kinds[i], want[i])
		}
	}
	if got := s.Blocks[1].Result; got != "a.txt\nb.txt" {
		t.Fatalf("Ergebnis %q", got)
	}
	if s.Blocks[1].ToolID != "call_1" {
		t.Fatalf("Werkzeugkennung %q", s.Blocks[1].ToolID)
	}
}
