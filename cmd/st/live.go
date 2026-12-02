package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gdamore/tcell/v2"

	"suntoad/internal/acp"
	"suntoad/internal/perm"
	"suntoad/internal/transcript"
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
	// asked is set when the agent asked for permission in this turn. A tool
	// call that writes without it is reported as such: hermes only asks for
	// what its own classifier finds dangerous, so silence is not consent
	// (suntoad-4gz).
	asked bool
}

// startLive opens an agent over ACP and shows it as a conversation page.
func (a *app) startLive(harness string, cols int) {
	if harness != "hermes" {
		a.msg = fmt.Sprintf("%s spricht (noch) kein ACP; live geht mit hermes", harness)
		return
	}
	cwd, _ := os.Getwd()
	sess := &transcript.Session{Title: "hermes, live", Cwd: cwd, Start: time.Now()}
	sess.Blocks = append(sess.Blocks, transcript.Block{
		Kind: transcript.KindAssistant,
		Text: "Verbinde mit hermes über ACP ...",
		Time: time.Now(),
	})
	a.live = &liveState{answer: make(chan string, 1)}
	a.ai = &aiView{sess: sess, roots: buildTree(sess)}
	a.pick = nil
	page := a.ai.build(cols)
	a.setPage(page)
	if a.bufs != nil {
		a.bufs[a.cur] = &buffer{page: page, name: "hermes, live"}
	}
	a.msg = "starte hermes acp ..."

	h := acp.Handler{
		Update: func(u acp.Update) {
			a.live.mu.Lock()
			a.live.q = append(a.live.q, u)
			a.live.mu.Unlock()
			a.postLive()
		},
		Permission: func(p acp.Permission) string {
			key := perm.Key("hermes", p.Tool, p.Target)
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
			a.live.mu.Lock()
			a.live.perm = &p
			a.live.asked = true
			a.live.mu.Unlock()
			a.postLive()
			// The dialog waits for the visitor; a timeout and a closed browser
			// both mean no. Silence must never be taken for permission.
			select {
			case ans := <-a.live.answer:
				if ans == "" {
					return "reject_once"
				}
				return ans
			case <-time.After(10 * time.Minute):
				return "reject_once"
			case <-a.live.cl.Closed():
				return "reject_once"
			}
		},
	}
	go func() {
		ctx := context.Background()
		cl, err := acp.Start(ctx, h, "hermes", "acp")
		if err != nil {
			a.liveFailed(fmt.Sprintf("hermes acp startet nicht: %v", err))
			return
		}
		a.live.mu.Lock()
		a.live.cl = cl
		a.live.mu.Unlock()
		if err := cl.Initialize(ctx); err != nil {
			a.liveFailed(fmt.Sprintf("ACP initialize: %v", err))
			return
		}
		sid, err := cl.NewSession(ctx, cwd)
		if err != nil {
			a.liveFailed(fmt.Sprintf("ACP session/new: %v", err))
			return
		}
		a.live.mu.Lock()
		a.live.sid = sid
		a.live.mu.Unlock()
		a.liveNote("bereit. : schreibt eine Nachricht, Ctrl+D sendet")
	}()
}

// postLive wakes the key loop.
func (a *app) postLive() {
	if a.scr == nil {
		return
	}
	a.scr.PostEvent(&eventLive{EventTime: tcell.EventTime{}})
}

