package main

import (
	"fmt"
	"strings"

	"github.com/gurucoyote/suntoad/internal/ui/prompt"
)

// commentEdit is one block the visitor touched inline: the original text and
// the version as edited. The diff between them says what the comment is;
// deletions never become a comment (suntoad-15k).
type commentEdit struct {
	block  int
	orig   string
	edited string
}

// commentHunk is one place where the visitor added text, with the original
// lines around it.
type commentHunk struct {
	anchor int // line index in the original the addition follows
	text   string
}

// diffAdditions compares original and edited line by line and returns only
// what was added. Removed lines stay silent: they are not sent anywhere.
func diffAdditions(orig, edited string) []commentHunk {
	o := strings.Split(strings.TrimRight(orig, "\n"), "\n")
	e := strings.Split(strings.TrimRight(edited, "\n"), "\n")
	// Longest common subsequence, so an insertion in the middle keeps its
	// anchor instead of looking like a full rewrite.
	dp := make([][]int, len(o)+1)
	for i := range dp {
		dp[i] = make([]int, len(e)+1)
	}
	for i := len(o) - 1; i >= 0; i-- {
		for j := len(e) - 1; j >= 0; j-- {
			if o[i] == e[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}
	var hunks []commentHunk
	var cur []string
	anchor := 0
	flush := func() {
		if len(cur) > 0 {
			hunks = append(hunks, commentHunk{anchor: anchor, text: strings.Join(cur, "\n")})
			cur = nil
		}
	}
	i, j := 0, 0
	for i < len(o) && j < len(e) {
		switch {
		case o[i] == e[j]:
			flush()
			i++
			j++
		case dp[i+1][j] >= dp[i][j+1]:
			i++ // removed: silent
		default:
			if len(cur) == 0 {
				anchor = i
			}
			cur = append(cur, e[j])
			j++
		}
	}
	for j < len(e) {
		if len(cur) == 0 {
			anchor = i
		}
		cur = append(cur, e[j])
		j++
	}
	flush()
	return hunks
}

// commentFor builds the context of one edit: 2 lines before and 1 after each
// addition, and the addition itself as the note. No additions, no comment.
func commentFor(edit commentEdit) string {
	hunks := diffAdditions(edit.orig, edit.edited)
	if len(hunks) == 0 {
		return ""
	}
	lines := strings.Split(strings.TrimRight(edit.orig, "\n"), "\n")
	var b strings.Builder
	fmt.Fprintf(&b, "comment on block %d:\n", edit.block+1)
	for _, h := range hunks {
		for k := max(h.anchor-2, 0); k < h.anchor && k < len(lines); k++ {
			fmt.Fprintf(&b, "> %s\n", lines[k])
		}
		fmt.Fprintf(&b, "note: %s\n", h.text)
		if h.anchor < len(lines) {
			fmt.Fprintf(&b, "> %s\n", lines[h.anchor])
		}
	}
	return b.String()
}

// buildCommentMessage puts every edited block into one message. Empty edits
// (only deletions, or no change) leave the message out entirely.
func buildCommentMessage(edits []commentEdit) string {
	var parts []string
	for _, e := range edits {
		if c := commentFor(e); c != "" {
			parts = append(parts, c)
		}
	}
	return strings.Join(parts, "\n")
}

// commentBlockAtCursor is the block under the cursor on a conversation page,
// or -1.
func (a *app) commentBlockAtCursor() int {
	if a.ai == nil || a.view.CursorRow < 0 || a.view.CursorRow >= len(a.ai.rows) {
		return -1
	}
	n := a.ai.rows[a.view.CursorRow]
	if n == nil {
		return -1
	}
	return n.block
}

// commentStartValue is what the input line opens with for one edit: i puts
// the cursor after the first character, o on a new line below the text.
func commentStartValue(text string, after bool) (string, int) {
	if after {
		v := text + "\n"
		return v, len([]rune(v))
	}
	cursor := 0
	if len([]rune(text)) > 0 {
		cursor = 1
	}
	return text, cursor
}

// startCommentEdit puts the block under the cursor into the input line for
// editing: i starts after the first character, o on a new line below, the
// way a document is edited. Ctrl+Enter stores the edit; it does not send.
func (a *app) startCommentEdit(after bool) {
	blk := a.commentBlockAtCursor()
	if blk < 0 || a.ai == nil || a.ai.sess == nil || blk >= len(a.ai.sess.Blocks) {
		a.msg = "no block here to comment on"
		return
	}
	if a.commentOrig == nil {
		a.commentOrig = make(map[int]string)
		a.commentEdited = make(map[int]string)
	}
	text := a.ai.sess.Blocks[blk].Text
	a.commentOrig[blk] = text
	a.commentBlock = blk
	a.ps.Start(prompt.PromptCommand, "", nil)
	// The line must close again when the prompt returns, or the input block
	// keeps standing on the screen after the edit is stored or cancelled and
	// the reader cannot tell whether the mode ended (Martin, 07.12.).
	defer a.ps.Reset()
	a.ps.Multi = true
	value, cursor := commentStartValue(text, after)
	a.ps.SetValue(value)
	a.ps.Cursor = cursor
	edited, ok := a.runPrompt()
	if ok {
		a.noteComment(blk, edited)
	} else {
		// Ctrl-C threw the edit away. An earlier note on the same block keeps
		// its original, or its diff would have nothing to compare against.
		if _, kept := a.commentEdited[blk]; !kept {
			delete(a.commentOrig, blk)
		}
		a.msg = "comment discarded"
	}
	a.commentBlock = -1
}

// noteComment stores one edit and, with an agent attached, sends it at once:
// the reader wrote the note to say something now, and a second Ctrl+Enter on
// top of the first was not what he expects (Martin, 07.12.). Nothing is lost
// when the send cannot go out - the note stays and Ctrl+Enter sends it later.
func (a *app) noteComment(blk int, edited string) {
	a.commentEdited[blk] = edited
	if a.live != nil {
		a.sendComments()
		return
	}
	a.msg = "comment noted on block " + fmt.Sprint(blk+1) + " - Ctrl+Enter sends all comments"
}

// sendComments compiles every noted edit and sends it as one message. Nothing
// added means nothing sent. The notes are cleared only when the message really
// went out, so a comment is never lost to a busy agent or a connection that is
// still coming up (Martin, 07.12.).
func (a *app) sendComments() bool {
	if len(a.commentEdited) == 0 {
		a.msg = "no comments to send"
		return false
	}
	edits := make([]commentEdit, 0, len(a.commentEdited))
	for blk, edited := range a.commentEdited {
		edits = append(edits, commentEdit{block: blk, orig: a.commentOrig[blk], edited: edited})
	}
	msg := buildCommentMessage(edits)
	if msg == "" {
		a.commentOrig = nil
		a.commentEdited = nil
		a.msg = "no additions - nothing sent"
		return false
	}
	if !a.liveSend(msg) {
		a.msg += " (comment kept)"
		return false
	}
	a.commentOrig = nil
	a.commentEdited = nil
	return true
}
