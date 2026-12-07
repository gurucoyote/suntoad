package main

// A shell buffer: a command line inside st. It runs an external program and
// shows its output as the page of the buffer, read with the browser's own keys.
// Nothing is integrated: the shell is /bin/sh, the programs are the ones on the
// machine (suntoad-shell).

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/gurucoyote/suntoad/fetch"
	"github.com/gurucoyote/suntoad/internal/browser"
	"github.com/gurucoyote/suntoad/internal/ui/prompt"
)

// shellRenderer runs one command line and turns stdout and stderr into lines.
type shellRenderer struct{ engine *fetch.Session }

func (r *shellRenderer) Name() string  { return "shell" }
func (r *shellRenderer) Label() string { return "shell" }

func (r *shellRenderer) Load(ctx context.Context, target, dir string, cols int, log func(string)) (*browser.Page, error) {
	cmdline := strings.TrimSpace(target)
	if cmdline == "" {
		return nil, fmt.Errorf("kein Befehl")
	}
	if log != nil {
		log("sh: " + cmdline)
	}
	cmd := exec.CommandContext(ctx, "/bin/sh", "-lc", cmdline)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = append(os.Environ(), "PAGER=cat", "GIT_PAGER=cat", "TERM=dumb")
	out, err := cmd.CombinedOutput()
	text := string(out)
	if err != nil && strings.TrimSpace(text) == "" {
		text = err.Error()
	}
	if strings.TrimSpace(text) == "" {
		text = "(keine Ausgabe)"
	}
	if r.engine == nil {
		// A shell buffer needs an engine to lay the text out; it is the same
		// session a browser buffer uses when the run has one.
		r.engine = fetch.New()
	}
	return browser.TextPage(ctx, r.engine, text, "shell:"+cmdline, "sh: "+cmdline, cols)
}

// shellRawKey hands a key press to the program that owns the shell line: while
// vim or less runs, the keys belong to it, not to the browser. Ctrl-\\ is the
// way back to a line of our own, because a lone Esc is a key the program needs
// (suntoad-z3s).
func (a *app) shellRawKey(ev *tcell.EventKey) bool {
	if len(a.bufs) == 0 || a.cur >= len(a.bufs) {
		return false
	}
	b := a.bufs[a.cur]
	if b.way != "shell" || b.term == nil || b.liveCmd == "" || !b.term.Running() || b.susp {
		return false
	}
	if ev.Key() == tcell.KeyCtrlZ {
		a.suspendShell(b)
		return true
	}
	if ev.Key() == tcell.KeyCtrlBackslash {
		a.msg = "Ctrl-\\ belongs to st: a line with :... counts for st, :!q for the program"
		a.commandPrompt()
		return true
	}
	if data := rawKey(ev); len(data) > 0 {
		b.term.Keys(data)
		time.Sleep(80 * time.Millisecond)
	}
	a.refreshShell(b)
	return true
}

// suspendShell stops the program and gives the transcript back: the block stays
// in place, so the reader can go on reading and come back with :fg (suntoad-z3s).
func (a *app) suspendShell(b *buffer) {
	if b.term != nil && !b.term.JobControl() {
		// Without "set -m" the program has no process group of its own, so
		// stopping it would stop the shell too. Say it instead of breaking it.
		a.msg = noJobControlMsg
		return
	}
	// The terminal itself stops the foreground job; the shell takes the line
	// back and says which job it is ("[1]+ Stopped ...").
	// susp first: the watcher must not read the stopped program as an ended one.
	b.susp = true
	b.term.Keys([]byte{0x1a})
	time.Sleep(400 * time.Millisecond)
	a.shellLive.Store(false)
	snap := b.term.Screen()
	b.liveText = ""
	lines := append([]browser.Line{}, b.shell...)
	lines = append(lines,
		browser.Line{Text: "$ " + b.liveCmd, Heading: 1},
		browser.Line{Text: "(angehalten - :fg holt es zurück, Strg-Z hält wieder an)"})
	page := browser.BuiltPage("shell", lines)
	b.page = page
	if a.view != nil {
		a.setPage(page)
		// The note that says what happened belongs on the screen, not below it.
		a.view.CursorRow = len(lines) - 1
		a.view.TopRow = len(lines) - 3
		if a.view.TopRow < 0 {
			a.view.TopRow = 0
		}
		a.view.EnsureBounds()
	}
	_ = snap
	a.msg = "angehalten: " + b.liveCmd + " - :fg holt es zurück"
}

