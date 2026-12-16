package main

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gurucoyote/suntoad/internal/browser"
)

// buffer is one document in this session: the page, where the cursor was, and
// the two stacks that belong to it. Switching saves the current buffer and
// loads the other, so the rest of the app keeps reading a.page, a.hist and
// a.fwd without knowing that there is more than one document (suntoad-5ah.4).
type buffer struct {
	page *browser.Page
	// name is the document's name, kept apart from page: a page the browser
	// made itself (:ls, :sl, the history) is shown in the buffer but must not
	// rename it.
	name string
	row  int
	top  int
	hist []entry
	fwd  []entry
	// mod is the file's timestamp when the page was loaded; zero for pages
	// that did not come from a local file.
	mod time.Time
	// way is how this buffer reads: "engine" (our browser) or "cdp" (obscura).
	// Empty means the run's default (suntoad-y29).
	way string
	// dir is the folder a shell buffer works in ("" means the run's folder).
	dir string
	// shell is the transcript of a shell buffer: the command lines as headings
	// and what they printed below them (suntoad-shell).
	shell []browser.Line
	// term is the shell that stays open for this buffer: folder, variables and
	// environment survive from one command to the next (suntoad-shell).
	term shellTerm
	// liveCmd is the command a running program was started with, and liveText
	// the screen as last shown; while liveCmd is set the page is the screen,
	// not the transcript (suntoad-z3s).
	liveCmd  string
	liveText string
	// susp says the program is stopped in the background: the transcript is
	// back, and :fg brings the program forward again.
	susp bool
	// conv is the agent conversation this buffer carries, or nil for a plain
	// document. Two buffers may hold two harnesses at once (suntoad-multi).
	conv *conversation
	// shared is set by :share; only shared buffers serve MCP tools
	// (suntoad-7vo).
	shared bool
	// mail is the mail view shown in this buffer, or nil when the page is not
	// a mail page. Its page pointer ties it to a.bufs[cur].page: any other
	// page that arrives here clears it (suntoad-eb6).
	mail *mailView
	// compose is set on a mail compose buffer (:send uses it).
	compose *mailCompose
	// note is the Apple-notes view shown in this buffer, or nil when the page
	// is not a notes page. Its page pointer ties it to the buffer's page.
	note *noteView
	// noteCompose is set on a note new/edit buffer (:w uses it).
	noteCompose *noteCompose
}

// conversation is one agent session living in a buffer: what is on screen and
// the connection behind it. Whoever leaves the buffer stays connected; the
// updates wait in live.q until the buffer is in front again.
type conversation struct {
	ai   *aiView
	live *liveState
}

// localPath is the file system path behind a file:// page, or "" for anything
// else. A fragment is cut off: it names a place inside the document.
func localPath(pageURL string) string {
	const scheme = "file://"
	if !strings.HasPrefix(pageURL, scheme) {
		return ""
	}
	path := strings.TrimPrefix(pageURL, scheme)
	if i := strings.IndexAny(path, "#?"); i >= 0 {
		path = path[:i]
	}
	return path
}

// fileMod is the timestamp of a page that came from a local file, zero else.
func fileMod(p *browser.Page) time.Time {
	path := localPath(p.URL)
	if path == "" {
		return time.Time{}
	}
	fi, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	return fi.ModTime()
}

// changedOnDisk reports whether the file behind the buffer was written since it
// was loaded. A page that never came from a file is never "changed".
func changedOnDisk(b *buffer) bool {
	if b.mod.IsZero() {
		return false
	}
	mod := fileMod(b.page)
	return !mod.IsZero() && !mod.Equal(b.mod)
}

// bufferName is what the list and the switch message call a page.
func bufferName(p *browser.Page) string {
	if p == nil {
		return "(leer)"
	}
	if p.Title != "" {
		return p.Title
	}
	if p.URL != "" {
		return p.URL
	}
	return "(no title)"
}

// displayName is the buffer's name, with the page's name as the fallback for a
// buffer that was made before it had one.
func (b *buffer) displayName() string {
	if b.name != "" {
		return b.name
	}
	return bufferName(b.page)
}

// putPage shows page in the current buffer without throwing away what the
// buffer carries: its conversation and the file's timestamp. Replacing the
// struct would silently detach a running agent (suntoad-multi).
func (a *app) putPage(page *browser.Page, name string) {
	if len(a.bufs) == 0 || a.cur >= len(a.bufs) || a.bufs[a.cur] == nil {
		return
	}
	a.bufs[a.cur].page = page
	if name != "" {
		a.bufs[a.cur].name = name
	}
}

// saveBuffer writes the current page, cursor and stacks back into the list.
func (a *app) saveBuffer() {
	if len(a.bufs) == 0 || a.cur >= len(a.bufs) {
		return
	}
	b := a.bufs[a.cur]
	b.page, b.row, b.top = a.page, a.view.CursorRow, a.view.TopRow
	b.hist, b.fwd = a.hist, a.fwd
}

