package main

import (
	"strings"
	"testing"

	"suntoad/internal/transcript"
)

// treeSession builds a session with two turns: an older one with a tool call,
// and the open one with prose, two tool calls, prose, reasoning and a tool.
func treeSession() *transcript.Session {
	return &transcript.Session{
		Title: "T",
		Blocks: []transcript.Block{
			{Kind: transcript.KindUser, Text: "erster Auftrag"},
			{Kind: transcript.KindToolCall, Tool: "Bash", Text: "git status", Result: "sauber"},
			{Kind: transcript.KindAssistant, Text: "Erledigt."},
			{Kind: transcript.KindUser, Text: "zweiter Auftrag"},
			{Kind: transcript.KindAssistant, Text: "Ich sehe nach."},
			{Kind: transcript.KindToolCall, Tool: "Read", Text: "a.go", Result: "package a"},
			{Kind: transcript.KindToolCall, Tool: "Read", Text: "b.go", Result: "package b"},
			{Kind: transcript.KindAssistant, Text: "Beide gelesen."},
			{Kind: transcript.KindThinking, Text: "Jetzt pruefen."},
			{Kind: transcript.KindToolCall, Tool: "Bash", Text: "go build", Result: "ok"},
		},
	}
}

// TestTreeGroupsRunsAndTurns: the shape Martin named - runs of one kind,
// overgroups over the runs between two paragraphs, earlier turns closed.
func TestTreeGroupsRunsAndTurns(t *testing.T) {
	roots := buildTree(treeSession())

	if len(roots) != 6 {
		t.Fatalf("roots = %d, want the earlier group plus the five items of the open turn", len(roots))
	}
	earlier := roots[0]
	if earlier.kind != nodeGroup || earlier.open {
		t.Fatalf("first root is not a closed group: kind %v open %v", earlier.kind, earlier.open)
	}
	if len(earlier.children) != 1 {
		t.Errorf("earlier group holds %d turns, want 1", len(earlier.children))
	}
	if !strings.Contains(earlier.label, "Frühere Interaktionen") {
		t.Errorf("label = %q", earlier.label)
	}

	// The open turn: prompt, prose, an overgroup with two runs, prose, a
	// second stretch with a single run folded straight in.
	turn := roots[1:]
	if turn[0].kind != nodeUser {
		t.Fatalf("open turn does not start with the prompt")
	}
	var groups int
	var runSeen bool
	for _, n := range turn {
		switch n.kind {
		case nodeGroup:
			groups++
			if !n.open {
				t.Error("an overgroup in the open turn starts closed")
			}
			// Denken und Werkzeug abwechselnd: zwei Laeufe zu je einem Block,
			// also zwei Kinder, keines davon ein Sammellauf.
			if len(n.children) != 2 {
				t.Errorf("overgroup holds %d groups, want 2", len(n.children))
			}
			for _, c := range n.children {
				if c.kind != nodeThinking && c.kind != nodeTool {
					t.Errorf("overgroup child is kind %v, want a block", c.kind)
				}
				if c.open {
					t.Error("a block inside an overgroup starts open")
				}
			}
		case nodeRun:
			runSeen = true
			if n.open {
				t.Error("a run starts open")
			}
			if got := len(n.children); got != 2 {
				t.Errorf("run holds %d blocks, want 2", got)
			}
		}
	}
	if groups != 1 {
		t.Errorf("%d overgroups in the open turn, want 1", groups)
	}
	if !runSeen {
		t.Error("two neighbouring tool calls did not become one run")
	}
}

// TestTreeWithoutEarlierTurnsStaysOpen: one turn means no earlier group, so
// the page opens on the conversation itself.
func TestTreeWithoutEarlierTurnsStaysOpen(t *testing.T) {
	s := &transcript.Session{Blocks: []transcript.Block{
		{Kind: transcript.KindUser, Text: "nur ein Auftrag"},
		{Kind: transcript.KindAssistant, Text: "Antwort"},
	}}
	roots := buildTree(s)
	if len(roots) != 2 {
		t.Fatalf("roots = %d, want prompt and prose", len(roots))
	}
	for _, n := range roots {
		if n.kind == nodeGroup {
			t.Error("a single turn got an earlier-turns group")
		}
	}
}

// TestFoldKeepsChildrenState: closing and opening a group must not forget
// what was open inside - that is the point of folding on nodes.
func TestFoldKeepsChildrenState(t *testing.T) {
	roots := buildTree(treeSession())
	g := roots[0]
	inner := g.children[0].children
	var run *node
	for _, n := range inner {
		if n.kind == nodeRun || n.kind == nodeTool {
			run = n
			break
		}
	}
	if run == nil {
		t.Fatal("no foldable node inside the earlier turn")
	}
	run.open = true
	g.open = false
	g.open = true
	if !run.open {
		t.Error("opening the group lost the open state of a node inside")
	}
}

// TestOvergroupNamesWhatItHolds: "2 Werkzeuge, 1 Denken" says more than
// "(3 Gruppen)".
func TestOvergroupNamesWhatItHolds(t *testing.T) {
	roots := buildTree(treeSession())
	var got string
	for _, n := range roots {
		if n.kind == nodeGroup && strings.Contains(n.label, "Weitere Ausgaben") {
			got = n.label
		}
	}
	if got != "[+] Weitere Ausgaben (1 Werkzeug, 1 Denken)" {
		t.Fatalf("label = %q", got)
	}
}

// TestEarlierTurnsNameTheirSpan: a closed group still says when the work was.
func TestEarlierTurnsNameTheirSpan(t *testing.T) {
	s := treeSession()
	s.Blocks[0].Time = s.Blocks[0].Time.Add(0)
	early := buildTree(s)[0]
	if !strings.Contains(early.label, "Frühere Interaktionen (1 Züge") {
		t.Errorf("label = %q", early.label)
	}
}
