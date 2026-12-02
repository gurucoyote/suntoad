package main

import (
	"bytes"
	"fmt"
	"os"
	"strings"

	"suntoad/internal/browser"
	"suntoad/internal/docread"
	"suntoad/internal/transcript"
	"suntoad/internal/viewer"
)

// aiView is a stored agent conversation as a page the browser builds itself.
//
// It is built here instead of going through the engine because folding needs
// the one thing the engine cannot give: which display line belongs to which
// block. Each block keeps its own lines, so a closed block is one line and an
// open block is many, and the page can be rebuilt in the time it takes to
// format the text - no layout pass, no second truth (suntoad-ai-faltung).
type aiView struct {
	sess *transcript.Session
	// open says which blocks are unfolded. Tools and reasoning start folded:
	// reading the conversation is the job, the noise of the work is not.
	open map[int]bool
	// rows maps a display line to its block, -1 for the front matter.
	rows []int
}

// aiSummary is how many lines a closed block reports, and the one line that
// names it.
func closedLabel(kind transcript.Kind, tool, text, result string, n int, failed bool) string {
	switch kind {
	case transcript.KindToolCall:
		label := "Werkzeug: " + tool
		if failed {
			label += " (Fehler)"
		}
		if text != "" {
			label += ": " + clipText(text, 48)
		}
		return fmt.Sprintf("[+] %s (%d Zeilen)", label, n)
	case transcript.KindThinking:
		return fmt.Sprintf("[+] Denken (%d Zeilen)", n)
	}
	return fmt.Sprintf("[+] %d Zeilen", n)
}

// build lays the conversation out for the given width. The old cursor row is
// preserved by the caller; this returns the page and the block at each row.
func (v *aiView) build(cols int) *browser.Page {
	lines := make([]browser.Line, 0, 256)
	rows := make([]int, 0, 256)
	add := func(text string, heading, block int) {
		for _, w := range wrap(text, cols) {
			lines = append(lines, browser.Line{Text: w, Heading: heading, Field: -1})
			rows = append(rows, block)
		}
	}
	addTop := func(text string, heading int) { add(text, heading, -1) }

	title := v.sess.Title
	if title == "" {
		title = "Sitzung " + shortID(v.sess.ID)
	}
	addTop(title, 1)
	addTop("", 0)
	meta := []string{}
	if v.sess.Cwd != "" {
		meta = append(meta, v.sess.Cwd)
	}
	if v.sess.Branch != "" {
		meta = append(meta, "Zweig "+v.sess.Branch)
	}
	if !v.sess.Start.IsZero() {
		meta = append(meta, v.sess.Start.Format("02.01. 15:04")+" bis "+v.sess.Last.Format("02.01. 15:04"))
	}
	meta = append(meta, fmt.Sprintf("%d Blöcke, z klappt", len(v.sess.Blocks)))
	addTop(strings.Join(meta, " | "), 0)
	addTop("", 0)

	for i, b := range v.sess.Blocks {
		switch b.Kind {
		case transcript.KindUser:
			add("", 0, i)
			label := "Du, " + b.Time.Format("02.01. 15:04")
			add(label, 2, i)
			add("", 0, i)
			for _, para := range paragraphs(b.Text) {
				add(para, 0, i)
			}
			add("", 0, i)
		case transcript.KindAssistant:
			for _, para := range paragraphs(b.Text) {
				add(para, 0, i)
			}
			add("", 0, i)
		case transcript.KindThinking, transcript.KindToolCall:
			body := b.Result
			if b.Kind == transcript.KindThinking {
				body = b.Text
			}
			bodyLines := splitLines(body)
			if !v.open[i] {
				add(closedLabel(b.Kind, b.Tool, b.Text, b.Result, len(bodyLines), b.Failed), 3, i)
				continue
			}
			head := "[-] Werkzeug: " + b.Tool
			if b.Kind == transcript.KindThinking {
				head = "[-] Denken"
			}
			add(head, 3, i)
			if b.Kind == transcript.KindToolCall && b.Text != "" {
				add("    "+b.Text, 0, i)
			}
			for _, l := range bodyLines {
				add("    "+l, 0, i)
			}
			add("", 0, i)
		}
	}
	v.rows = rows
	return browser.BuiltPage(title, lines)
}

// blockAt is the block under a display line, or -1.
func (v *aiView) blockAt(row int) int {
	if row < 0 || row >= len(v.rows) {
		return -1
	}
	return v.rows[row]
}

// toggle opens or closes the block under the cursor and says what happened.
func (a *app) aiToggle(mode string) {
	if a.ai == nil || a.page == nil {
		a.msg = "keine Sitzung offen"
		return
	}
	row := a.view.CursorRow
	b := a.ai.blockAt(row)
	if b < 0 || b >= len(a.ai.sess.Blocks) {
		a.msg = "hier ist kein Block zum Falten"
		return
	}
	blk := a.ai.sess.Blocks[b]
	if blk.Kind != transcript.KindToolCall && blk.Kind != transcript.KindThinking {
		a.msg = "dieser Block faltet nicht"
		return
	}
	switch mode {
	case "open":
		a.ai.open[b] = true
	case "close":
		delete(a.ai.open, b)
	case "toggle":
		if a.ai.open[b] {
			delete(a.ai.open, b)
		} else {
			a.ai.open[b] = true
		}
	case "allOpen":
		for i, x := range a.ai.sess.Blocks {
			if x.Kind == transcript.KindToolCall || x.Kind == transcript.KindThinking {
				a.ai.open[i] = true
			}
		}
	case "allClose":
		a.ai.open = map[int]bool{}
	}
	a.aiRebuild()
	if a.ai.open[b] {
		a.msg = "aufgeklappt"
	} else {
		a.msg = "zugeklappt"
	}
}

// aiTogglesAtCursor folds the block under the cursor when Enter is pressed on
// its header line. It reports whether it handled the key, so Enter keeps its
// other jobs (link, field) everywhere else.
func (a *app) aiTogglesAtCursor() bool {
	if a.ai == nil || a.page == nil {
		return false
	}
	b := a.ai.blockAt(a.view.CursorRow)
	if b < 0 || b >= len(a.ai.sess.Blocks) {
		return false
	}
	k := a.ai.sess.Blocks[b].Kind
	if k != transcript.KindToolCall && k != transcript.KindThinking {
		return false
	}
	a.aiToggle("toggle")
	return true
}

// aiRebuild lays the page out again at the current width and keeps the cursor
// on the block it was on, not on the row number - a fold changes every row
// below it.
func (a *app) aiRebuild() {
	cols := a.pageWidth()
	keep := a.ai.blockAt(a.view.CursorRow)
	page := a.ai.build(cols)
	row := a.view.CursorRow
	a.setPage(page)
	if keep >= 0 {
		for i, b := range a.ai.rows {
			if b == keep {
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
	sess, err := transcript.Parse(bytes.NewReader(raw))
	if err != nil {
		return nil
	}
	a.ai = &aiView{sess: sess, open: map[int]bool{}}
	return a.ai.build(cols)
}

// wrap breaks a line at spaces for the given width, the way the rest of the
// program does; the wrap viewer.FormatLines does the same work for documents.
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

// paragraphs splits a block of prose into lines, one line per source line,
// without the surrounding blank lines.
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

// clipText shortens a command line for a folded header; the full text stays in
// the opened block.
func clipText(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "..."
}