// shellJobs shows what is stopped in this shell.
func (a *app) shellJobs(ctx context.Context) {
	b := a.bufs[a.cur]
	if b.term == nil {
		a.msg = "no shell in this buffer"
		return
	}
	if !b.term.JobControl() {
		a.appendShell(browser.Line{Text: "$ jobs", Heading: 1},
			browser.Line{Text: "(" + noJobControlMsg + ")"})
		a.msg = noJobControlMsg
		return
	}
	a.appendShell(browser.Line{Text: "$ jobs", Heading: 1})
	res, err := b.term.Run(ctx, "jobs")
	if err != nil {
		a.appendShell(browser.Line{Text: err.Error()})
		return
	}
	a.appendShell2(shellLines(res.Output)...)
	a.msg = "jobs: " + lineOf(res.Output)
}

// appendShell2 adds lines to the transcript under the last heading.
func (a *app) appendShell2(lines ...browser.Line) {
	b := a.bufs[a.cur]
	b.shell = append(b.shell, lines...)
	page := browser.BuiltPage("shell", b.shell)
	b.page = page
	if a.view == nil {
		return
	}
	a.setPage(page)
	a.view.CursorRow = len(b.shell) - 1
	a.view.TopRow = len(b.shell) - 3
	if a.view.TopRow < 0 {
		a.view.TopRow = 0
	}
	a.view.EnsureBounds()
}

// lineOf says the first line of an answer, for the status bar.
func lineOf(s string) string {
	for _, l := range strings.Split(s, "\n") {
		if strings.TrimSpace(l) != "" {
			return strings.TrimSpace(l)
		}
	}
	return "nichts"
}

// resumeShell brings a stopped program forward again.
func (a *app) resumeShell(ctx context.Context, b *buffer, job int) {
	if b.term == nil || b.liveCmd == "" {
		a.msg = "no program to resume"
		return
	}
	if !b.term.JobControl() {
		a.msg = noJobControlMsg
		return
	}
	line := "fg"
	if job > 0 {
		line = "fg %" + strconv.Itoa(job)
	}
	b.susp = false
	a.msg = "weiter: " + b.liveCmd
	// fg runs the program again in the foreground, so it goes through the same
	// way as any command that keeps running.
	a.shellRun(ctx, line)
}

// rawKey turns a key press into the bytes a terminal would send.
func rawKey(ev *tcell.EventKey) []byte {
	k := ev.Key()
	switch k {
	case tcell.KeyRune:
		return []byte(string(ev.Rune()))
	case tcell.KeyEnter:
		return []byte("\r")
	case tcell.KeyEsc:
		return []byte("\x1b")
	case tcell.KeyTab:
		return []byte("\t")
	case tcell.KeyBacktab:
		return []byte("\x1b[Z")
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		return []byte("\x7f")
	case tcell.KeyUp:
		return []byte("\x1b[A")
	case tcell.KeyDown:
		return []byte("\x1b[B")
	case tcell.KeyRight:
		return []byte("\x1b[C")
	case tcell.KeyLeft:
		return []byte("\x1b[D")
	case tcell.KeyHome:
		return []byte("\x1b[H")
	case tcell.KeyEnd:
		return []byte("\x1b[F")
	case tcell.KeyPgUp:
		return []byte("\x1b[5~")
	case tcell.KeyPgDn:
		return []byte("\x1b[6~")
	case tcell.KeyInsert:
		return []byte("\x1b[2~")
	case tcell.KeyDelete:
		return []byte("\x1b[3~")
	}
	if k >= tcell.KeyCtrlA && k <= tcell.KeyCtrlZ {
		return []byte{byte(k - tcell.KeyCtrlA + 1)}
	}
	return nil
}

// refreshShell redraws the screen of the running program for this buffer.
func (a *app) refreshShell(b *buffer) {
	if b == nil || b.term == nil || b.liveCmd == "" {
		return
	}
	snap := b.term.Screen()
	if snap != b.liveText {
		b.liveText = snap
		a.showShellLive(b, b.liveCmd, snap)
	}
}

// eventShell wakes the key loop while a program owns the line.
type eventShell struct{ tcell.EventTime }

// startShellWatch keeps asking for a redraw while a program runs, so its screen
// is what the reader sees, not a picture from three keystrokes ago.
func (a *app) startShellWatch() {
	if a.scr == nil || !a.shellLive.CompareAndSwap(false, true) {
		return
	}
	go func() {
		for a.shellLive.Load() {
			time.Sleep(200 * time.Millisecond)
			if a.scr != nil {
				a.scr.PostEvent(&eventShell{EventTime: tcell.EventTime{}})
			}
		}
	}()
}

