package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"suntoad/internal/browser"
	"suntoad/internal/docread"
	"suntoad/internal/transcript"
	"suntoad/internal/viewer"
)

// The conversation as a tree of foldable nodes.
//
// Three kinds of grouping, as Martin named them:
//   - a run is output of the same kind next to each other (three tool calls,
//     two blocks of reasoning);
//   - an overgroup holds the runs between two paragraphs of the answer, in
//     their own order - so tool and reasoning keep alternating;
//   - earlier turns are one closed overgroup "Fruehere Interaktionen", because
//     what you want when you come back is the current turn.
//
// The tree is built once and only the lines are drawn again on a fold: the
// node keeps its state, so opening and closing never loses what was open
// inside it (vim's fold level, without the numbers).
type nodeKind int

const (
	nodeTurn nodeKind = iota
	nodeUser
	nodeProse
	nodeThinking
	nodeTool
	nodeRun
	nodeGroup
	// nodeInfo holds the facts about the session (directory, branch, time,
	// block count). It is closed by default: a reader wants the conversation,
	// not the metadata (Martin, 04.12.).
	nodeInfo
)

// node is one foldable piece of the page.
type node struct {
	kind     nodeKind
	block    int // index into Session.Blocks, -1 for a group
	children []*node
	open     bool
	// label is the header of a run or a group; empty for a block, whose
	// header is built from the block itself.
	label string
}

// aiView is the state behind one conversation page.
// pageWriter collects the lines of one layout. It lives on the view while
// build runs, so draw can hold back a streaming line without threading a
// second callback through every branch.
type pageWriter struct {
	lines []browser.Line
	rows  []*node
	cols  int
}

// add writes text wrapped to the page width. dropLast keeps the final, still
// growing line off the screen.
func (w *pageWriter) add(text string, heading int, n *node, dropLast bool) {
	wl := wrap(text, w.cols)
	if dropLast && len(wl) > 0 {
		wl = wl[:len(wl)-1]
	}
	for _, line := range wl {
		w.lines = append(w.lines, browser.Line{Text: line, Heading: heading, Field: -1})
		w.rows = append(w.rows, n)
	}
}

type aiView struct {
	// info is the foldable header of facts about the session; it keeps its
	// state across rebuilds, so opening it stays open.
	info *node
	// w collects the lines while build runs.
	w *pageWriter
	// streamBlock is the index of the block whose answer is still arriving;
	// its last line is held back until it is full (-1 when nothing streams),
	// because a growing line is read out again and again by a screenreader.
	streamBlock int
	// id, harness and dest say which stored session this is, so it can be
	// continued later ("fortsetzen").
	id      string
	harness string
	dest    string
	sess    *transcript.Session
	roots   []*node
	// rows maps a display line to the node it belongs to, nil above the
	// conversation.
	rows []*node
}

