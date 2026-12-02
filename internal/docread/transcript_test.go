package docread

import (
	"strings"
	"testing"
)

// claudeLines is the smallest transcript that carries the markers Claude Code
// writes: a session id plus the linking or bookkeeping around the messages.
const claudeLines = `{"type":"ai-title","aiTitle":"Titel der Sitzung","sessionId":"s-1"}
{"parentUuid":null,"isSidechain":false,"type":"user","message":{"role":"user","content":"Bitte pruefen"},"uuid":"u1","timestamp":"2026-11-26T13:56:00Z","sessionId":"s-1"}
{"parentUuid":"u1","isSidechain":false,"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"Geprueft."}]},"uuid":"a1","timestamp":"2026-11-26T13:57:00Z","sessionId":"s-1"}
`

// TestDetectTranscript: a .jsonl of Claude Code is a transcript, and another
// JSON lines file is not - reading a foreign log as a conversation would show
// a page full of bookkeeping as if it were talk.
func TestDetectTranscript(t *testing.T) {
	if got := Detect("071275d9.jsonl", []byte(claudeLines)); got != Transcript {
		t.Errorf("Claude transcript detected as %v", got)
	}
	// A session file of another harness: JSON lines, no Claude markers.
	other := `{"role":"user","content":"hallo"}` + "\n" + `{"role":"assistant","content":"moin"}` + "\n"
	if got := Detect("session.jsonl", []byte(other)); got == Transcript {
		t.Error("a foreign .jsonl was taken for a Claude transcript")
	}
	// A plain session id alone is not enough.
	if got := Detect("x.jsonl", []byte(`{"sessionId":"s-1"}`)); got == Transcript {
		t.Error("a bare sessionId was taken for a Claude transcript")
	}
}

// TestTranscriptBecomesHTML: the reader produces a page the browser can lay
// out, with the marks the jump keys use.
func TestTranscriptBecomesHTML(t *testing.T) {
	f, page, _, err := ToHTML("sitzung.jsonl", []byte(claudeLines), "file:///tmp/", "")
	if err != nil {
		t.Fatalf("ToHTML: %v", err)
	}
	if f != Transcript {
		t.Errorf("format = %v", f)
	}
	if !strings.Contains(page, "Titel der Sitzung") || !strings.Contains(page, "Bitte pruefen") {
		t.Errorf("page misses content:\n%s", page)
	}
	if !strings.Contains(page, "<h1") || !strings.Contains(page, "<h2") {
		t.Errorf("page has no headings to jump by:\n%s", page)
	}
}
