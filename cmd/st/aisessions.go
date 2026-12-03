package main

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"suntoad/internal/browser"
	"suntoad/internal/sessions"
	"suntoad/internal/transcript"
)

// picker is the session list: one line per stored conversation, Enter opens
// one. It is a page the browser builds, so search, filter view and the jump
// keys work without new code (suntoad-ai-waehler).
type picker struct {
	harness string
	entries []sessions.Entry
	// all says the list shows every directory, not only the current one.
	all bool
	// cwd is the directory the list was built for: a rebuild must keep it, or
	// every redraw would fall back to the local directory and lose the filter.
	cwd string
	// running holds the sessions that a buffer of this st is attached to, so
	// the list can say so instead of offering them as another conversation.
	running map[string]bool
	// rows maps a display line to an entry; -1 for the header lines.
	rows []int
}

// aiPicker shows the sessions of one harness for the current directory.
func (a *app) aiPicker(harness, dest string, cols int, all bool) {
	var src sessions.Source
	var err error
	if dest == "" {
		src, err = sessions.New(harness)
	} else {
		src, err = sessions.NewRemote(harness, dest)
	}
	if err != nil {
		a.msg = err.Error()
		return
	}
	name := src.Name()
	if dest != "" {
		name += "@" + dest
	}
	cwd, _ := os.Getwd()
	// SUNTOAD_ACP_CWD says which directory's sessions are meant; it matters for
	// a remote target as much as for a local one (suntoad-ai-waehler).
	if dir := os.Getenv("SUNTOAD_ACP_CWD"); dir != "" {
		cwd = dir
	} else if dest != "" {
		// The sessions live in the other machine's home, not in our path.
		cwd = remoteHome("_@" + dest)
	}
	entries, err := src.List(cwd, all)
	if err != nil {
		a.msg = err.Error()
		return
	}
	fallback := false
	if len(entries) == 0 && !all && dest != "" {
		// On the other machine the project directory rarely matches our path;
		// better to show what is there than to claim there is nothing.
		if more, err := src.List(cwd, true); err == nil && len(more) > 0 {
			entries, all, fallback = more, true, true
		}
	}
	if len(entries) == 0 {
		where := cwd
		if all {
			where = "überall"
		}
		a.msg = fmt.Sprintf("%s: keine Sitzungen in %s - a zeigt alle Verzeichnisse", name, where)
		return
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].Last.After(entries[j].Last) })

	a.pick = &picker{harness: name, entries: entries, all: all, running: a.runningIDs(), cwd: cwd}
	page := a.pick.build(cols, cwd, all)
	a.setPage(page)
	if a.bufs != nil {
		a.putPage(page, "Sitzungen "+name)
	}
	if fallback {
		a.msg = fmt.Sprintf("%s: keine Sitzungen in %s - zeige alle Verzeichnisse", name, cwd)
	}
	a.view.CursorRow = 0
	for i, e := range a.pick.rows {
		if e >= 0 {
			a.view.CursorRow = i
			break
		}
	}
	a.msg = fmt.Sprintf("%d Sitzungen von %s, Enter öffnet die Zeile", len(entries), src.Name())
}

// build draws the list. Each line says when, then the last thing that was said
// - the end of a session identifies it better than its beginning.
func (p *picker) build(cols int, cwd string, all bool) *browser.Page {
	now := time.Now()
	lines := make([]browser.Line, 0, len(p.entries)+6)
	rows := make([]int, 0, len(p.entries)+6)
	add := func(text string, heading, entry int) {
		for _, w := range wrap(text, cols) {
			lines = append(lines, browser.Line{Text: w, Heading: heading, Field: -1})
			rows = append(rows, entry)
		}
	}
	title := "Sitzungen " + p.harness
	add(title, 1, -1)
	add("", 0, -1)
	where := cwd
	if all {
		where = "alle Verzeichnisse"
	}
	add(fmt.Sprintf("%s | a zeigt alle, / sucht, Enter öffnet", where), 0, -1)
	add("offen heißt: kein Ende vermerkt; die Zeit daneben sagt, wie lange dort niemand geschrieben hat", 0, -1)
	add("", 0, -1)
	for i, e := range p.entries {
		label := e.Last.Format("02.01. 15:04")
		if e.Last.IsZero() {
			label = "unbekannt"
		} else {
			label += ", " + idleText(e.Last, now)
		}
		// "offen" heisst: das Harness hat kein Ende vermerkt. Zusammen mit der
		// Idle-Zeit sieht man, ob dort noch jemand arbeiten koennte.
		if e.Open {
			label += ", offen"
		}
		text := e.LastText
		if text == "" {
			if e.Title != "" {
				text = e.Title
			} else {
				text = "(keine Aussage gefunden)"
			}
		}
		text = cleanLine(text)
		line := fmt.Sprintf("%s  %s", label, clipText(text, 110))
		if e.ID != "" && p.running[e.ID] {
			line += " - läuft hier"
		}
		if all && e.Cwd != "" {
			line = fmt.Sprintf("%s  [%s]  %s", label, shortCwd(e.Cwd), clipText(text, 90))
			if e.ID != "" && p.running[e.ID] {
				line += " - läuft hier"
			}
		}
		add(line, 3, i)
	}
	p.rows = rows
	return browser.BuiltPage(title, lines)
}

// cleanLine makes a stored answer readable on one line: Markdown markers are
// marks for a renderer, not something to hear.
func cleanLine(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "**", "")
	s = strings.TrimLeft(s, "#> ")
	for strings.Contains(s, "  ") {
		s = strings.ReplaceAll(s, "  ", " ")
	}
	return strings.TrimSpace(s)
}