// buildTree turns the flat blocks into the foldable tree.
func buildTree(sess *transcript.Session) []*node {
	var turns []*node
	var cur *node
	flush := func() {
		if cur != nil {
			turns = append(turns, cur)
			cur = nil
		}
	}
	for i, b := range sess.Blocks {
		if b.Kind == transcript.KindUser || cur == nil {
			flush()
			cur = &node{kind: nodeTurn, block: -1, open: true}
		}
		switch b.Kind {
		case transcript.KindUser:
			cur.children = append(cur.children, &node{
				kind: nodeUser, block: i,
				label: "Du",
			})
		case transcript.KindAssistant:
			// One header per run of prose, not per block: "Assistent, 12:22"
			// is the anchor a reader jumps to, and repeating it for every
			// fragment would be noise again.
			label := ""
			if i == 0 || sess.Blocks[i-1].Kind != transcript.KindAssistant {
				label = "Assistent"
			}
			cur.children = append(cur.children, &node{kind: nodeProse, block: i, label: label})
		default:
			cur.children = append(cur.children, &node{kind: nodeKindOf(b.Kind), block: i})
		}
	}
	flush()

	// Inside a turn, the outputs between two paragraphs become runs, and the
	// runs become one overgroup.
	for _, turn := range turns {
		var kept, stretch []*node
		flushStretch := func() {
			if len(stretch) == 0 {
				return
			}
			kept = append(kept, groupStretch(stretch)...)
			stretch = nil
		}
		for _, n := range turn.children {
			if n.kind == nodeUser || n.kind == nodeProse {
				flushStretch()
				kept = append(kept, n)
				continue
			}
			stretch = append(stretch, n)
		}
		flushStretch()
		turn.children = kept
	}

	if len(turns) == 0 {
		return nil
	}
	// Only real interactions become "earlier": a turn counts when the visitor
	// spoke in it. Otherwise the greeting of a live session would be filed away
	// as something that happened before (suntoad-ai-live).
	lastUser := -1
	for i, t := range turns {
		for _, c := range t.children {
			if c.kind == nodeUser {
				lastUser = i
			}
		}
	}
	if lastUser <= 0 {
		var flat []*node
		for _, t := range turns {
			flat = append(flat, t.children...)
		}
		return flat
	}
	var earlier []*node
	for _, t := range turns[:lastUser] {
		for _, c := range t.children {
			if c.kind == nodeUser {
				earlier = append(earlier, t)
				break
			}
		}
	}
	if len(earlier) == 0 {
		var flat []*node
		for _, t := range turns {
			flat = append(flat, t.children...)
		}
		return flat
	}
	last := turns[lastUser]
	label := fmt.Sprintf("[+] Frühere Interaktionen (%d Züge", len(earlier))
	if t := turnSpan(sess, earlier); t != "" {
		label += ", " + t
	}
	label += ")"
	g := &node{kind: nodeGroup, block: -1, open: false, children: earlier, label: label}
	return append([]*node{g}, last.children...)
}

// groupStretch turns one stretch of output into runs per kind and, when there
// is more than one run, an overgroup around them in their original order.
func groupStretch(stretch []*node) []*node {
	var runs []*node
	for _, n := range stretch {
		if len(runs) > 0 && runs[len(runs)-1].children[0].kind == n.kind {
			last := runs[len(runs)-1]
			last.children = append(last.children, n)
			continue
		}
		runs = append(runs, &node{kind: nodeRun, block: -1, children: []*node{n}})
	}
	var out []*node
	for _, r := range runs {
		if len(r.children) == 1 {
			// A run of one block needs no wrapper: the block is its own line.
			out = append(out, r.children[0])
			continue
		}
		name := "Werkzeug"
		if r.children[0].kind == nodeThinking {
			name = "Denken"
		}
		r.label = fmt.Sprintf("[+] %s, %d Blöcke", name, len(r.children))
		out = append(out, r)
	}
	if len(out) < 2 {
		return out
	}
	return []*node{{kind: nodeGroup, block: -1, open: true, children: out,
		label: "[+] " + overgroupName(out)}}
}

// turnSpan names the time range of earlier turns, so a closed group still says
// when the work happened.
func turnSpan(sess *transcript.Session, turns []*node) string {
	var from, to time.Time
	for _, t := range turns {
		for _, c := range t.children {
			if c.kind != nodeUser {
				continue
			}
			when := time.Time{}
			if c.block >= 0 && c.block < len(sess.Blocks) {
				when = sess.Blocks[c.block].Time
			}
			if when.IsZero() {
				continue
			}
			if from.IsZero() || when.Before(from) {
				from = when
			}
			if when.After(to) {
				to = when
			}
		}
	}
	if from.IsZero() {
		return ""
	}
	if from.YearDay() == to.YearDay() && from.Year() == to.Year() {
		return from.Format("02.01.")
	}
	return from.Format("02.01.") + "-" + to.Format("02.01.")
}

