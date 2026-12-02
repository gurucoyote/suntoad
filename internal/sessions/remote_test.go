package sessions

import (
	"strings"
	"testing"
)

// TestParseDumpReadsHeaderAndTail: one ssh call carries several files, so the
// header line must separate them and the tail must be read as usual.
func TestParseDumpReadsHeaderAndTail(t *testing.T) {
	tail := `{"type":"user","cwd":"/home/martin/projekt","gitBranch":"main","message":{"role":"user","content":"anfang"}}
{"type":"assistant","aiTitle":"Deploy vorbereiten","message":{"role":"assistant","content":[{"type":"text","text":"Die Datei ist angelegt."}]}}
`
	dump := "@@F aaaa-1111.jsonl 4096 1764684000\n" +
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"halb` + "\n" +
		tail + "\n" +
		"@@F bbbb-2222.jsonl 900 1764680000\n" + tail

	got := parseDump(dump, "/home/martin/.claude/projects/-home-martin-projekt")
	if len(got) != 2 {
		t.Fatalf("%d Einträge, want 2", len(got))
	}
	a := got[0]
	if a.ID != "aaaa-1111" || a.Size != 4096 || a.Last.Unix() != 1764684000 {
		t.Errorf("Kopf nicht gelesen: %+v", a)
	}
	if a.Cwd != "/home/martin/projekt" || a.Branch != "main" {
		t.Errorf("cwd/branch: %q %q", a.Cwd, a.Branch)
	}
	if a.Title != "Deploy vorbereiten" {
		t.Errorf("Titel = %q", a.Title)
	}
	if !strings.Contains(a.LastText, "Die Datei ist angelegt") {
		t.Errorf("letzte Aussage = %q", a.LastText)
	}
	if !strings.HasSuffix(got[1].Path, "bbbb-2222.jsonl") {
		t.Errorf("Pfad = %q", got[1].Path)
	}
	if got[1].Last.After(got[0].Last) {
		t.Errorf("zweiter Eintrag ist neuer als der erste")
	}
}

// TestProjectDirForRemoteIsTheSameName: the far side computes directory names
// the same way, so our path needs no translation.
func TestProjectDirForRemoteIsTheSameName(t *testing.T) {
	if got := ProjectDir("/home/martin/dpl_server_dmvc"); got != "-home-martin-dpl-server-dmvc" {
		t.Fatalf("ProjectDir = %q", got)
	}
}
