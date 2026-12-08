package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/gurucoyote/suntoad/internal/acp"
	"github.com/gurucoyote/suntoad/internal/browser"
	"github.com/gurucoyote/suntoad/internal/mcp"
	"github.com/gurucoyote/suntoad/internal/perm"
	"github.com/gurucoyote/suntoad/internal/transcript"
)

// eventLive wakes the key loop when the agent has sent something. The agent
// runs in its own goroutine; the page is only touched on the main one, so a
// draw never races a chunk arriving.
type eventLive struct{ tcell.EventTime }

// liveState is one conversation with a running agent.
type liveState struct {
	mu   sync.Mutex
	cl   *acp.Client
	sid  string
	busy bool
	q    []acp.Update
	// perm is the request waiting for the visitor, answer the channel the
	// decision comes back on (buffered, so a closed browser cannot block it).
	perm   *acp.Permission
	answer chan string
	// follow keeps the reader at the end of the conversation while the answer
	// grows: sent means "I want to read what comes now" (Martin, 03.12.). Any
	// key he presses himself takes the cursor back to his hands.
	follow bool
	// asked is set when the agent asked for permission in this turn. A tool
	// call that writes without it is reported as such: hermes only asks for
	// what its own classifier finds dangerous, so silence is not consent
	// (suntoad-4gz).
	asked bool
	// loading says a stored session is being attached; the agent may replay
	// its history, which is already on screen.
	loading bool
	// target is what --ai named: hermes, claude, hermes@linux.
	target string
}

// startMCP starts the MCP server the agent gets at session/new (suntoad-3md).
// The browser tools run on the display loop via callMCP.
func (a *app) startMCP() []any {
	if a.mcp != nil {
		return []any{a.mcp.Entry()}
	}
	s := mcp.New(a.mcpTools())
	if err := s.Start(); err != nil {
		return nil
	}
	a.mcp = s
	return []any{s.Entry()}
}

