package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf8"
)

// The window title of the terminal: "<marke> st <sitzung> <pfad>". The mark
// says what the program is doing, so a reader who switched windows can see it
// without asking (Martin, 04.12.). Taken over from the patched hermes CLI
// (hermes_cli/terminal_title.py) and lait (internal/cli/title.go), which use
// the same signs.
const (
	titleIdle = "✓" // waits for input
	titleBusy = "⏳" // an agent turn or a load is running
	titleWait = "⚠" // a permission question waits for the reader
)

// OSC 0 ("ESC ] 0 ; TEXT BEL") sets icon name and window title and does not
// move the cursor, so it never disturbs the screen tcell draws.
const (
	oscTitlePrefix = "\x1b]0;"
	oscTitleSuffix = "\x07"
)

const (
	maxTitlePath = 40
	maxTitleName = 40
)

// titleText builds the title: the mark, the program, the session name and the
// path, each part left out when it is empty.
func titleText(mark, name, path string) string {
	text := mark + " st"
	if name = strings.TrimSpace(name); name != "" {
		text += " " + clipRunes(name, maxTitleName)
	}
	if path != "" {
		text += " " + clipRunes(path, maxTitlePath)
	}
	return text
}

// clipRunes shortens from the left: the tail of a path says more than its
// beginning, and a long session name should not push the path out of the tab.
func clipRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return "…" + string(r[len(r)-(max-1):])
}

// displayPath collapses the home directory to "~", like a shell prompt.
func displayPath(cwd, home string) string {
	if home == "" || cwd == "" {
		return cwd
	}
	home = strings.TrimRight(home, string(filepath.Separator))
	switch {
	case cwd == home:
		return "~"
	case strings.HasPrefix(cwd, home+string(filepath.Separator)):
		return "~" + cwd[len(home):]
	}
	return cwd
}

// sanitizeTitle drops control characters: the title carries paths and page
// titles, and the terminal parses ESC and BEL inside an OSC payload - an
// injected ESC would start a new sequence.
func sanitizeTitle(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) {
			return -1
		}
		return r
	}, s)
}

// titleWriter writes title changes to the controlling terminal. It goes to
// /dev/tty, never to stdout: tcell owns stdout, and a sequence mixed into its
// buffer would land in the middle of a frame. A nil or empty writer writes
// nothing, which is what happens on Windows and without a terminal.
type titleWriter struct {
	mu   sync.Mutex
	out  io.Writer
	last string
}

// newTitleWriter opens the terminal. Without one it returns a writer that does
// nothing.
func newTitleWriter() *titleWriter {
	f, err := os.OpenFile("/dev/tty", os.O_WRONLY, 0)
	if err != nil {
		return &titleWriter{}
	}
	return &titleWriter{out: f}
}

// Set writes the title, but only when it changed: rewriting the same text
// makes the tab bar flicker, and this runs on every frame.
func (t *titleWriter) Set(text string) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.out == nil || text == t.last {
		return
	}
	t.last = text
	_, _ = io.WriteString(t.out, oscTitlePrefix+sanitizeTitle(text)+oscTitleSuffix)
}

// Close takes the title back and closes the handle, so no stale mark stays in
// the tab bar after st ends.
func (t *titleWriter) Close() {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.out == nil {
		return
	}
	if t.last != "" {
		_, _ = io.WriteString(t.out, oscTitlePrefix+oscTitleSuffix)
		t.last = ""
	}
	if c, ok := t.out.(io.Closer); ok {
		_ = c.Close()
	}
	t.out = nil
}

// updateTitle keeps the window title in step with what is on screen.
func (a *app) updateTitle() {
	if a.title == nil {
		return
	}
	mark := titleIdle
	switch {
	case a.permDlg != nil:
		mark = titleWait
	case a.liveTurnRunning():
		mark = titleBusy
	}
	name := ""
	if a.page != nil {
		name = a.page.Title
	}
	home, _ := os.UserHomeDir()
	a.title.Set(titleText(mark, name, displayPath(a.startDir, home)))
}