// shellRefresh redraws the running program's screen; when the program has ended
// it closes the block and stops watching.
func (a *app) shellRefresh() {
	if len(a.bufs) == 0 {
		a.shellLive.Store(false)
		return
	}
	b := a.bufs[a.cur]
	if b.way != "shell" || b.term == nil || b.liveCmd == "" {
		a.shellLive.Store(false)
		return
	}
	if b.susp {
		// Stopped on purpose: not ended, and not to be closed.
		a.shellLive.Store(false)
		return
	}
	if b.term.Running() {
		a.refreshShell(b)
		return
	}
	snap := b.term.Screen()
	a.shellLive.Store(false)
	cmd := b.liveCmd
	b.liveCmd, b.liveText = "", ""
	a.appendShell(browser.Line{Text: "$ " + cmd, Heading: 1},
		append(shellLines(snap), browser.Line{Text: "(beendet)"})...)
	a.msg = "the program has ended"
}

// showShellLive shows the transcript and, below it, the screen of the program
// that owns the line.
func (a *app) showShellLive(b *buffer, cmd, screen string) {
	lines := make([]browser.Line, 0, len(b.shell)+16)
	lines = append(lines, b.shell...)
	lines = append(lines, browser.Line{Text: "$ " + cmd, Heading: 1})
	lines = append(lines, shellLines(screen)...)
	page := browser.BuiltPage("shell", lines)
	b.page = page
	if a.view == nil {
		return
	}
	a.setPage(page)
	a.view.CursorRow = len(lines) - len(shellLines(screen))
	a.view.TopRow = a.view.CursorRow
	a.view.EnsureBounds()
}

// shellRows is how many rows a full-screen program may draw: the screen minus
// the status and the message line.
func (a *app) shellRows() int {
	if a.view == nil {
		return 24
	}
	w, h := a.scr.Size()
	_ = w
	if h > 4 {
		return h - 2
	}
	return 24
}

// shellLines turns command output into page lines.
func shellLines(out string) []browser.Line {
	out = strings.TrimRight(out, "\n")
	if strings.TrimSpace(out) == "" {
		return []browser.Line{{Text: "(keine Ausgabe)"}}
	}
	rows := strings.Split(out, "\n")
	lines := make([]browser.Line, 0, len(rows))
	for _, r := range rows {
		lines = append(lines, browser.Line{Text: r})
	}
	return lines
}

// shellScrollback is how much of a shell buffer stays; older commands fall off
// so a long session does not grow without end.
const shellScrollback = 4000

// appendShell adds a command line and its output to the shell buffer in front,
// lays the whole transcript out again and puts the cursor on the new command
// line: that line is the navigation point of the run (suntoad-shell).
func (a *app) appendShell(head browser.Line, body ...browser.Line) {
	if len(a.bufs) == 0 || a.cur >= len(a.bufs) {
		return
	}
	b := a.bufs[a.cur]
	b.shell = append(b.shell, head)
	b.shell = append(b.shell, body...)
	if len(b.shell) > shellScrollback {
		b.shell = b.shell[len(b.shell)-shellScrollback:]
	}
	page := browser.BuiltPage("shell", b.shell)
	b.page, b.name, b.row, b.top = page, "shell", 0, 0
	if a.view == nil {
		return
	}
	a.setPage(page)
	// The new command line is the last heading: put the cursor there and roll
	// the screen until it shows.
	last := 0
	for i := len(b.shell) - 1; i >= 0; i-- {
		if b.shell[i].Heading > 0 {
			last = i
			break
		}
	}
	a.view.CursorRow = last
	a.view.TopRow = last
	a.view.EnsureBounds()
}

// showPage puts a page in front and starts at its first line.
func (a *app) showPage(page *browser.Page) {
	if a.view == nil {
		return
	}
	a.setPage(page)
	a.view.CursorRow, a.view.TopRow = 0, 0
}

// shellFolder is the folder a shell buffer works in; empty means the run's.
func (a *app) shellFolder() string {
	if len(a.bufs) > 0 && a.cur < len(a.bufs) && a.bufs[a.cur] != nil && a.bufs[a.cur].dir != "" {
		return a.bufs[a.cur].dir
	}
	dir, err := os.Getwd()
	if err != nil {
		return "/"
	}
	return dir
}

// noJobControlMsg is what st says when the shell behind the buffer cannot do
// job control: the truth is better than a Ctrl-Z that stops the shell as well.
const noJobControlMsg = "diese Shell kann keine Jobs (kein \"set -m\"): fg, bg und Strg-Z entfallen"

// shellWelcome is what an empty shell buffer says.
func shellWelcome(dir string) *browser.Page {
	var lines []browser.Line
	for _, text := range []string{
		"shell in " + dir,
		"",
		":!ls  ein Befehl an die Shell, wie in vim; :r wiederholt ihn",
		":r    denselben Befehl noch einmal",
		"cd X  den Ordner wechseln (auch: cd .., cd ~)",
		"Strg-Z  das Programm anhalten und den history zurueckholen, :fg holt es wieder",
		":sh   einen weiteren Shell-Puffer öffnen",
		"",
		"Alles läuft als externes Programm; st zeigt nur die Ausgabe.",
	} {
		lines = append(lines, browser.Line{Text: text})
	}
	return browser.BuiltPage("shell", lines)
}