// overgroupName says what an overgroup holds, not only how many parts:
// "Weitere Ausgaben (2 Werkzeuge, 1 Denken)" tells more than "(3 Gruppen)".
func overgroupName(nodes []*node) string {
	tools, thoughts := 0, 0
	for _, n := range nodes {
		kind := n.kind
		if kind == nodeRun && len(n.children) > 0 {
			kind = n.children[0].kind
		}
		if kind == nodeThinking {
			thoughts++
			continue
		}
		tools++
	}
	var parts []string
	if tools == 1 {
		parts = append(parts, "1 Werkzeug")
	} else if tools > 1 {
		parts = append(parts, fmt.Sprintf("%d Werkzeuge", tools))
	}
	if thoughts == 1 {
		parts = append(parts, "1 Denken")
	} else if thoughts > 1 {
		parts = append(parts, fmt.Sprintf("%d Denken", thoughts))
	}
	if len(parts) == 0 {
		return "Weitere Ausgaben"
	}
	return "Weitere Ausgaben (" + strings.Join(parts, ", ") + ")"
}

func nodeKindOf(k transcript.Kind) nodeKind {
	if k == transcript.KindThinking {
		return nodeThinking
	}
	return nodeTool
}

// foldLabel is the header of a run or group: it names its state.
func foldLabel(n *node) string {
	if n.label == "" {
		return ""
	}
	if n.open {
		return "[-]" + strings.TrimPrefix(n.label, "[+]")
	}
	return n.label
}

// build lays the tree out for the given width.
func (v *aiView) build(cols int) *browser.Page {
	// A line that is still growing is read out again and again by NVDA, so
	// the last line of a streaming answer stays off the screen until it is
	// full - the rule lait uses (Martin, 04.12.).
	a := &pageWriter{cols: cols}
	v.w = a
	add := func(text string, heading int, n *node) {
		a.add(text, heading, n, false)
	}

	title := v.sess.Title
	if title == "" {
		title = "Sitzung " + shortID(v.sess.ID)
	}
	if v.info == nil {
		v.info = &node{kind: nodeInfo, block: -1}
	}
	// The title is the fold for the facts about the session: Enter on it shows
	// directory, branch, time span and block count (Martin, 04.12.).
	titleLine := title
	if !v.info.open {
		titleLine = title + " +"
	}
	add(titleLine, 1, v.info)
	if v.info.open {
		for _, p := range v.metaParts() {
			add("  "+p, 0, v.info)
		}
	}
	add("", 0, nil)
	for _, n := range v.roots {
		v.draw(n, 0, add)
	}
	v.rows = a.rows
	return browser.BuiltPage(title, a.lines)
}

// draw writes one node and, when it is open, its children.
func (v *aiView) draw(n *node, depth int, add func(string, int, *node)) {
	indent := strings.Repeat("  ", depth)
	switch n.kind {
	case nodeUser:
		b := v.sess.Blocks[n.block]
		add("", 0, n)
		add(indent+n.label+foldMark(n), 2, n)
		v.messageDetailsOpen(n, b, indent, add)
		add("", 0, n)
		for _, l := range paragraphs(b.Text) {
			add(indent+l, 0, n)
		}
		add("", 0, n)
		return
	case nodeProse:
		b := v.sess.Blocks[n.block]
		if n.label != "" {
			add(indent+n.label+foldMark(n), 2, n)
			v.messageDetailsOpen(n, b, indent, add)
		}
		paras := paragraphs(b.Text)
		// The answer still coming in: its last line waits until it is full,
		// unless the text already ends with a newline there.
		streaming := v.streamBlock == n.block && !strings.HasSuffix(b.Text, "\n")
		for i, l := range paras {
			last := i == len(paras)-1
			v.w.add(indent+l, 0, n, streaming && last)
		}
		add("", 0, n)
		return
	case nodeInfo:
		// Drawn as the title line itself (see build).
		return
	case nodeThinking, nodeTool:
		b := v.sess.Blocks[n.block]
		body := b.Result
		if b.Kind == transcript.KindThinking {
			body = b.Text
		}
		if !n.open {
			add(indent+closedBlockLabel(b), 3, n)
			return
		}
		head := "[-] Werkzeug: " + b.Tool
		if b.Kind == transcript.KindThinking {
			head = "[-] Denken"
		}
		add(indent+head, 3, n)
		if b.Kind == transcript.KindToolCall && b.Text != "" {
			add(indent+"  "+b.Text, 0, n)
		}
		for _, l := range splitLines(body) {
			add(indent+"  "+l, 0, n)
		}
		add("", 0, n)
		return
	}
	if n.label != "" {
		add(indent+foldLabel(n), 3, n)
	}
	if !n.open {
		return
	}
	for _, c := range n.children {
		v.draw(c, depth+1, add)
	}
}