// shortCwd keeps the last two parts of a path; the rest is the machine talking.
func shortCwd(p string) string {
	parts := strings.Split(strings.Trim(p, "/"), "/")
	if len(parts) <= 2 {
		return p
	}
	return strings.Join(parts[len(parts)-2:], "/")
}

// pickAt is the entry on a display line, or -1.
func (p *picker) pickAt(row int) int {
	if p == nil || row < 0 || row >= len(p.rows) {
		return -1
	}
	return p.rows[row]
}

// aiOpenPicked opens the session under the cursor. It reports whether it
// handled Enter, so a page without a picker keeps its usual behaviour.
func (a *app) aiOpenPicked(cols int) bool {
	if a.pick == nil || a.page == nil {
		return false
	}
	i := a.pick.pickAt(a.view.CursorRow)
	if i < 0 || i >= len(a.pick.entries) {
		return false
	}
	e := a.pick.entries[i]
	if e.Path == "" && (e.Harness == "hermes" || e.Harness == "lait") {
		// hermes keeps its conversation in a database; the reader turns the rows
		// into the same blocks a Claude file gives (suntoad-ai-hermes).
		var sess *transcript.Session
		var err error
		if e.Harness == "lait" {
			sess, err = transcript.ParseLait(sessions.LaitDB(), e.ID)
		} else {
			sess, err = transcript.ParseHermes(sessions.HermesDB(), e.ID)
		}
		if err != nil {
			sel := e
			a.pickSel = &sel
			a.msg = fmt.Sprintf("%s, %s: %v", e.Harness, shortID(e.ID), err)
			return true
		}
		a.pick = nil
		if a.ai != nil {
			a.ai.id, a.ai.harness = e.ID, e.Harness
		}
		// A loaded session is meant to be continued: the agent is attached
		// right away, so ':' is the message from the first keystroke on
		// (Martin, 03.12.). hermes and lait resume in their own database, so
		// attaching costs nothing.
		a.msg = fmt.Sprintf("Sitzung: %d Blöcke", len(sess.Blocks))
		a.startLive(e.Harness, e.ID, cols)
		return true
	}
	if e.Path == "" {
		// A database session has no file to read, but its id is enough to
		// continue it: :fortsetzen writes into it.
		sel := e
		a.pickSel = &sel
		a.msg = fmt.Sprintf("%s, %s: :fortsetzen schreibt in diese Sitzung", e.Harness, shortID(e.ID))
		return true
	}
	dest := remotePart(a.pick.harness)
	a.pick = nil
	var page *browser.Page
	if dest != "" {
		// The path is the other machine's; ours cannot read it.
		if raw, err := sessions.RemoteRead(dest, e.Path, 4<<20); err == nil {
			page = a.aiPageFromTranscript(raw, cols)
		}
	} else {
		page = a.aiPageIfTranscript(e.Path, cols)
	}
	if page != nil && a.ai != nil {
		a.ai.id, a.ai.harness, a.ai.dest = e.ID, e.Harness, dest
	}
	if page != nil {
		a.setPage(page)
		if a.bufs != nil {
			a.putPage(page, bufferName(page))
		}
		a.msg = fmt.Sprintf("Sitzung: %d Blöcke, Enter oder za klappt", len(a.ai.sess.Blocks))
		return true
	}
	a.msg = "diese Sitzung ließ sich nicht lesen"
	return true
}

// remotePart is the ssh destination of the picker's name, or "" for a local one.
func remotePart(name string) string {
	if i := strings.IndexByte(name, '@'); i > 0 {
		return name[i+1:]
	}
	return ""
}

// liveSessionID is the id of the conversation running here, or "".
func (a *app) liveSessionID() string {
	if a.live == nil {
		return ""
	}
	a.live.mu.Lock()
	defer a.live.mu.Unlock()
	return a.live.sid
}

// runningIDs is every session that a buffer of this st is attached to, not just
// the one in front: with several conversations at once the list must mark them
// all (suntoad-multi).
func (a *app) runningIDs() map[string]bool {
	ids := map[string]bool{}
	for _, b := range a.bufs {
		if b == nil || b.conv == nil || b.conv.live == nil {
			continue
		}
		b.conv.live.mu.Lock()
		if b.conv.live.sid != "" {
			ids[b.conv.live.sid] = true
		}
		b.conv.live.mu.Unlock()
	}
	return ids
}

// sessionsOfLive opens the picker for the harness that is running here, so the
// list can show it as running (":sitzungen" in a live conversation).
func (a *app) sessionsOfLive(cols int) {
	if a.live == nil {
		a.msg = "hier läuft kein Gespräch - :sitzungen geht aus einer Live-Sitzung"
		return
	}
	target := strings.TrimSuffix(a.liveName(), ", live")
	harness, dest := target, ""
	if i := strings.IndexByte(target, '@'); i > 0 {
		harness, dest = target[:i], target[i+1:]
	}
	a.aiPicker(harness, dest, cols, false)
}

// idleText says how long ago the session last spoke. It is the only hint about
// whether somebody is working in it: a harness tells nobody (measured
// 2026-12-03: a second process reports "saved" while the first runs a tool).
func idleText(last, now time.Time) string {
	if last.IsZero() {
		return ""
	}
	d := now.Sub(last)
	switch {
	case d < 0:
		return "gerade"
	case d < time.Minute:
		return "gerade eben"
	case d < time.Hour:
		return fmt.Sprintf("vor %d Min.", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("vor %d Std.", int(d.Hours()))
	case d < 48*time.Hour:
		return "gestern"
	}
	return fmt.Sprintf("vor %d Tagen", int(d.Hours()/24))
}
