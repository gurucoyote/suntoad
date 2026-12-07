package main

import (
	"context"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/gurucoyote/suntoad/internal/browser"
	"github.com/gurucoyote/suntoad/internal/viewer"
	"github.com/gurucoyote/suntoad/keymap"
	"github.com/gurucoyote/suntoad/nav"
)

// newTestApp is the smallest app the key table needs: a view with lines and a
// page that is not built by the browser. Nothing here touches the network.
func newTestApp(t *testing.T, lines []browser.Line) *app {
	t.Helper()
	navLines := make([]nav.Line, len(lines))
	for i, l := range lines {
		navLines[i] = nav.Line{Heading: l.Heading, ListStart: l.ListStart, Links: len(l.Links), Field: l.Field >= 0}
	}
	a := &app{
		view:         &viewer.Viewer{},
		page:         &browser.Page{Lines: lines, Nav: nav.Build(navLines), Fields: nil},
		commentBlock: -1,
		// The key table runs commands as closures; they read curCtx.
		curCtx: context.Background(),
	}
	a.view.Lines = make([][]rune, len(lines))
	for i, l := range lines {
		a.view.Lines[i] = []rune(l.Text)
	}
	a.keys = a.buildKeymap()
	a.disp = keymap.NewDispatcher(a.keys)
	return a
}

// press sends one rune key through the table, the way the event loop does.
func press(a *app, r rune) {
	a.dispatch(tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone))
}

func textLines(n int) []browser.Line {
	lines := make([]browser.Line, n)
	for i := range lines {
		lines[i] = browser.Line{Text: "zeile", Field: -1}
	}
	return lines
}

// TestKeysGGJumpsToTop: the first g only asks, the second jumps. The pair is a
// sequence in the table, not a flag on the app.
func TestKeysGGJumpsToTop(t *testing.T) {
	a := newTestApp(t, textLines(10))
	a.view.CursorRow = 7
	press(a, 'g')
	if a.view.CursorRow != 7 {
		t.Fatalf("after the first g the cursor moved to %d", a.view.CursorRow)
	}
	if !strings.Contains(a.msg, "g again") {
		t.Fatalf("first g said %q", a.msg)
	}
	press(a, 'g')
	if a.view.CursorRow != 0 {
		t.Fatalf("gg left the cursor on %d, want 0", a.view.CursorRow)
	}
}

// TestKeysEscDropsTheFirstG: any other key is looked up again at the root, and
// Esc also clears the asking message.
func TestKeysEscDropsTheFirstG(t *testing.T) {
	a := newTestApp(t, textLines(10))
	press(a, 'g')
	a.dispatch(tcell.NewEventKey(tcell.KeyEscape, 0, tcell.ModNone))
	if a.msg != "" {
		t.Fatalf("Esc left %q on the status line", a.msg)
	}
	press(a, 'j')
	if a.view.CursorRow != 1 {
		t.Fatalf("j after a dropped g moved to %d, want 1", a.view.CursorRow)
	}
}

// TestKeysDDOnlyInTheHistory: on a fetched page d says where it works and does
// not arm a delete.
func TestKeysDDOnlyInTheHistory(t *testing.T) {
	a := newTestApp(t, textLines(3))
	press(a, 'd')
	if !strings.Contains(a.msg, "history") {
		t.Fatalf("d on a fetched page said %q", a.msg)
	}
	press(a, 'd')
	if a.prof != nil {
		t.Fatal("dd ran without a profile")
	}
	if !strings.Contains(a.msg, "history") {
		t.Fatalf("dd on a fetched page said %q", a.msg)
	}
}

// TestKeysHeadingLevel: 2 jumps to the next level-2 heading, the shifted
// character back. The digits are single presses here, not counts.
func TestKeysHeadingLevel(t *testing.T) {
	lines := textLines(6)
	lines[0].Heading = 1
	lines[2].Heading = 2
	lines[4].Heading = 2
	a := newTestApp(t, lines)

	press(a, '2')
	if a.view.CursorRow != 2 {
		t.Fatalf("2 landed on %d, want 2", a.view.CursorRow)
	}
	press(a, '2')
	if a.view.CursorRow != 4 {
		t.Fatalf("second 2 landed on %d, want 4", a.view.CursorRow)
	}
	press(a, '"')
	if a.view.CursorRow != 2 {
		t.Fatalf("\" landed on %d, want 2", a.view.CursorRow)
	}
	press(a, '!')
	if a.view.CursorRow != 0 {
		t.Fatalf("! landed on %d, want 0", a.view.CursorRow)
	}
}