// startLive opens an agent over ACP and shows it as a conversation page.
func (a *app) startLive(harness, resumeID string, cols int) {
	cwd, _ := os.Getwd()
	if dir := os.Getenv("SUNTOAD_ACP_CWD"); dir != "" {
		cwd = dir
	} else if isRemote(harness) {
		// Our own path means nothing on the other machine; its home does.
		cwd = remoteHome(harness)
	}
	title := harness + ", live"
	// Continuing a session that is already on screen keeps its blocks; starting
	// fresh gets a greeting line.
	var sess *transcript.Session
	if resumeID != "" && a.ai != nil && a.ai.id == resumeID && a.ai.sess != nil {
		sess = a.ai.sess
		title = a.ai.sess.Title
	} else {
		sess = &transcript.Session{Title: title, Cwd: cwd, Start: time.Now(), Last: time.Now()}
		sess.Blocks = append(sess.Blocks, transcript.Block{
			Kind: transcript.KindAssistant,
			Text: "Connecting to " + harness + " over ACP ...",
			Time: time.Now(),
		})
	}
	// The conversation belongs to the buffer it is opened in: a second buffer
	// can hold a second harness while this one keeps running (suntoad-multi).
	// a.ai and a.live stay the pointers to whatever is in front, so the rest of
	// the program reads them the way it always did.
	live := &liveState{answer: make(chan string, 1), target: harness}
	ai := &aiView{sess: sess, roots: buildTree(sess, a.hideMeta), hideMeta: a.hideMeta, id: resumeID, harness: harness}
	a.startConversation(&conversation{ai: ai, live: live}, title, cols)
	a.msg = "starte " + strings.Join(mustACPCmd(harness), " ") + " ..."

	h := acp.Handler{
		Update: func(u acp.Update) {
			live.mu.Lock()
			live.q = append(live.q, u)
			live.mu.Unlock()
			a.postLive()
		},
		Permission: func(p acp.Permission) string {
			key := perm.Key(harness, p.Tool, p.Target)
			if a.perms.Allowed(key) {
				// st remembered a yes; answer in the agent's own words.
				for _, o := range p.Options {
					if o.Kind == "allow_once" {
						return o.ID
					}
				}
				if len(p.Options) > 0 {
					return p.Options[0].ID
				}
				return "allow_once"
			}
			live.mu.Lock()
			live.perm = &p
			live.asked = true
			live.mu.Unlock()
			a.postLive()
			// The dialog waits for the visitor; a timeout and a closed browser
			// both mean no. Silence must never be taken for permission.
			select {
			case ans := <-live.answer:
				if ans == "" {
					return "reject_once"
				}
				return ans
			case <-time.After(10 * time.Minute):
				return "reject_once"
			case <-live.cl.Closed():
				return "reject_once"
			}
		},
	}
	argv, argvErr := acpCommand(harness)
	if argvErr != nil {
		a.failTo(live, argvErr.Error())
		return
	}
	go func() {
		ctx := context.Background()
		cl, err := acp.Start(ctx, h, argv[0], argv[1:]...)
		if err != nil {
			a.failTo(live, fmt.Sprintf("%s does not start: %v", argv[0], err))
			return
		}
		live.mu.Lock()
		live.cl = cl
		live.mu.Unlock()
		if err := cl.Initialize(ctx); err != nil {
			a.failTo(live, fmt.Sprintf("ACP initialize: %v", err))
			return
		}
		sid := resumeID
		if sid != "" {
			// The id is known before the agent has replayed anything, and a big
			// history can keep session/load busy for minutes. Attach now, let
			// the replay finish in the background.
			live.mu.Lock()
			live.sid = sid
			live.loading = true
			live.mu.Unlock()
			a.msg = "session is continued: history loads, the next message can go already"
			a.noteTo(live, a.msg)
			go func() {
				lctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
				defer cancel()
				note, err := a.resume(lctx, cl, harness, sid, cwd)
				live.mu.Lock()
				live.loading = false
				live.mu.Unlock()
				if err != nil {
					a.noteTo(live, fmt.Sprintf("fortsetzen meldet: %v", err))
					return
				}
				for _, line := range note {
					a.noteTo(live, line)
				}
				a.noteTo(live, "session continued")
			}()
		}
		if sid == "" {
			var err error
			sid, err = cl.NewSession(ctx, cwd, a.startMCP())
			if err != nil {
				a.failTo(live, fmt.Sprintf("ACP session/new: %v", err))
				return
			}
		}
		live.mu.Lock()
		live.sid = sid
		live.loading = false
		live.mu.Unlock()
		if resumeID != "" {
			a.noteTo(live, "session continued")
		} else {
			a.noteTo(live, "bereit")
		}
	}()
}

// startConversation puts a new agent conversation into a buffer and brings it
// to the front. The buffer that was in front keeps its own conversation and
// keeps running behind; :b comes back to it (suntoad-multi).
func (a *app) startConversation(c *conversation, title string, cols int) {
	page := c.ai.build(cols)
	b := &buffer{page: page, name: title, conv: c}
	a.saveBuffer()
	// A transcript on screen that is about to become live is replaced, not
	// duplicated: the same conversation must not sit in two buffers.
	replace := a.ai != nil && a.bufs != nil && a.cur < len(a.bufs)
	if replace && a.bufs[a.cur] != nil && a.bufs[a.cur].conv != nil {
		replace = false
	}
	if replace {
		a.bufs[a.cur] = b
	} else {
		a.bufs = append(a.bufs, b)
		a.cur = len(a.bufs) - 1
	}
	a.ai, a.live = c.ai, c.live
	a.pick = nil
	a.hist, a.fwd = nil, nil
	a.setPage(page)
}

// postLive wakes the key loop.
func (a *app) postLive() {
	if a.scr == nil {
		return
	}
	a.scr.PostEvent(&eventLive{EventTime: tcell.EventTime{}})
}

// noteTo writes a line into that conversation as a note from the program. The
// conversation may not be the one in front: its buffer still gets the line.
func (a *app) noteTo(l *liveState, text string) {
	l.mu.Lock()
	l.q = append(l.q, acp.Update{Kind: "note", Text: text})
	l.mu.Unlock()
	a.postLive()
}