// liveNote writes a line into the conversation as a note from the program.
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
	a.live.mu.Unlock()
	// A pending question takes the screen: nothing else matters until it is
	// answered, and the conversation comes back afterwards.
	if ask != nil {
		a.permDlg = newPermDialog(*ask)
		page := a.permDlg.build(a.pageWidth())
		a.setPage(page)
		if a.bufs != nil {
			a.bufs[a.cur] = &buffer{page: page, name: "Freigabe"}
		}
		a.view.CursorRow = firstChoiceRow(a.permDlg)
		a.msg = "Freigabe: Enter entscheidet, Esc lehnt ab"
		return
	}
	if len(q) == 0 {
		return
	}

	sess := a.ai.sess
	// Was the cursor at the end of the conversation? Then it should follow the
	// newest block instead of staying behind (Martins rule: the cursor stays at
	// the start of the new answer).
	follow := a.view.CursorRow >= len(a.view.Lines)-3

	for _, u := range q {
		switch u.Kind {
		case "agent_message_chunk":
			appendToBlock(sess, transcript.KindAssistant, u.Text)
		case "agent_thought_chunk":
			appendToBlock(sess, transcript.KindThinking, u.Text)
		case "tool_call":
			a.live.mu.Lock()
			asked := a.live.asked
			a.live.mu.Unlock()
			text := u.Status
			if !asked && changesSomething(u.Title) {
				text = "ohne Freigabe ausgeführt? hermes fragt nur, was es für gefährlich hält: " + text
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
	keep := a.ai.nodeAt(a.view.CursorRow)
	a.ai.roots = buildTree(sess)
	page := a.ai.build(a.pageWidth())
	a.setPage(page)
	if a.bufs != nil {
		a.bufs[a.cur] = &buffer{page: page, name: "hermes, live"}
	}
	if follow {
		// To the start of the newest block.
		for i := len(a.ai.rows) - 1; i >= 0; i-- {
			if a.ai.rows[i] != nil {
				a.view.CursorRow = i
				break
			}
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
		a.msg = "hier läuft kein Zug"
		return
	}
	if err := cl.Cancel(sid); err != nil {
		a.msg = "Abbrechen ging nicht: " + err.Error()
		return
	}
	a.msg = "Abbruch angefragt ..."
}

// appendToBlock adds streamed text to the last block of that kind, or starts a
// new one when the kind changes.
func appendToBlock(sess *transcript.Session, kind transcript.Kind, text string) {
	if text == "" {
		return
	}
	if n := len(sess.Blocks); n > 0 && sess.Blocks[n-1].Kind == kind {
		sess.Blocks[n-1].Text += text
		return
	}
	sess.Blocks = append(sess.Blocks, transcript.Block{Kind: kind, Text: text, Time: time.Now()})
}

// liveRedraw puts the conversation back on screen, e.g. after a permission
// question was answered.
func (a *app) liveRedraw() {
	if a.ai == nil {
		return
	}
	a.ai.roots = buildTree(a.ai.sess)
	page := a.ai.build(a.pageWidth())
	a.setPage(page)
	if a.bufs != nil {
		a.bufs[a.cur] = &buffer{page: page, name: "hermes, live"}
	}
	a.view.EnsureBounds()
}

// liveSend sends a message to the agent.
func (a *app) liveSend(text string) {
	if a.live == nil {
		return
	}
	a.live.mu.Lock()
	cl, sid, busy := a.live.cl, a.live.sid, a.live.busy
	if cl != nil && sid != "" && !busy {
		a.live.busy = true
		a.live.asked = false
	}
	a.live.mu.Unlock()
	if cl == nil || sid == "" {
		a.msg = "die Verbindung ist noch nicht bereit"
		return
	}
	if busy {
		a.msg = "der Agent arbeitet noch, warte auf das Ende des Zuges"
		return
	}
	a.ai.sess.Blocks = append(a.ai.sess.Blocks,
		transcript.Block{Kind: transcript.KindUser, Text: text, Time: time.Now()})
	a.ai.roots = buildTree(a.ai.sess)
	page := a.ai.build(a.pageWidth())
	a.setPage(page)
	if a.bufs != nil {
		a.bufs[a.cur] = &buffer{page: page, name: "hermes, live"}
	}
	a.msg = "gesendet, der Agent arbeitet ..."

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
			a.liveNote("Zug abgebrochen (Esc). Was bis dahin kam, steht oben.")
			a.liveStatus("abgebrochen, : schreibt die nächste Nachricht")
		case stop != "end_turn":
			a.liveNote("Zug beendet: " + stop)
			a.liveStatus("bereit, : schreibt die nächste Nachricht")
		default:
			a.liveStatus("bereit, : schreibt die nächste Nachricht")
		}
	}()
}

// liveHarness reads -ai live:hermes; it answers "" for every other form.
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
