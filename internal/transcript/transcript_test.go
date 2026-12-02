package transcript

import (
	"strings"
	"testing"
)

// fixture is a transcript with the shapes Claude Code writes: a prompt as a
// plain string, assistant prose, reasoning, a tool call with its result, an
// error result, and the bookkeeping lines a reader must ignore.
const fixture = `{"type":"last-prompt","leafUuid":"u1","sessionId":"sess-1"}
{"type":"mode","mode":"normal","sessionId":"sess-1"}
{"type":"ai-title","aiTitle":"Installer auf Go portieren","sessionId":"sess-1"}
{"type":"api-request-blob","hash":"h","message":{"role":"assistant","content":[{"type":"text","text":"doppelt und falsch"}]},"sessionId":"sess-1"}
{"parentUuid":null,"isSidechain":false,"type":"user","message":{"role":"user","content":"Bitte sieh dir den Branch an"},"uuid":"u1","timestamp":"2026-11-26T13:56:00Z","cwd":"/home/martin/projekt","gitBranch":"feature/go-installer","sessionId":"sess-1"}
{"parentUuid":"u1","isSidechain":false,"type":"assistant","message":{"role":"assistant","content":[{"type":"thinking","thinking":""},{"type":"thinking","thinking":"Erst die Commits zaehlen."},{"type":"text","text":"Ich sehe mir zuerst die Commits an."},{"type":"tool_use","id":"toolu_1","name":"Bash","input":{"command":"git log --oneline -3\nzweite zeile"}}]},"uuid":"a1","timestamp":"2026-11-26T13:56:30Z","sessionId":"sess-1"}
{"parentUuid":"a1","isSidechain":false,"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_1","content":"abc123 erster Commit\ndef456 zweiter","is_error":false}]},"uuid":"u2","timestamp":"2026-11-26T13:56:31Z","sessionId":"sess-1"}
{"parentUuid":"u2","isSidechain":false,"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"<system-reminder>eingesetzter Kontext</system-reminder>"},{"type":"tool_use","id":"toolu_2","name":"Read","input":{"file_path":"/home/martin/projekt/main.go"}}]},"uuid":"a2","timestamp":"2026-11-26T13:57:00Z","sessionId":"sess-1"}
{"parentUuid":"a2","isSidechain":false,"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_2","content":[{"type":"text","text":"package main"}],"is_error":true}]},"uuid":"u3","timestamp":"2026-11-26T13:57:01Z","sessionId":"sess-1"}
{"parentUuid":"u3","isSidechain":false,"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"Fertig."}]},"uuid":"a3","timestamp":"2026-11-26T13:57:30Z","sessionId":"sess-1"}
`

func parseFixture(t *testing.T, src string) *Session {
	t.Helper()
	s, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return s
}

// TestParseKeepsTheConversationAndDropsTheBookkeeping is the core of the
// reader: what a person reads must survive, what the program wrote for itself
// must not.
func TestParseKeepsTheConversationAndDropsTheBookkeeping(t *testing.T) {
	s := parseFixture(t, fixture)

	if s.ID != "sess-1" {
		t.Errorf("session id = %q", s.ID)
	}
	if s.Title != "Installer auf Go portieren" {
		t.Errorf("title = %q", s.Title)
	}
	if s.Cwd != "/home/martin/projekt" || s.Branch != "feature/go-installer" {
		t.Errorf("cwd/branch = %q/%q", s.Cwd, s.Branch)
	}

	var kinds []string
	for _, b := range s.Blocks {
		kinds = append(kinds, b.Kind.Name())
	}
	want := []string{"user", "thinking", "assistant", "tool", "tool", "assistant"}
	if strings.Join(kinds, ",") != strings.Join(want, ",") {
		t.Fatalf("blocks = %v, want %v", kinds, want)
	}

	// The inserted context is not prose and must not read as an answer.
	for _, b := range s.Blocks {
		if strings.Contains(b.Text, "system-reminder") {
			t.Errorf("injected context reached the blocks: %q", b.Text)
		}
		if b.Text == "doppelt und falsch" {
			t.Errorf("a duplicated request blob reached the blocks")
		}
	}
	if s.Skipped == 0 {
		t.Error("Skipped is 0, but the fixture has bookkeeping lines")
	}
}

// TestToolCallCarriesItsResult: the result belongs to the call, because a
// display folds it there.
func TestToolCallCarriesItsResult(t *testing.T) {
	s := parseFixture(t, fixture)

	var calls []Block
	for _, b := range s.Blocks {
		if b.Kind == KindToolCall {
			calls = append(calls, b)
		}
	}
	if len(calls) != 2 {
		t.Fatalf("got %d tool calls, want 2", len(calls))
	}

	if calls[0].Tool != "Bash" {
		t.Errorf("first tool = %q", calls[0].Tool)
	}
	if !strings.HasPrefix(calls[0].Text, "git log --oneline -3") {
		t.Errorf("tool summary = %q", calls[0].Text)
	}
	if strings.Contains(calls[0].Text, "zweite zeile") {
		t.Errorf("tool summary kept the second line: %q", calls[0].Text)
	}
	if calls[0].Result != "abc123 erster Commit\ndef456 zweiter" {
		t.Errorf("first result = %q", calls[0].Result)
	}
	if calls[0].Failed {
		t.Error("first call marked failed")
	}

	if calls[1].Result != "package main" {
		t.Errorf("second result = %q", calls[1].Result)
	}
	if !calls[1].Failed {
		t.Error("second call is not marked failed, but is_error was true")
	}
}

// TestMarkdownShape: the marks the reader navigates by.
func TestMarkdownShape(t *testing.T) {
	s := parseFixture(t, fixture)
	md := s.Markdown()

	for _, want := range []string{
		"# Installer auf Go portieren",
		"## Du, 26.11.", // the clock time depends on the reader's zone
		"### Werkzeug: Bash",
		"### Werkzeug: Read (Fehler)",
		"    abc123 erster Commit",
		"> Erst die Commits zaehlen.",
		"Fertig.",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("Markdown misses %q\n---\n%s", want, md)
		}
	}
	if strings.Contains(md, "system-reminder") {
		t.Error("injected context reached the Markdown")
	}
	if strings.Contains(md, "```") {
		t.Error("the Markdown uses a fence; tool output is indented instead")
	}
}

// TestEmptyInputIsNoError: a truncated or empty file must not fail a reader.
func TestEmptyInputIsNoError(t *testing.T) {
	for _, src := range []string{"", "\n\n", "{not json}\n"} {
		s, err := Parse(strings.NewReader(src))
		if err != nil {
			t.Errorf("Parse(%q): %v", src, err)
		}
		if s == nil || len(s.Blocks) != 0 {
			t.Errorf("Parse(%q) gave blocks", src)
		}
	}
}