func (a *app) statusTo(l *liveState, text string) {
	l.mu.Lock()
	l.q = append(l.q, acp.Update{Kind: "status", Text: text})
	l.mu.Unlock()
	a.postLive()
}

func (a *app) failTo(l *liveState, text string) {
	l.mu.Lock()
	l.q = append(l.q, acp.Update{Kind: "error", Text: text})
	l.mu.Unlock()
	a.postLive()
}

// liveNote writes a line into the conversation in front.
func (a *app) liveNote(text string) {
	a.live.mu.Lock()
	a.live.q = append(a.live.q, acp.Update{Kind: "note", Text: text})
	a.live.mu.Unlock()
	a.postLive()
}

// liveStatus changes the status line from the agent's goroutine.
func (a *app) liveStatus(text string) {
	a.live.mu.Lock()
	a.live.q = append(a.live.q, acp.Update{Kind: "status", Text: text})
	a.live.mu.Unlock()
	a.postLive()
}

func (a *app) liveFailed(text string) {
	a.live.mu.Lock()
	a.live.q = append(a.live.q, acp.Update{Kind: "error", Text: text})
	a.live.mu.Unlock()
	a.postLive()
}

// liveApply drains what the agent sent and lays the page out again. It runs on
// the main goroutine, called from the key loop.
func (a *app) liveApply() {
	if a.live == nil || a.ai == nil {
		return
	}
	a.live.mu.Lock()
	q := a.live.q
	a.live.q = nil
	ask := a.live.perm
	a.live.perm = nil
	loading := a.live.loading
	a.live.mu.Unlock()
	// A pending question takes the screen: nothing else matters until it is
	// answered, and the conversation comes back afterwards.
	if ask != nil {
		a.permDlg = newPermDialog(*ask)
		page := a.permDlg.build(a.pageWidth())
		a.setPage(page)
		if a.bufs != nil {
			a.putPage(page, "Freigabe")
		}
		a.view.CursorRow = firstChoiceRow(a.permDlg)
		a.msg = "Freigabe: Enter entscheidet, Esc lehnt ab"
		return
	}
	if len(q) == 0 {
		return
	}

	sess := a.ai.sess
	// Following is the reader's wish from the moment he sends: the answer comes
	// where he is looking. A cursor near the end counts too, so reading along
	// during a stream keeps working.
	follow := a.view.CursorRow >= len(a.view.Lines)-3
	if a.live != nil {
		a.live.mu.Lock()
		follow = follow || a.live.follow
		a.live.mu.Unlock()
	}

	lastProse := -1
	for _, u := range q {
		if path := os.Getenv("SUNTOAD_ACP_LOG"); path != "" && u.Kind != "" {
			if f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
				fmt.Fprintf(f, "%s len=%d text=%q\n", u.Kind, len(u.Text), clipText(u.Text, 40))
				f.Close()
			}
		}
		// While a stored session is being attached, the agent may replay its
		// history; it is already on screen.
		if loading {
			continue
		}
		switch u.Kind {
		case "agent_message_chunk":
			if u.Image != nil {
				a.showAgentImage(sess, u.Image)
				break
			}
			if i, ok := appendToBlock(sess, transcript.KindAssistant, u.Text); ok {
				lastProse = i
			}
		case "agent_thought_chunk":
			appendToBlock(sess, transcript.KindThinking, u.Text)
		case "tool_call":
			a.live.mu.Lock()
			asked := a.live.asked
			a.live.mu.Unlock()
			text := u.Status
			if !asked && changesSomething(u.Title) {
				// Name the harness that runs, not the one this was written for:
				// lait and Claude ask differently (or not at all).
				name := a.liveName()
				if i := strings.IndexByte(name, '@'); i > 0 {
					name = name[:i]
				}
				name = strings.TrimSuffix(name, ", live")
				text = fmt.Sprintf("executed without permission? %s only asks for what it considers dangerous: %s", name, text)
			}
			sess.Blocks = append(sess.Blocks, transcript.Block{
				Kind: transcript.KindToolCall, Tool: u.Title, Text: text, Time: time.Now(),
			})
		case "tool_call_update":
			for i := range sess.Blocks {
				if sess.Blocks[i].Tool == u.Title && u.Title != "" {
					sess.Blocks[i].Text = u.Status
				}
			}
		case "status":
			a.msg = u.Text
		case "note", "error":
			sess.Blocks = append(sess.Blocks, transcript.Block{
				Kind: transcript.KindAssistant, Text: u.Text, Time: time.Now(),
			})
		}
	}
	if ask != nil {
		sess.Blocks = append(sess.Blocks, transcript.Block{
			Kind: transcript.KindAssistant, Text: describePerm(*ask), Time: time.Now(),
		})
	}

	sess.Last = time.Now()
	// A busy agent sends its answer in many small pieces. Laying the page out
	// for every piece makes the terminal (and a screenreader) work without
	// pause, so updates are collected and redrawn at most every liveLayout.
	// The block that grew last is the one whose line is still forming. It is
	// not always the last block: a thought or a tool call can follow the text,
	// and then the old rule stopped holding the line back - the answer was
	// written word by word again (Martin, 04.12.).
	a.ai.streamBlock = streamBlockAfter(a.liveTurnRunning(), sess, lastProse)
	if path := os.Getenv("SUNTOAD_ACP_LOG"); path != "" {
		if f, err := os.OpenFile(path+".blocks", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
			fmt.Fprintf(f, "apply blocks=%d lastProse=%d stream=%d kinds=%s\n",
				len(sess.Blocks), lastProse, a.ai.streamBlock, kindsOf(sess))
			f.Close()
		}
	}
	// At most one layout per liveLayout: what arrives in between waits for the
	// next one. The deadline stays where it is, so a stream that never pauses
	// is still drawn every liveLayout instead of being postponed forever.
	if wait := liveLayout - time.Since(a.lastLayout); liveLayout > 0 && wait > 0 && a.liveTurnRunning() {
		if !a.layoutPending {
			a.layoutPending = true
			time.AfterFunc(wait, func() {
				a.layoutPending = false
				a.postLive()
			})
		}
		return
	}
	a.lastLayout = time.Now()
	keep := a.ai.nodeAt(a.view.CursorRow)
	a.ai.roots = buildTree(sess, a.ai.hideMeta)
	page := a.ai.build(a.pageWidth())
	// Nothing new on the page: the text only grew inside the line that is held
	// back. Drawing it again would cost bytes and a screenreader would read
	// the line under the cursor once more (Martin, 04.12.).
	if a.liveTurnRunning() && sameLines(a.page, page) {
		a.traceLive("skip " + lastText(page))
		if a.bufs != nil {
			a.putPage(page, a.liveName())
		}
		return
	}
	a.traceLive(fmt.Sprintf("draw %d %q", len(page.Lines), lastText(page)))
	a.setPage(page)
	if a.bufs != nil {
		a.putPage(page, a.liveName())
	}
	if follow {
		// To the start of the newest answer, where the answer begins: there the
		// reader picks it up and reads on. Only when that start is not on the
		// page does the cursor go to its end (Martin, 04.12.).
		if row := a.answerStartRow(); row >= 0 {
			a.view.CursorRow = row
		} else {
			a.cursorToEnd()
		}
	} else if keep != nil {
		for i, n := range a.ai.rows {
			if n == keep {
				a.view.CursorRow = i
				break
			}
		}
	}
	a.view.EnsureBounds()
}