// switchTo makes buffer i the current one, at the line it was left on. It does
// not load anything: the page is already in memory.
func (a *app) switchTo(i int) {
	if a.blockedByDirtyEdit() {
		return
	}
	if i < 0 || i >= len(a.bufs) {
		a.msg = "no such buffer - :ls shows the list"
		return
	}
	if i == a.cur {
		a.msg = fmt.Sprintf("already in buffer %d: %s", i+1, a.bufs[i].displayName())
		return
	}
	a.saveBuffer()
	a.restoreBuffer(i)
}

// restoreBuffer makes buffer i the one in front and lays its page out again.
func (a *app) restoreBuffer(i int) {
	a.cur = i
	b := a.bufs[i]
	// Point at this buffer's conversation, or at nothing if it has none: the
	// keys must never reach the agent of the buffer behind.
	a.ai, a.live = nil, nil
	if b.conv != nil {
		a.ai, a.live = b.conv.ai, b.conv.live
		// It may have answered while it was hidden; lay it out fresh.
		if b.conv.ai != nil && b.conv.ai.sess != nil {
			b.page = b.conv.ai.build(a.pageWidth())
		}
	}
	a.page = b.page
	a.hist, a.fwd = b.hist, b.fwd
	a.view.Lines = b.page.Runes()
	if len(a.view.Lines) == 0 {
		a.view.Lines = [][]rune{[]rune("")}
	}
	a.view.CursorRow = min(b.row, len(a.view.Lines)-1)
	a.view.TopRow = b.top
	a.view.EnsureBounds()
	if b.conv != nil {
		a.liveApply()
	}
	a.msg = fmt.Sprintf("buffer %d: %s", i+1, b.displayName())
	if changedOnDisk(b) {
		a.msg += " - file changed on disk, :reload loads it again"
	}
}

// openInNewBuffer loads target into a new buffer and switches to it. The page in
// front stays where it was, so B still works there after switching back.
func (a *app) openInNewBuffer(ctx context.Context, target string) error {
	if a.blockedByDirtyEdit() {
		return nil
	}
	page, err := a.loadWay(ctx, a.wayForNewBuffer(), target, a.pageWidth(), a.progress)
	if err != nil {
		return err
	}
	a.saveBuffer()
	a.bufs = append(a.bufs, &buffer{page: page, name: bufferName(page), mod: fileMod(page), way: a.wayForNewBuffer()})
	a.cur = len(a.bufs) - 1
	a.ai, a.live = nil, nil
	a.hist, a.fwd = nil, nil
	a.setPage(page)
	a.msg = fmt.Sprintf("buffer %d: %s - :ls shows all, :b switches", a.cur+1, a.bufs[a.cur].name)
	return nil
}

// followNew is Shift-Enter on a link: the target in a new buffer, the page in
// front untouched.
func (a *app) followNew(ctx context.Context) error {
	l := a.currentLink()
	if l == nil || l.Href == "" {
		a.msg = "no link here for a new buffer"
		return nil
	}
	if err := a.openInNewBuffer(ctx, l.Href); err != nil {
		a.msg = err.Error()
	}
	return nil
}

// showBuffers lists the buffers as a page (:ls). The current one is marked with
// a star; Enter switches to the row under the cursor.
func (a *app) showBuffers() {
	a.saveBuffer()
	items := make([]browser.ListItem, 0, len(a.bufs))
	for i, b := range a.bufs {
		mark := " "
		if i == a.cur {
			mark = "*"
		}
		shared := ""
		if b.shared {
			shared = " shared"
		}
		items = append(items, browser.ListItem{
			Text: fmt.Sprintf("%s %d  [%s] %s%s", mark, i+1, a.wayLabel(b.way), b.displayName(), shared),
		})
	}
	a.pushHist(entry{page: a.page, row: a.view.CursorRow})
	a.fwd = nil
	a.setPage(browser.ListPage("Buffers", items))
	// Enter on this page switches buffers instead of following a link.
	a.bufferListPage = a.page
	a.view.CursorRow = min(a.cur, len(items)-1)
	a.view.EnsureBounds()
	a.msg = fmt.Sprintf("%d buffers, Enter switches, B comes back", len(items))
}

// bufferByName finds a buffer by its number (1-based) or by a piece of its
// title or address. ok is false when nothing matches.
func (a *app) bufferByName(arg string) (int, bool) {
	arg = strings.TrimSpace(arg)
	if arg == "" {
		return 0, false
	}
	if n, err := strconv.Atoi(arg); err == nil {
		return n - 1, true
	}
	needle := strings.ToLower(arg)
	for i, b := range a.bufs {
		if strings.Contains(strings.ToLower(b.displayName()), needle) ||
			strings.Contains(strings.ToLower(b.page.URL), needle) {
			return i, true
		}
	}
	return 0, false
}