// TestKeysQuitSetsTheFlag: Ctrl-C leaves at once, Q only after asking twice.
func TestKeysQuitSetsTheFlag(t *testing.T) {
	for _, ev := range []*tcell.EventKey{
		tcell.NewEventKey(tcell.KeyCtrlC, 0, tcell.ModCtrl),
	} {
		a := newTestApp(t, textLines(2))
		a.dispatch(ev)
		if !a.quit {
			t.Errorf("%v did not set quit", ev.Key())
		}
	}
}

// TestProgressUsesTheStatusRow: once the screen is up, a reader's progress
// message belongs in the status row. Written to the terminal instead it leaves
// tcell's model stale, and the next frame keeps the stale cells.
func TestProgressUsesTheStatusRow(t *testing.T) {
	a := newTestApp(t, textLines(3))
	scr := tcell.NewSimulationScreen("UTF-8")
	if err := scr.Init(); err != nil {
		t.Fatalf("init simulation screen: %v", err)
	}
	defer scr.Fini()
	a.scr = scr
	a.progress("lade")
	w, h := scr.Size()
	row := make([]rune, w)
	for x := range row {
		r, _, _, _ := scr.GetContent(x, h-1)
		row[x] = r
	}
	if got := string(row); !strings.HasPrefix(got, "st: lade") {
		t.Fatalf("status row reads %q", strings.TrimRight(got, " "))
	}
}

// TestKeysUnboundIsSilent: a key with no command is unhandled and says nothing,
// as before the table existed. z is no longer free - it starts a fold
// sequence - so this uses a key that still has no command.
func TestKeysUnboundIsSilent(t *testing.T) {
	a := newTestApp(t, textLines(3))
	res, err := a.disp.Feed(toKey(tcell.NewEventKey(tcell.KeyRune, 'Z', tcell.ModNone)))
	if err != nil || res != keymap.ResultUnhandled {
		t.Fatalf("Z gave %v, %v", res, err)
	}
	if a.msg != "" {
		t.Fatalf("unbound key left %q", a.msg)
	}
}

// TestQAsksTwiceBeforeQuitting: one Q must not end a conversation with an agent
// inside it; QQ leaves (Martin, 2026-12-03).
func TestQAsksTwiceBeforeQuitting(t *testing.T) {
	a := newTestApp(t, textLines(2))
	q := tcell.NewEventKey(tcell.KeyRune, 'Q', tcell.ModNone)
	a.dispatch(q)
	if a.quit {
		t.Fatal("one Q quit - it must ask first")
	}
	if !strings.Contains(a.msg, "Q again") {
		t.Fatalf("kein Hinweis auf den zweiten Q: %q", a.msg)
	}
	a.dispatch(q)
	if !a.quit {
		t.Fatal("second Q did not quit")
	}
}

// TestLowerQDoesNotQuit: the old habit is dangerous here, so q alone does
// nothing in the reading view.
func TestLowerQDoesNotQuit(t *testing.T) {
	a := newTestApp(t, textLines(2))
	a.dispatch(tcell.NewEventKey(tcell.KeyRune, 'q', tcell.ModNone))
	if a.quit {
		t.Fatal("q still quits")
	}
}

// TestEscDoesNotStopTheAgent: in a vim-like program Esc ends an insert mode, so
// it must never reach the agent's cancel (Martin, 2026-12-03).
func TestEscDoesNotStopTheAgent(t *testing.T) {
	a := newTestApp(t, textLines(2))
	a.live = &liveState{busy: true, sid: "abc"}
	a.dispatch(tcell.NewEventKey(tcell.KeyEscape, 0, tcell.ModNone))
	if a.msg == "no turn is running here" || strings.Contains(a.msg, "Abbruch") {
		t.Fatalf("Esc still stops the agent: %q", a.msg)
	}
	if a.quit {
		t.Fatal("Esc ended st")
	}
}