// traceLive notes a draw or a skipped draw when SUNTOAD_ACP_LOG is set. It is
// how the difference between "the page changed" and "only the held-back line
// grew" became visible (Martin, 04.12.).
func (a *app) traceLive(msg string) {
	path := os.Getenv("SUNTOAD_ACP_LOG")
	if path == "" {
		return
	}
	if f, err := os.OpenFile(path+".draw", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
		fmt.Fprintln(f, msg)
		f.Close()
	}
}

// lastText is the last line of a page, for the trace.
func lastText(p *browser.Page) string {
	if p == nil || len(p.Lines) == 0 {
		return ""
	}
	t := p.Lines[len(p.Lines)-1].Text
	if len(t) > 60 {
		t = t[:60]
	}
	return t
}

// sameLines says whether two pages show the same text, row by row.
func sameLines(a, b *browser.Page) bool {
	if a == nil || b == nil || len(a.Lines) != len(b.Lines) {
		return false
	}
	for i := range a.Lines {
		if a.Lines[i].Text != b.Lines[i].Text || a.Lines[i].Heading != b.Lines[i].Heading {
			return false
		}
	}
	return true
}

// kindsOf names the kinds of the blocks, short, for the trace file.
func kindsOf(sess *transcript.Session) string {
	out := make([]string, 0, len(sess.Blocks))
	for _, b := range sess.Blocks {
		out = append(out, fmt.Sprintf("%d", int(b.Kind)))
	}
	return strings.Join(out, ",")
}

