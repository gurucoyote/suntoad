package transcript

import (
	"os/exec"
	"path/filepath"
	"testing"
)

// TestParseHermesPairsCallsWithTheirResults: hermes keeps a call in the
// assistant row and its answer in a later tool row, joined by tool_call_id.
func TestParseHermesPairsCallsWithTheirResults(t *testing.T) {
	bin, err := exec.LookPath("sqlite3")
	if err != nil {
		t.Skip("sqlite3 fehlt")
	}
	db := filepath.Join(t.TempDir(), "state.db")
	setup := `
CREATE TABLE sessions (id TEXT PRIMARY KEY, title TEXT, cwd TEXT, git_branch TEXT);
CREATE TABLE messages (id INTEGER PRIMARY KEY, session_id TEXT, role TEXT, content TEXT,
  tool_call_id TEXT, tool_calls TEXT, tool_name TEXT, timestamp REAL, reasoning TEXT);
INSERT INTO sessions VALUES ('s1','Eine Sitzung','/root/suntoad','main');
INSERT INTO messages VALUES (1,'s1','user','was steht an?','',NULL,NULL,1764684000,'');
INSERT INTO messages VALUES (2,'s1','assistant','Ich sehe nach.','',NULL,NULL,1764684010,'kurz nachdenken');
INSERT INTO messages VALUES (3,'s1','assistant','','','[{"id":"c1","function":{"name":"Bash","arguments":"ls -l"}}]',NULL,1764684020,'');
INSERT INTO messages VALUES (4,'s1','tool','datei-a
datei-b','c1',NULL,'Bash',1764684030,'');
INSERT INTO messages VALUES (5,'s1','assistant','Fertig.','',NULL,NULL,1764684040,'');
`
	if out, err := exec.Command(bin, db, setup).CombinedOutput(); err != nil {
		t.Fatalf("Fixture: %v: %s", err, out)
	}
	s, err := ParseHermes(db, "s1")
	if err != nil {
		t.Fatalf("ParseHermes: %v", err)
	}
	if s.Title != "Eine Sitzung" || s.Cwd != "/root/suntoad" || s.Branch != "main" {
		t.Fatalf("Kopf falsch: %+v", s)
	}
	var kinds []string
	for _, b := range s.Blocks {
		kinds = append(kinds, b.Kind.Name())
	}
	want := []string{"user", "thinking", "assistant", "tool", "assistant"}
	if len(kinds) != len(want) {
		t.Fatalf("Blöcke %v, want %v", kinds, want)
	}
	for i := range want {
		if kinds[i] != want[i] {
			t.Fatalf("Block %d ist %q, want %q (%v)", i, kinds[i], want[i], kinds)
		}
	}
	if got := s.Blocks[3].Result; got != "datei-a\ndatei-b" {
		t.Fatalf("Werkzeugergebnis %q", got)
	}
	if s.Blocks[3].Tool != "Bash" {
		t.Fatalf("Werkzeugname %q", s.Blocks[3].Tool)
	}
	if s.Start.IsZero() || s.Last.IsZero() || !s.Last.After(s.Start) {
		t.Fatalf("Zeiten falsch: %v bis %v", s.Start, s.Last)
	}
}