// metaParts is the line of facts above the conversation.
func (v *aiView) metaParts() []string {
	var meta []string
	if v.sess.Cwd != "" {
		meta = append(meta, v.sess.Cwd)
	}
	if v.sess.Branch != "" {
		meta = append(meta, "Zweig "+v.sess.Branch)
	}
	if !v.sess.Start.IsZero() {
		meta = append(meta, v.sess.Start.Format("02.01. 15:04")+" bis "+v.sess.Last.Format("02.01. 15:04"))
	}
	meta = append(meta, fmt.Sprintf("%d Blöcke, Enter oder za klappt", len(v.sess.Blocks)))
	return meta
}

// lineCount says "1 Zeile" for one line: a screenreader reads the plural as a
// plural, and "1 Zeilen" sounds wrong.
func lineCount(n int) string {
	if n == 1 {
		return "1 Zeile"
	}
	return fmt.Sprintf("%d Zeilen", n)
}

// foldMark is what a closed header ends with. A single " +" instead of the
// "[+]" used elsewhere: brackets are read out one by one, and in a conversation
// the reader wants the speaker, not punctuation (Martin, 04.12.).
func foldMark(n *node) string {
	if n.open {
		return ""
	}
	return " +"
}

// messageDetailsOpen writes the facts about one message when its header is
// open: the full time, the block number and the size. Closed, the header line
// is all there is.
func (v *aiView) messageDetailsOpen(n *node, b transcript.Block, indent string, add func(string, int, *node)) {
	if !n.open {
		return
	}
	detail := []string{}
	if !b.Time.IsZero() {
		detail = append(detail, "Zeit: "+b.Time.Format("02.01.2006, 15:04:05"))
	}
	detail = append(detail, fmt.Sprintf("Block %d von %d", n.block+1, len(v.sess.Blocks)))
	chars, lines := len([]rune(b.Text)), len(splitLines(b.Text))
	detail = append(detail, fmt.Sprintf("%d Zeichen, %s", chars, lineCount(lines)))
	for _, l := range detail {
		add(indent+"  "+l, 0, n)
	}
}

// closedBlockLabel is the one line a closed tool or thinking block leaves.
func closedBlockLabel(b transcript.Block) string {
	if b.Kind == transcript.KindThinking {
		return fmt.Sprintf("[+] Denken (%d Zeilen)", len(splitLines(b.Text)))
	}
	label := "Werkzeug: " + b.Tool
	if b.Failed {
		label += " (Fehler)"
	}
	if b.Text != "" {
		label += ": " + clipText(b.Text, 48)
	}
	return fmt.Sprintf("[+] %s (%d Zeilen)", label, len(splitLines(b.Result)))
}

// nodeAt is the node under a display line, or nil.
func (v *aiView) nodeAt(row int) *node {
	if row < 0 || row >= len(v.rows) {
		return nil
	}
	return v.rows[row]
}

// foldable reports whether a node has anything to fold.
func foldable(n *node) bool {
	if n == nil {
		return false
	}
	switch n.kind {
	// Every header is a fold: the session title, the prompts and the answers.
	case nodeThinking, nodeTool, nodeRun, nodeGroup, nodeTurn, nodeInfo, nodeUser, nodeProse:
		return true
	}
	return false
}

// aiTogglesAtCursor folds the node under the cursor when Enter is pressed on
// its header. It reports whether it handled the key, so Enter keeps its other
// jobs (link, field) everywhere else.
func (a *app) aiTogglesAtCursor() bool {
	if a.ai == nil || a.page == nil {
		return false
	}
	if !foldable(a.ai.nodeAt(a.view.CursorRow)) {
		return false
	}
	a.aiToggle("toggle")
	return true
}