// streamBlockAfter names the block whose last line is still forming: the one
// the last piece of text went into. A thought or a tool call may follow it in
// the session, so "the last block" is not enough (Martin, 04.12.).
func streamBlockAfter(turnRunning bool, sess *transcript.Session, lastProse int) int {
	if !turnRunning {
		return -1
	}
	if lastProse >= 0 && lastProse < len(sess.Blocks) && sess.Blocks[lastProse].Kind == transcript.KindAssistant {
		return lastProse
	}
	// Safety net: should the trace of the last text piece point somewhere else,
	// the last answer block is still the one that grows.
	for i := len(sess.Blocks) - 1; i >= 0; i-- {
		if sess.Blocks[i].Kind == transcript.KindAssistant && !strings.HasSuffix(sess.Blocks[i].Text, "\n") {
			return i
		}
	}
	return -1
}

// liveLayout is how often a streaming answer may be laid out again. Shorter
// than a screenreader needs to read a line, so what arrives between two
// layouts is one update.
const liveLayout = 0 * time.Millisecond

// liveTurnRunning reports whether the agent is working on a turn right now.
func (a *app) liveTurnRunning() bool {
	if a.live == nil {
		return false
	}
	a.live.mu.Lock()
	defer a.live.mu.Unlock()
	return a.live.busy
}

// liveEnding reports whether the last update of this drain ended the turn: the
// end must be drawn at once, not throttled.
func (a *app) liveEnding() bool {
	if a.live == nil {
		return true
	}
	a.live.mu.Lock()
	defer a.live.mu.Unlock()
	return !a.live.busy
}

// answerStartRow is the line where the newest answer begins - the last answer
// block of the page, not the whole conversation.
func (a *app) answerStartRow() int {
	for i := len(a.ai.roots) - 1; i >= 0; i-- {
		n := a.ai.roots[i]
		if n.kind != nodeProse {
			continue
		}
		for j, r := range a.ai.rows {
			if r == n {
				return j
			}
		}
	}
	return -1
}

// cursorToEnd puts the reading cursor on the last line of the page: where the
// next words of the answer will land.
func (a *app) cursorToEnd() {
	if len(a.view.Lines) == 0 {
		return
	}
	a.view.CursorRow = len(a.view.Lines) - 1
	a.view.EnsureBounds()
}

// turnRunning says a turn is being worked on right now. Ctrl-C consults it
// before it ends the browser: a turn gets stopped, a quiet screen gets left.
func (a *app) turnRunning() bool {
	if a.live == nil {
		return false
	}
	a.live.mu.Lock()
	defer a.live.mu.Unlock()
	return a.live.busy && a.live.sid != ""
}

// shutdownAgents ends every live conversation when st is about to go: a running
// turn is asked to stop (session/cancel), and then the agent process is ended.
// Without that, the agent outlives the browser and keeps working for a reader
// who is no longer there (suntoad-ai-ende).
func (a *app) shutdownAgents() {
	if a.mcp != nil {
		a.mcp.Close()
		a.mcp = nil
	}
	type liveConn struct {
		cl   *acp.Client
		sid  string
		busy bool
	}
	var conns []liveConn
	seen := map[*acp.Client]bool{}
	for _, b := range a.bufs {
		if b.conv == nil || b.conv.live == nil {
			continue
		}
		l := b.conv.live
		l.mu.Lock()
		cl, sid, busy := l.cl, l.sid, l.busy
		l.mu.Unlock()
		if cl == nil || seen[cl] {
			continue
		}
		seen[cl] = true
		conns = append(conns, liveConn{cl: cl, sid: sid, busy: busy})
	}
	if len(conns) == 0 {
		return
	}
	asked := false
	for _, c := range conns {
		if c.busy && c.sid != "" {
			_ = c.cl.Cancel(c.sid)
			asked = true
		}
	}
	if asked {
		// The agent decides when it stops; give it a moment, then close.
		time.Sleep(400 * time.Millisecond)
	}
	for _, c := range conns {
		c.cl.Close()
	}
}