// TestCtrlCStopsTheTurnInsteadOfQuitting: with a turn behind it, Ctrl-C asks the
// agent to stop and leaves st alive.
func TestCtrlCStopsTheTurnInsteadOfQuitting(t *testing.T) {
	a := newTestApp(t, textLines(2))
	a.live = &liveState{busy: true, sid: "abc"}
	a.dispatch(tcell.NewEventKey(tcell.KeyCtrlC, 0, tcell.ModCtrl))
	if a.quit {
		t.Fatal("Ctrl-C ended st although a turn was running")
	}
}

// TestSendingFollowsTheAnswer: after sending, the cursor sits at the end where
// the answer appears, and it stays there until the reader presses a key himself
// (Martin, 03.12.).
func TestSendingFollowsTheAnswer(t *testing.T) {
	a := newTestApp(t, textLines(20))
	a.live = &liveState{}
	a.view.CursorRow = 2
	a.live.follow = true
	a.cursorToEnd()
	if a.view.CursorRow != len(a.view.Lines)-1 {
		t.Fatalf("Cursor auf %d, erwartet Ende %d", a.view.CursorRow, len(a.view.Lines)-1)
	}
}

// TestAKeyOfTheReaderStopsFollowing: a movement key takes the cursor back to
// his hands, so the answer stops pulling it away (Martin, 03.12.). ':' is
// exempt in dispatch, because it starts the next message; that path opens the
// prompt and cannot run in a unit test without a terminal.
func TestAKeyOfTheReaderStopsFollowing(t *testing.T) {
	for _, r := range []rune{'j', 'k', 'G'} {
		a := newTestApp(t, textLines(20))
		a.live = &liveState{follow: true}
		a.dispatch(tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone))
		if a.live.follow {
			t.Errorf("%q: follow steht noch", r)
		}
	}
}

// TestCtrlEnterSendsTheNotedComments: in normal mode Ctrl+Enter sends what
// was noted inline, without the colon field (suntoad-15k). With nothing
// noted it says so instead of sending.
func TestCtrlEnterSendsTheNotedComments(t *testing.T) {
	a := newTestApp(t, textLines(2))
	a.dispatch(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModCtrl))
	if a.msg != "no comments to send" {
		t.Fatalf("Ctrl+Enter without comments said %q", a.msg)
	}

	a = newTestApp(t, textLines(2))
	a.live = &liveState{}
	a.commentOrig = map[int]string{0: "one\ntwo"}
	a.commentEdited = map[int]string{0: "one\nmy note\ntwo"}
	a.dispatch(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModCtrl))
	// A live connection with no client behind it answers, so the status
	// proves the send was attempted. The note stays: since 07.12. a comment
	// is only dropped once the message really went out.
	if a.msg != "the connection is not ready yet (comment kept)" {
		t.Fatalf("Ctrl+Enter with comments said %q", a.msg)
	}
	if len(a.commentEdited) != 1 || len(a.commentOrig) != 1 {
		t.Fatal("the noted edit was lost on a failed send")
	}
}

// TestCtrlJSendsTheNotedCommentsToo: in WSL and the Windows Terminal Ctrl+Enter
// arrives as a line feed, which tcell reports as Ctrl+J. A reader pressing
// Ctrl+Enter to send the comments must not get silence (Martin, 07.12.).
func TestCtrlJSendsTheNotedCommentsToo(t *testing.T) {
	a := newTestApp(t, textLines(2))
	a.dispatch(tcell.NewEventKey(tcell.KeyRune, 'j', tcell.ModCtrl))
	if a.msg != "no comments to send" {
		t.Fatalf("Ctrl+J without comments said %q", a.msg)
	}

	a = newTestApp(t, textLines(2))
	a.live = &liveState{}
	a.commentOrig = map[int]string{0: "one\ntwo"}
	a.commentEdited = map[int]string{0: "one\nmy note\ntwo"}
	a.dispatch(tcell.NewEventKey(tcell.KeyRune, 'j', tcell.ModCtrl))
	if a.msg != "the connection is not ready yet (comment kept)" {
		t.Fatalf("Ctrl+J with comments said %q", a.msg)
	}
	if len(a.commentEdited) != 1 || len(a.commentOrig) != 1 {
		t.Fatal("the noted edit was lost on a failed Ctrl+J send")
	}
}