// shellBuffer opens a shell buffer in dir, optionally running cmd at once.
func (a *app) shellBuffer(ctx context.Context, cmd, dir string) error {
	if dir == "" {
		dir = a.shellFolder()
	}
	page := shellWelcome(dir)
	a.saveBuffer()
	buf := &buffer{page: page, name: "shell", way: "shell", dir: dir}
	buf.shell = page.Lines
	a.bufs = append(a.bufs, buf)
	a.cur = len(a.bufs) - 1
	a.ai, a.live = nil, nil
	a.hist, a.fwd = nil, nil
	a.setPage(page)
	if strings.TrimSpace(cmd) != "" {
		a.shellRun(ctx, cmd)
	}
	a.msg = "shell buffer - i types a command"
	return nil
}

// loadIn reads target with a given way and folder, before the buffer exists.
func (a *app) loadIn(ctx context.Context, way, target, dir string, cols int) (*browser.Page, error) {
	r := a.rendererFor(way)
	if r == nil {
		return nil, fmt.Errorf("keine Leseweise eingerichtet")
	}
	return r.Load(ctx, target, dir, cols, a.progress)
}

// shellPrompt asks for one command and runs it in the shell buffer in front.
func (a *app) shellPrompt() {
	line, ok := a.ask(prompt.PromptShell, "$ ", a.shellHist)
	if !ok {
		return
	}
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}
	a.shellHist = append(a.shellHist, line)
	a.shellRun(a.curCtx, line)
}

// shellRun runs one line in the buffer in front: cd changes the folder, every
// other line is handed to the shell.
func (a *app) shellRun(ctx context.Context, line string) {
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}
	b := a.bufs[a.cur]
	if b.term == nil {
		term, err := startShell(a.shellFolder(), a.shellRows(), a.pageWidth())
		if err != nil {
			a.msg = err.Error()
			return
		}
		b.term = term
		if !term.JobControl() {
			a.appendShell(browser.Line{Text: "(" + noJobControlMsg + ")"})
		}
	}
	res, err := b.term.Run(ctx, line)
	if err != nil {
		b.term = nil // a dead shell starts fresh on the next line
		a.appendShell(browser.Line{Text: "$ " + line, Heading: 1}, browser.Line{Text: err.Error()})
		a.msg = err.Error()
		return
	}
	if res.Dir != "" {
		b.dir = res.Dir
	}
	if res.Running {
		// The program owns the line: the page is its screen, and st asks again
		// while it runs (suntoad-z3s).
		if b.liveCmd == "" {
			b.liveCmd = line
		}
		b.liveText = res.Output
		a.showShellLive(b, b.liveCmd, res.Output)
		a.startShellWatch()
		a.msg = "the program is running - input goes in, :!q ends it"
		return
	}
	if b.liveCmd != "" {
		// The program is gone: what it left behind closes the block.
		cmd := b.liveCmd
		b.liveCmd, b.liveText = "", ""
		a.appendShell(browser.Line{Text: "$ " + cmd, Heading: 1},
			append(shellLines(res.Output), browser.Line{Text: "(beendet)"})...)
	} else {
		a.appendShell(browser.Line{Text: "$ " + line, Heading: 1}, shellLines(res.Output)...)
	}
	a.msg = "sh: " + line
}

// shellChangeDir moves the shell buffer to another folder and says where it is.
func (a *app) shellChangeDir(dir string) {
	if len(a.bufs) == 0 {
		return
	}
	from := a.shellFolder()
	if dir == "" || dir == "~" {
		dir = os.Getenv("HOME")
	} else if strings.HasPrefix(dir, "~/") {
		dir = filepath.Join(os.Getenv("HOME"), dir[2:])
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(from, dir)
	}
	dir = filepath.Clean(dir)
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		a.msg = "no folder: " + dir
		return
	}
	a.bufs[a.cur].dir = dir
	a.appendShell(browser.Line{Text: "$ cd " + dir, Heading: 1}, browser.Line{Text: "shell in " + dir})
	a.msg = "shell in " + dir
}

// shellCommand answers :sh - without text a new shell buffer, with text a new
// buffer that runs it at once.
func (a *app) shellCommand(ctx context.Context, arg string) {
	if err := a.shellBuffer(ctx, arg, ""); err != nil {
		a.msg = err.Error()
	}
}