// liveCancel stops the running turn. The agent decides when it stops, so the
// promise is "asked", not "stopped": the stop reason comes back on the prompt.
func (a *app) liveCancel() {
	if a.live == nil {
		return
	}
	a.live.mu.Lock()
	cl, sid, busy := a.live.cl, a.live.sid, a.live.busy
	a.live.mu.Unlock()
	if cl == nil || sid == "" || !busy {
		a.msg = "no turn is running here"
		return
	}
	if err := cl.Cancel(sid); err != nil {
		a.msg = "cancel failed: " + err.Error()
		return
	}
	a.msg = "Abbruch angefragt ..."
}

// appendToBlock adds streamed text to the last block of that kind, or starts a
// new one when the kind changes.
// appendToBlock appends text to the last block when it is of the same kind, and
// otherwise starts a new one. It returns the index the text went into: the
// caller needs it, because "the last block" is wrong as soon as a thought or a
// tool call follows (Martin, 04.12.).
func appendToBlock(sess *transcript.Session, kind transcript.Kind, text string) (int, bool) {
	if text == "" {
		return -1, false
	}
	if n := len(sess.Blocks); n > 0 && sess.Blocks[n-1].Kind == kind && !isImageLine(sess.Blocks[n-1].Text) {
		sess.Blocks[n-1].Text += text
		return n - 1, true
	}
	sess.Blocks = append(sess.Blocks, transcript.Block{Kind: kind, Text: text, Time: time.Now()})
	return len(sess.Blocks) - 1, true
}

// showAgentImage turns a picture the agent sent into one line of the
// conversation: where it lies and how big it is. Bytes are stored in the
// profile's images folder; a file the agent points at is only named, never
// copied, because it is already there.
func (a *app) showAgentImage(sess *transcript.Session, img *acp.Image) {
	line := ""
	switch {
	case img.Data != "" && a.prof != nil:
		dir := filepath.Join(a.prof.Dir(), "images")
		if path, size, err := saveImage(dir, img.Data, img.MimeType); err != nil {
			line = "image: not saved (" + err.Error() + ")"
		} else {
			line = imageLine(path, size)
		}
	case img.Data != "":
		line = "image: data received, but no profile to store it"
	case img.URI != "":
		path := uriPath(img.URI)
		size := 0
		if st, err := os.Stat(path); err == nil {
			size = int(st.Size())
		}
		line = imageLine(path, size)
	}
	if line == "" {
		return
	}
	sess.Blocks = append(sess.Blocks, transcript.Block{Kind: transcript.KindAssistant, Text: line, Time: time.Now()})
}

// liveRedraw puts the conversation back on screen, e.g. after a permission
// question was answered.
func (a *app) liveRedraw() {
	if a.ai == nil {
		return
	}
	a.ai.roots = buildTree(a.ai.sess, a.ai.hideMeta)
	page := a.ai.build(a.pageWidth())
	a.setPage(page)
	if a.bufs != nil {
		a.putPage(page, a.liveName())
	}
	a.view.EnsureBounds()
}

