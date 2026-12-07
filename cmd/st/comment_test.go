package main

import (
	"strings"
	"testing"
)

// TestOnlyAdditionsBecomeComments: an inserted line is a comment, a deleted
// line is silent, and a changed line only comes out as the addition.
func TestOnlyAdditionsBecomeComments(t *testing.T) {
	orig := "one\ntwo\nthree"
	edited := "one\nNOTE here\ntwo"
	hunks := diffAdditions(orig, edited)
	if len(hunks) != 1 {
		t.Fatalf("%d hunks, want 1: %+v", len(hunks), hunks)
	}
	if hunks[0].text != "NOTE here" {
		t.Errorf("hunk = %q, want %q", hunks[0].text, "NOTE here")
	}
	if hunks := diffAdditions(orig, "one\nthree"); len(hunks) != 0 {
		t.Errorf("deletion gave hunks: %+v", hunks)
	}
	if hunks := diffAdditions(orig, orig); len(hunks) != 0 {
		t.Errorf("unchanged gave hunks: %+v", hunks)
	}
}

// TestCommentCarriesNarrowContext: the comment is the addition with two
// lines before and one after, never the whole answer.
func TestCommentCarriesNarrowContext(t *testing.T) {
	orig := strings.Join([]string{"l1", "l2", "l3", "l4", "l5"}, "\n")
	edited := "l1\nl2\nl3\nMY NOTE\nl4\nl5"
	c := commentFor(commentEdit{block: 0, orig: orig, edited: edited})
	if !strings.Contains(c, "note: MY NOTE") {
		t.Errorf("note missing:\n%s", c)
	}
	for _, want := range []string{"> l2", "> l3", "> l4"} {
		if !strings.Contains(c, want) {
			t.Errorf("context %q missing:\n%s", want, c)
		}
	}
	if strings.Contains(c, "> l1") || strings.Contains(c, "> l5") {
		t.Errorf("context too wide, whole answer leaked:\n%s", c)
	}
}

// TestCommentStartPutsTheCursorWhereTheKeyPromises: i opens the block with
// the cursor after the first character, o on a new line below, the way a
// document is edited.
func TestCommentStartPutsTheCursorWhereTheKeyPromises(t *testing.T) {
	value, cursor := commentStartValue("antwort", false)
	if value != "antwort" || cursor != 1 {
		t.Errorf("i gave (%q, %d), want (\"antwort\", 1)", value, cursor)
	}
	value, cursor = commentStartValue("antwort", true)
	if value != "antwort\n" || cursor != len([]rune("antwort\n")) {
		t.Errorf("o gave (%q, %d), want the text and a new line below", value, cursor)
	}
	if _, cursor = commentStartValue("", false); cursor != 0 {
		t.Errorf("empty block gave cursor %d, want 0", cursor)
	}
}

// TestBuildMessageSkipsSilentEdits: an edit with only deletions contributes
// nothing, so the message only holds blocks the visitor actually added to.
func TestBuildMessageSkipsSilentEdits(t *testing.T) {
	msg := buildCommentMessage([]commentEdit{
		{block: 0, orig: "a\nb\nc", edited: "a\nc"},
		{block: 1, orig: "x\ny", edited: "x\ny\nadded note"},
	})
	if strings.Contains(msg, "block 1:") {
		t.Errorf("deletion-only block in message:\n%s", msg)
	}
	if !strings.Contains(msg, "block 2:") || !strings.Contains(msg, "added note") {
		t.Errorf("addition missing:\n%s", msg)
	}
	empty := buildCommentMessage([]commentEdit{{block: 0, orig: "a\nb", edited: "a"}})
	if empty != "" {
		t.Errorf("deletion-only message = %q, want empty", empty)
	}
}

// TestOneStoreSendsWithAnAgent: the reader writes his note and presses Ctrl+Enter
// once; with an agent attached it goes out at once, without a second press. A
// send that cannot happen keeps the note and says so (Martin, 07.12.).
func TestOneStoreSendsWithAnAgent(t *testing.T) {
	a := newTestApp(t, textLines(2))
	a.commentOrig = map[int]string{}
	a.commentEdited = map[int]string{}
	a.noteComment(0, "one\nmy note")
	if !strings.Contains(a.msg, "comment noted on block 1") {
		t.Fatalf("without an agent the note said %q", a.msg)
	}
	if len(a.commentEdited) != 1 {
		t.Fatal("the note was not kept without an agent")
	}

	a.live = &liveState{} // attached, but no connection yet
	a.noteComment(0, "one\nmy note")
	if !strings.Contains(a.msg, "comment kept") {
		t.Fatalf("a failed send said %q", a.msg)
	}
	if len(a.commentEdited) != 1 {
		t.Fatal("the note was lost when the send failed")
	}
}