// aiToggle opens or closes the node under the cursor.
func (a *app) aiToggle(mode string) {
	if a.ai == nil || a.page == nil {
		a.msg = "keine Sitzung offen"
		return
	}
	n := a.ai.nodeAt(a.view.CursorRow)
	if !foldable(n) {
		a.msg = "hier ist kein Block zum Falten (Enter nur auf der Kopfzeile)"
		return
	}
	switch mode {
	case "open":
		n.open = true
	case "close":
		n.open = false
	case "toggle":
		n.open = !n.open
	case "allOpen":
		setAll(a.ai.roots, true)
	case "allClose":
		setAll(a.ai.roots, false)
	}
	a.aiRebuild()
	if n.open {
		a.msg = "aufgeklappt"
	} else {
		a.msg = "zugeklappt"
	}
}

// setAll folds or unfolds every node of the tree.
func setAll(nodes []*node, open bool) {
	for _, n := range nodes {
		if foldable(n) {
			n.open = open
		}
		setAll(n.children, open)
	}
}

// aiRebuild lays the page out again at the current width and keeps the cursor
// on its node - a fold changes every row below it.
func (a *app) aiRebuild() {
	cols := a.pageWidth()
	keep := a.ai.nodeAt(a.view.CursorRow)
	page := a.ai.build(cols)
	a.setPage(page)
	row := a.view.CursorRow
	if keep != nil {
		for i, n := range a.ai.rows {
			if n == keep {
				row = i
				break
			}
		}
	}
	if row >= len(a.view.Lines) {
		row = len(a.view.Lines) - 1
	}
	if row < 0 {
		row = 0
	}
	a.view.CursorRow = row
	a.view.EnsureBounds()
}

// aiPageIfTranscript reads a stored conversation and returns the page for it,
// or nil when the target is not one. The format decision is docread's, so the
// browser and this view cannot disagree about what a transcript is.
func (a *app) aiPageIfTranscript(target string, cols int) *browser.Page {
	if browser.IsURL(target) {
		return nil
	}
	path := strings.TrimPrefix(target, "file://")
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	if docread.Detect(path, raw) != docread.Transcript {
		return nil
	}
	page := a.aiPageFromTranscript(raw, cols)
	// A Claude session can be continued later ("fortsetzen"): remember which
	// one this is, taken from the file name Claude Code uses.
	if page != nil && strings.Contains(filepath.ToSlash(path), "/.claude/") {
		a.ai.id = strings.TrimSuffix(filepath.Base(path), ".jsonl")
		a.ai.harness = "claude"
	}
	return page
}

// aiPageFromTranscript builds the conversation page from the bytes of a stored
// session, which for another machine came over ssh.
func (a *app) aiPageFromTranscript(raw []byte, cols int) *browser.Page {
	sess, err := transcript.Parse(bytes.NewReader(raw))
	if err != nil {
		return nil
	}
	return a.aiPageFromSession(sess, cols)
}

// aiPageFromSession shows a conversation that is already parsed - the hermes
// reader hands one over instead of a file (suntoad-ai-hermes).
func (a *app) aiPageFromSession(sess *transcript.Session, cols int) *browser.Page {
	a.ai = &aiView{sess: sess, roots: buildTree(sess)}
	return a.ai.build(cols)
}

// wrap breaks a line at spaces for the given width, the way the rest of the
// program does.
func wrap(text string, cols int) []string {
	if cols <= 0 || text == "" {
		return []string{text}
	}
	out := viewer.FormatLines([][]rune{[]rune(text)}, cols)
	res := make([]string, 0, len(out))
	for _, l := range out {
		res = append(res, string(l))
	}
	if len(res) == 0 {
		return []string{""}
	}
	return res
}

// paragraphs splits prose into source lines, without the blank ends.
func paragraphs(text string) []string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		out = append(out, strings.TrimRight(l, " \t"))
	}
	return out
}

func splitLines(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(strings.TrimRight(text, "\n"), "\n")
}

func shortID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

// clipText shortens a command for a folded header; the full text stays in the
// opened block.
func clipText(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "..."
}