// liveSend sends a message to the agent. It answers whether the message went
// out: on a busy agent or a connection that is not up yet, the caller keeps
// what it was going to send instead of losing it.
func (a *app) liveSend(text string) bool {
	if a.live == nil {
		return false
	}
	a.live.mu.Lock()
	cl, sid, busy := a.live.cl, a.live.sid, a.live.busy
	if cl != nil && sid != "" && !busy {
		a.live.busy = true
		a.live.asked = false
	}
	a.live.mu.Unlock()
	if cl == nil || sid == "" {
		a.msg = "the connection is not ready yet"
		return false
	}
	if busy {
		a.msg = "the agent is still working, wait for the end of the turn"
		return false
	}
	a.ai.sess.Blocks = append(a.ai.sess.Blocks,
		transcript.Block{Kind: transcript.KindUser, Text: text, Time: time.Now()})
	a.ai.roots = buildTree(a.ai.sess, a.ai.hideMeta)
	page := a.ai.build(a.pageWidth())
	a.setPage(page)
	if a.bufs != nil {
		a.putPage(page, a.liveName())
	}
	a.msg = "sent, the agent is working ..."
	// The answer will appear below: the cursor goes there and stays there
	// until the reader moves it himself.
	a.live.mu.Lock()
	a.live.follow = true
	a.live.mu.Unlock()
	a.cursorToEnd()

	go func() {
		stop, err := cl.Prompt(context.Background(), sid, text)
		a.live.mu.Lock()
		a.live.busy = false
		a.live.mu.Unlock()
		switch {
		case err != nil:
			a.liveFailed(fmt.Sprintf("Prompt: %v", err))
		case stop == "cancelled":
			// The agent stops where it stands; what streamed so far stays on
			// the page, because it is still what the agent said.
			a.liveNote("Zug abgebrochen (Strg-C). Was bis dahin kam, steht oben.")
			a.liveStatus("Zug abgebrochen")
		case stop != "end_turn":
			a.liveNote("turn ended: " + stop)
			a.liveStatus("fertig")
		default:
			a.liveStatus("fertig")
		}
	}()
	return true
}

// liveHarness reads --ai live:hermes; it answers "" for every other form.
func liveHarness(opt string) string {
	if !strings.HasPrefix(opt, "live") {
		return ""
	}
	rest := strings.TrimPrefix(opt, "live")
	rest = strings.TrimPrefix(rest, ":")
	if rest == "" {
		return "hermes"
	}
	return rest
}

// changesSomething says whether a tool call can alter the disk. hermes asks
// permission only for what its classifier finds dangerous, so a write can happen
// without a question; the conversation says so instead of pretending.
func changesSomething(title string) bool {
	t := strings.ToLower(title)
	for _, w := range []string{"write", "edit", "patch", "bash", "shell", "terminal", "execute", "rm ", "mv ", "cp "} {
		if strings.Contains(t, w) {
			return true
		}
	}
	return false
}

// acpCommand says which program to start for a target. The harness names the
// agent; an ssh destination runs it on another machine, because ACP is stdio and
// a pipe through ssh is the same thing as a pipe to a local child
// (suntoad-ai-live-ssh).
//
//	SUNTOAD_ACP_CMD      wins over everything (shell words, for traces)
//	hermes               hermes acp
//	claude               claude-agent-acp
//	hermes@linux         ssh linux hermes acp
//	claude@linux         ssh linux claude-agent-acp
func acpCommand(target string) ([]string, error) {
	if env := strings.Fields(os.Getenv("SUNTOAD_ACP_CMD")); len(env) > 0 {
		return env, nil
	}
	harness, dest := target, ""
	if i := strings.IndexByte(target, '@'); i > 0 {
		// hermes@localhost, or hermes@martin@localhost for another user: the
		// harness is the first word, everything after it is ssh's business.
		harness, dest = target[:i], target[i+1:]
	}
	var local []string
	switch harness {
	case "hermes", "":
		local = []string{"hermes", "acp"}
	case "claude":
		// The official adapter; the old name still exists as a shell.
		local = []string{"claude-agent-acp"}
	default:
		// Anything else is taken as a command name, so a new harness needs no
		// code here, only an ACP-speaking program.
		local = []string{harness, "acp"}
	}
	if dest == "" {
		return local, nil
	}
	// A login shell, because the agent often lives in ~/.local/bin, which a
	// non-interactive ssh does not have in PATH.
	remote := "bash -lc 'exec " + strings.Join(local, " ") + "'"
	// BatchMode: no password prompt. st has no terminal for it, and a hang
	// would look like a broken agent.
	return []string{"ssh", "-T", "-o", "BatchMode=yes", dest, remote}, nil
}

