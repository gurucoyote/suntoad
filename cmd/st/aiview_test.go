package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gurucoyote/suntoad/internal/browser"
	"github.com/gurucoyote/suntoad/internal/transcript"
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
// earlier turns closed, and no wrapper around the runs: they stand side by
// side on their own lines.
func TestTreeGroupsRunsAndTurns(t *testing.T) {
	roots := buildTree(treeSession(), false)

	if len(roots) != 7 {
		t.Fatalf("roots = %d, want the earlier group plus the six lines of the open turn", len(roots))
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

	// The open turn: prompt, prose, a run of two tool calls, prose, thinking,
	// one more tool call - no group around them.
	turn := roots[1:]
	if turn[0].kind != nodeUser {
		t.Fatalf("open turn does not start with the prompt")
	}
	if turn[2].kind != nodeRun {
		t.Fatalf("two neighbouring tool calls are not one run: kind %v", turn[2].kind)
	}
	if got, want := turn[2].label, "2 Werkzeuge"; got != want {
		t.Errorf("run label = %q, want %q", got, want)
	}
	if n := len(turn[2].children); n != 2 {
		t.Errorf("run holds %d blocks, want 2", n)
	}
	for _, n := range turn {
		if n.kind == nodeGroup {
			t.Error("a wrapper around the runs is back")
		}
		if (n.kind == nodeRun || n.kind == nodeTool || n.kind == nodeThinking) && n.open {
			t.Errorf("kind %v starts open", n.kind)
		}
	}
}

// TestTheChangedPartStandsFirst: a tool line names the tool and what it did,
// not the word "Werkzeug" (Martin, 04.12.).
func TestTheChangedPartStandsFirst(t *testing.T) {
	s := &transcript.Session{Blocks: []transcript.Block{
		{Kind: transcript.KindUser, Text: "frage"},
		{Kind: transcript.KindToolCall, Tool: "search_files", Text: "*.go", Result: "39 Treffer"},
	}}
	v := &aiView{sess: s, roots: buildTree(s, false)}
	page := pageOf(v.build(80))
	if !strings.Contains(page, "search_files *.go") {
		t.Errorf("Werkzeugzeile nennt nicht Werkzeug und Argument:\n%s", page)
	}
	if strings.Contains(page, "Werkzeug:") {
		t.Errorf("die Zeile traegt noch das Label vorn:\n%s", page)
	}
}

// TestTreeWithoutEarlierTurnsStaysOpen: one turn means no earlier group, so
// the page opens on the conversation itself.
func TestTreeWithoutEarlierTurnsStaysOpen(t *testing.T) {
	s := &transcript.Session{Blocks: []transcript.Block{
		{Kind: transcript.KindUser, Text: "nur ein Auftrag"},
		{Kind: transcript.KindAssistant, Text: "Antwort"},
	}}
	roots := buildTree(s, false)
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
	roots := buildTree(treeSession(), false)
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
// TestGroupLabelsStayShort: a closed group says what it holds in one short
// word, no counts and no brackets - every extra word is read out again on each
// pass over the page (Martin, 04.12.).
func TestGroupLabelsStayShort(t *testing.T) {
	roots := buildTree(treeSession(), false)
	var labels []string
	var walk func([]*node)
	walk = func(ns []*node) {
		for _, n := range ns {
			if n.kind == nodeGroup || n.kind == nodeRun {
				labels = append(labels, n.label)
			}
			walk(n.children)
		}
	}
	walk(roots)
	if len(labels) == 0 {
		t.Fatal("keine Gruppen gefunden")
	}
	for _, l := range labels {
		if strings.ContainsAny(l, "[]()") {
			t.Errorf("Klammern im Label: %q", l)
		}
		if len([]rune(l)) > 22 {
			t.Errorf("Label zu lang: %q", l)
		}
	}
}

// TestEarlierTurnsNameTheirSpan: a closed group still says when the work was.
func TestEarlierTurnsAreOneShortLine(t *testing.T) {
	s := treeSession()
	early := buildTree(s, false)[0]
	if early.label != "Frühere Interaktionen" {
		t.Errorf("label = %q", early.label)
	}
}

// TestStreamingAnswerHoldsBackTheGrowingLine: while the answer arrives, its
// last line stays off the screen - NVDA would read it again for every word
// (lait's rule, Martin 04.12.). The line appears as soon as it is full, and
// everything is there when the turn ends.
func TestStreamingAnswerHoldsBackTheGrowingLine(t *testing.T) {
	long := "Dieser Satz ist absichtlich so lang, dass er ueber mehrere Zeilen laeuft, " +
		"und er endet dann mitten im Satz ohne Zeilenumbruch, damit die letzte Zeile " +
		"noch waechst und waechst und noch nicht fertig ist"
	s := &transcript.Session{Blocks: []transcript.Block{
		{Kind: transcript.KindUser, Text: "los"},
		{Kind: transcript.KindAssistant, Text: long},
	}}
	v := &aiView{sess: s, roots: buildTree(s, false)}

	v.streamBlock = 1
	streaming := v.build(40)
	v.streamBlock = -1
	done := v.build(40)

	// With a short answer not even one line may show: the first line is a
	// growing line too.
	short := &transcript.Session{Blocks: []transcript.Block{
		{Kind: transcript.KindUser, Text: "los"},
		{Kind: transcript.KindAssistant, Text: "Ich sehe"},
	}}
	v2 := &aiView{sess: short, roots: buildTree(short, false), streamBlock: 1}
	page := v2.build(40)
	var texts []string
	for _, l := range page.Lines {
		texts = append(texts, l.Text)
	}
	if strings.Contains(strings.Join(texts, "\n"), "Ich sehe") {
		t.Errorf("die erste, noch wachsende Zeile steht schon auf der Seite")
	}
	if len(streaming.Lines) != len(done.Lines)-1 {
		t.Fatalf("streamend %d Zeilen, fertig %d: es muss genau die wachsende Zeile fehlen",
			len(streaming.Lines), len(done.Lines))
	}
	// The block ends with an empty line of its own; the text is the one before.
	lastText := ""
	for i := len(done.Lines) - 1; i >= 0; i-- {
		if done.Lines[i].Text != "" {
			lastText = done.Lines[i].Text
			break
		}
	}
	if !strings.Contains(lastText, "fertig") {
		t.Errorf("letzte Zeile fertig = %q", lastText)
	}

	// A newline at the end means the line is complete: nothing is held back.
	s.Blocks[1].Text = long + "\n"
	v.streamBlock = 1
	withNewline := v.build(40)
	if len(withNewline.Lines) != len(done.Lines) {
		t.Errorf("mit Zeilenumbruch %d Zeilen, erwartet %d", len(withNewline.Lines), len(done.Lines))
	}
}

// TestTitleFoldsTheSessionFacts: the title line is the fold for the facts
// about the session, and the message headers are the folds for their own
// details (Martin, 04.12.).
func TestTitleFoldsTheSessionFacts(t *testing.T) {
	s := treeSession()
	s.Cwd = "/root/suntoad"
	s.Branch = "master"
	v := &aiView{sess: s, roots: buildTree(s, false)}

	closed := pageOf(v.build(80))
	if strings.Contains(closed, "/root/suntoad") {
		t.Errorf("die Metadaten stehen schon in der zugeklappten Fassung:\n%s", closed)
	}
	v.info.open = true
	opened := pageOf(v.build(80))
	if !strings.Contains(opened, "/root/suntoad") || !strings.Contains(opened, "Zweig master") {
		t.Errorf("aufgeklappt fehlen die Metadaten:\n%s", opened)
	}
	if len(strings.Split(opened, "\n")) <= len(strings.Split(closed, "\n")) {
		t.Errorf("aufgeklappt nicht laenger als zugeklappt")
	}
}

// TestMessageHeadersOpenTheirDetails: "Du" and "Assistent" carry their own
// facts, and a run of prose gets one header, not one per fragment.
func TestMessageHeadersOpenTheirDetails(t *testing.T) {
	s := treeSession()
	v := &aiView{sess: s, roots: buildTree(s, false)}
	closed := pageOf(v.build(80))
	if !strings.Contains(closed, "Du +") {
		t.Errorf("keine Faltzeile am Prompt:\n%s", closed)
	}
	if strings.Contains(closed, "Zeit: ") {
		t.Errorf("Details stehen schon zugeklappt da:\n%s", closed)
	}

	// The prompt that is actually visible: the older turn sits inside a closed
	// group and is not drawn.
	var prompt *node
	for _, n := range v.rows {
		if n != nil && n.kind == nodeUser {
			prompt = n
			break
		}
	}
	if prompt == nil {
		t.Fatal("kein sichtbarer Prompt-Knoten")
	}
	prompt.open = true
	opened := pageOf(v.build(80))
	if !strings.Contains(opened, "Du") || !strings.Contains(opened, "Block ") {
		t.Errorf("aufgeklappt fehlen die Details:\n%s", opened)
	}
}

func pageOf(p *browser.Page) string {
	var b strings.Builder
	for _, l := range p.Lines {
		b.WriteString(l.Text)
		b.WriteString("\n")
	}
	return b.String()
}

// TestGrowingLineStaysHiddenAfterAThought: the answer's last line must wait
// until it is full, even when a thought or a tool call follows it in the
// session - that is where the old rule lost the hold and the text came in word
// by word (Martin, 04.12.).
func TestGrowingLineStaysHiddenAfterAThought(t *testing.T) {
	var b strings.Builder // distinct words: identical lines would mask the check
	for i := 1; i <= 60; i++ {
		fmt.Fprintf(&b, "w%d ", i)
	}
	text := b.String()
	s := &transcript.Session{
		Title: "t",
		Blocks: []transcript.Block{
			{Kind: transcript.KindUser, Text: "frage"},
			{Kind: transcript.KindAssistant, Text: text},
			{Kind: transcript.KindThinking, Text: "kurz nachgedacht"},
		},
	}
	v := &aiView{sess: s, roots: buildTree(s, false), streamBlock: 1}
	page := pageOf(v.build(40))

	wl := wrap(strings.TrimSpace(text), 38) // indent "  " on the answer
	if len(wl) < 2 {
		t.Fatalf("Testtext ist nur %d Zeilen lang", len(wl))
	}
	if strings.Contains(page, wl[len(wl)-1]) {
		t.Errorf("die letzte, noch wachsende Zeile steht auf der Seite: %q", wl[len(wl)-1])
	}
	if !strings.Contains(page, wl[0]) {
		t.Errorf("die erste, fertige Zeile fehlt: %q", wl[0])
	}
	if !strings.Contains(page, "Denken") {
		t.Errorf("Denkblock fehlt:\n%s", page)
	}
}

// TestTheTextBlockStaysTheStreamingOne: a thought or a tool call after the
// text does not end the hold; only the end of the turn does.
func TestTheTextBlockStaysTheStreamingOne(t *testing.T) {
	sess := &transcript.Session{Blocks: []transcript.Block{
		{Kind: transcript.KindAssistant, Text: "antwort"},
		{Kind: transcript.KindThinking, Text: "danach ein Gedanke"},
	}}
	if got := streamBlockAfter(true, sess, 0); got != 0 {
		t.Errorf("laufender Zug, Textblock 7: %d", got)
	}
	if got := streamBlockAfter(false, sess, 0); got != -1 {
		t.Errorf("Zug vorbei: %d, erwartet -1", got)
	}
	// The trace points at a thought block: the last answer block is meant.
	if got := streamBlockAfter(true, sess, 1); got != 0 {
		t.Errorf("Spur zeigt auf Denken: %d, erwartet 0", got)
	}
	empty := &transcript.Session{Blocks: []transcript.Block{{Kind: transcript.KindUser, Text: "frage"}}}
	if got := streamBlockAfter(true, empty, -1); got != -1 {
		t.Errorf("kein Text im Zug: %d, erwartet -1", got)
	}
}

// TestFocusLeavesTheThoughtsOut: with :focus nothing but the conversation is
// on the page - thoughts and tool calls are not folded but gone.
func TestFocusLeavesTheThoughtsOut(t *testing.T) {
	s := &transcript.Session{
		Title: "t",
		Blocks: []transcript.Block{
			{Kind: transcript.KindUser, Text: "frage"},
			{Kind: transcript.KindThinking, Text: "ich denke nach"},
			{Kind: transcript.KindToolCall, Tool: "search_files", Text: "*.go"},
			{Kind: transcript.KindAssistant, Text: "antwort"},
		},
	}
	hidden := &aiView{sess: s, roots: buildTree(s, true), hideMeta: true}
	page := pageOf(hidden.build(60))
	if strings.Contains(page, "Denken") {
		t.Errorf("Denkblock steht trotz Fokus auf der Seite:\n%s", page)
	}
	if strings.Contains(page, "search_files") {
		t.Errorf("Werkzeugzeile steht trotz Fokus auf der Seite:\n%s", page)
	}
	if !strings.Contains(page, "antwort") {
		t.Errorf("die Antwort fehlt:\n%s", page)
	}

	shown := &aiView{sess: s, roots: buildTree(s, false)}
	if !strings.Contains(pageOf(shown.build(60)), "Denken") {
		t.Errorf("ohne Fokus fehlt der Denkblock")
	}
}