// mustACPCmd is acpCommand for a status line; the failure is shown anyway when
// the start happens.
func mustACPCmd(target string) []string {
	argv, err := acpCommand(target)
	if err != nil {
		return []string{target}
	}
	return argv
}

// continueSession continues the stored conversation on screen: same session id,
// same agent, the next message belongs to it (suntoad-ai-fortsetzen).
func (a *app) continueSession(cols int) {
	// A session chosen in the list counts too, even when it has no readable
	// text (suntoad-ai-waehler).
	if (a.ai == nil || a.ai.id == "") && a.pickSel != nil {
		e := *a.pickSel
		target := e.Harness
		if target == "" {
			target = "hermes"
		}
		if a.pick != nil {
			if dest := remotePart(a.pick.harness); dest != "" {
				target += "@" + dest
			}
		}
		a.pick, a.pickSel = nil, nil
		a.startLive(target, e.ID, cols)
		return
	}
	if a.ai == nil || a.ai.id == "" {
		a.msg = "this view is not a stored session"
		return
	}
	if a.live != nil {
		a.msg = "a conversation is already running here"
		return
	}
	target := a.ai.harness
	if target == "" {
		target = "claude"
	}
	if a.ai.dest != "" {
		target += "@" + a.ai.dest
	}
	a.startLive(target, a.ai.id, cols)
}

// refusedToolsNotes is what the reader hears when the agent refuses the tool
// list of a session that did not start here: what happened, why, and the way
// out, one short line each. It says "the tools st brings" rather than naming
// the browser tools, because the same list will carry whatever suntoad adds
// later (Martin, 08.12.).
func refusedToolsNotes(harness string) []string {
	return []string{
		"session continued without the tools st brings: this session did not start in st",
		"an editor hands its tools only to a session it opened itself, so they cannot be attached here",
		fmt.Sprintf("start a new conversation (:live %s) to have them; this one keeps its history", harness),
	}
}

// resume attaches to a stored session with whichever method the harness speaks.
// hermes has resume (and answers with the live id), Claude has load.
func (a *app) resume(ctx context.Context, cl *acp.Client, harness, sid, cwd string) ([]string, error) {
	servers := a.startMCP()
	if strings.HasPrefix(harness, "hermes") {
		live, err := cl.Resume(ctx, sid, cwd, servers)
		var notes []string
		if err != nil && len(servers) > 0 && acp.InvalidParams(err) {
			// hermes takes an editor MCP policy only for a session it opened from
			// ACP itself; a session created by the CLI is refused as invalid
			// parameters ("an editor policy is only accepted from an ACP launch,
			// not cli"). Without the list the session keeps the servers it had, so
			// the conversation goes on - only without st's own tools
			// (Martin, 07.12.).
			live, err = cl.Resume(ctx, sid, cwd, nil)
			if err == nil {
				notes = refusedToolsNotes(harness)
			}
		}
		if err != nil {
			return nil, err
		}
		a.live.mu.Lock()
		a.live.sid = live
		a.live.mu.Unlock()
		return notes, nil
	}
	return nil, cl.Load(ctx, sid, cwd, servers)
}

// liveName is what the buffer is called: the target as it was given.
func (a *app) liveName() string {
	if a.live == nil || a.live.target == "" {
		return "live"
	}
	return a.live.target + ", live"
}

// isRemote says whether the target runs the agent over ssh.
func isRemote(target string) bool { return strings.IndexByte(target, '@') > 0 }

// remoteHome asks the other side where its home is, so session/new gets a path
// that exists there. The local path would only produce "permission denied".
func remoteHome(target string) string {
	dest := target[strings.IndexByte(target, '@')+1:]
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ssh", "-T", "-o", "BatchMode=yes", dest, "printf %s \"$HOME\"").Output()
	if err != nil {
		return "/tmp"
	}
	if h := strings.TrimSpace(string(out)); h != "" {
		return h
	}
	return "/tmp"
}
