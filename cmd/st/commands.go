package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gurucoyote/suntoad/internal/browser"
	"github.com/gurucoyote/suntoad/internal/docx"
	"github.com/gurucoyote/suntoad/internal/epub"
	"github.com/gurucoyote/suntoad/internal/pdfdoc"
	"github.com/gurucoyote/suntoad/internal/webfonts"
)

// command runs a line typed after ':'. It is deliberately small: open, the
// history, saving, help and quit. Anything more would rebuild a shell inside
// the browser, and vannevar already is the other half of that pair.
func (a *app) command(ctx context.Context, line string) (done bool, err error) {
	// A multi-line prompt sends what was typed, which ends in a newline; a
	// command name must not carry it.
	line = strings.TrimSpace(line)
	line = strings.TrimSpace(line)
	if line == "" {
		return false, nil
	}
	name, rest := splitCommand(line)
	// The way a buffer reads is decided before the rest: it is a property of
	// the buffer, not a jump out of the program (suntoad-y29).
	if name == "focus" {
		a.setFocus(rest)
		return false, nil
	}
	if name == "cdp" {
		a.askCDP(rest)
		return false, nil
	}
	// A shell buffer: external programs, their output as the page.
	if name == "sh" || name == "shell" || name == "bash" || name == "term" || name == "terminal" {
		a.shellCommand(ctx, rest)
		return false, nil
	}
	// :jobs and :fg belong to a shell buffer: what is stopped, and back to it.
	if name == "jobs" && a.wayOf() == "shell" {
		a.shellJobs(ctx)
		return false, nil
	}
	if name == "fg" && a.wayOf() == "shell" {
		job, _ := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(rest, "%")))
		a.resumeShell(ctx, a.bufs[a.cur], job)
		return false, nil
	}
	// In a shell buffer ':!' hands the rest to the shell, as in vim
	// (suntoad-shell); every other command of ours keeps working.
	if a.wayOf() == "shell" && strings.HasPrefix(line, "!") {
		a.shellRun(ctx, strings.TrimSpace(strings.TrimPrefix(line, "!")))
		return false, nil
	}
	switch name {
	case "sessions":
		// A harness name picks whose list to show; without one it is the list
		// of the harness running here.
		if rest != "" {
			h, dest := rest, ""
			if i := strings.IndexByte(rest, '@'); i > 0 {
				h, dest = rest[:i], rest[i+1:]
			}
			a.aiPicker(h, dest, a.pageWidth(), false)
			return false, nil
		}
		a.sessionsOfLive(a.pageWidth())
		return false, nil
	case "live", "conversation":
		// A new conversation in a new buffer: the running one keeps going
		// behind its own buffer (suntoad-multi).
		if rest == "" {
			a.msg = ":live needs a harness, for example :live hermes or :live lait"
			return false, nil
		}
		a.startLive(rest, "", a.pageWidth())
		return false, nil
	case "continue":
		a.continueSession(a.pageWidth())
		return false, nil
	case "msg", "message":
		// A message to the agent, outside the inline comments. ':' is the
		// command line everywhere, also in a conversation (Martin, 07.12.:
		// the old rule, ":" is the message, made the '!' prefix necessary
		// and surprised the reader).
		if a.live == nil {
			a.msg = "no agent here - :live <harness> starts one, :continue attaches"
			return false, nil
		}
		if rest == "" {
			a.msg = "what should the agent get? :msg <text>"
			return false, nil
		}
		a.liveSend(rest)
		return false, nil
	case "q", "quit":
		// While editing, :q leaves the editor and keeps the browser running.
		if a.edit != nil {
			a.edit.dirty = false
			a.leaveEdit()
			return false, nil
		}
		return true, nil
	case "o", "op", "ope", "open":
		if rest == "" {
			// No address: the file browser for the directory of the page.
			a.showOpenDir(a.baseDir())
			return false, nil
		}
		if fi, err := os.Stat(rest); err == nil && fi.IsDir() {
			a.showOpenDir(rest)
			return false, nil
		}
		return false, a.openCommand(ctx, rest)
	case "fzopen", "fz", "fuzzy":
		a.showFuzzy(rest)
		return false, nil
	case "r", "reload", "e", "edit":
		if name == "r" || name == "reload" {
			if mv := a.mailHere(); mv != nil {
				return false, a.mailReload(ctx, mv)
			}
		}
		if name == "r" || name == "reload" || name == "e" || name == "edit" {
			if nv := a.noteHere(); nv != nil {
				return false, a.noteReload(ctx, nv)
			}
		}
		return false, a.reload(ctx)
	case "readimage", "imagetext":
		return false, a.readImageText()
	case "history", "hist":
		a.showHistory()
		return false, nil
	case "rh", "rmh", "removehistory":
		return false, a.clearHistory()
	case "p", "prev", "previous":
		return false, a.stepHistory(ctx, rest, -1)
	case "n", "next":
		return false, a.stepHistory(ctx, rest, 1)
	case "savehtml", "sh":
		return false, a.saveHTML(rest)
	case "savepdf", "sp":
		return false, a.savePDF(rest)
	case "savedocx", "sd":
		return false, a.saveDocx(rest)
	case "saveepub", "se":
		return false, a.saveEpub(rest)
	case "saveimage", "si":
		return false, a.saveImage(rest)
	case "display", "view":
		if rest == "" {
			// Bare :display walks the views, so one word shows what there is.
			return false, a.setDisplay(ctx, (a.page.Display()+1)%4)
		}
		d, ok := browser.ParseDisplay(rest)
		if !ok {
			a.msg = "unknown view: " + rest + " - read, md, html, article"
			return false, nil
		}
		return false, a.setDisplay(ctx, d)
	case "linklist":
		a.showLinks()
		return false, nil
	case "fields":
		a.showFields()
		return false, nil
	case "s", "position", "goto":
		a.gotoLine(rest)
		return false, nil
	case "ls", "buffers":
		a.showBuffers()
		return false, nil
	case "share":
		if a.cur < 0 || a.cur >= len(a.bufs) {
			a.msg = "no buffer here"
			return false, nil
		}
		buf := a.bufs[a.cur]
		if rest == "off" {
			buf.shared = false
			a.msg = "sharing off: " + buf.name
		} else {
			buf.shared = true
			a.msg = "shared: " + buf.name
		}
		return false, nil
	case "b", "buffer":
		if rest == "" {
			a.showBuffers()
			return false, nil
		}
		if i, ok := a.bufferByName(rest); ok {
			a.switchTo(i)
			return false, nil
		}
		a.msg = "no buffer " + rest + " - :ls shows the list"
		return false, nil
	case "bn":
		a.switchTo((a.cur + 1) % max(len(a.bufs), 1))
		return false, nil
	case "bp":
		a.switchTo((a.cur - 1 + max(len(a.bufs), 1)) % max(len(a.bufs), 1))
		return false, nil
	case "onew", "onewtab", "newbuffer":
		if rest == "" {
			a.msg = "where to? :onew <address>"
			return false, nil
		}
		return false, a.openInNewBuffer(ctx, rest)
	case "fv", "filter":
		a.showFilter(rest, searchLiteral)
		return false, nil
	case "fvr":
		a.showFilter(rest, searchRegex)
		return false, nil
	case "fvf":
		a.showFilter(rest, searchFuzzy)
		return false, nil
	case "fc", "filterctx":
		n, err := strconv.Atoi(rest)
		if err != nil {
			a.msg = "how many lines? :fc <n>"
			return false, nil
		}
		a.setFilterCtx(n)
		return false, nil
	case "fzs", "fuzzysearch":
		if rest == "" {
			a.searchPrompt(1, searchFuzzy)
			return false, nil
		}
		a.searchTerm(rest, 1, searchFuzzy)
		return false, nil
	case "w", "write":
		if a.noteComposeHere() != nil && strings.TrimSpace(rest) == "" {
			return false, a.noteComposeSavePrompt(ctx)
		}
		if a.edit == nil {
			a.msg = ":w writes only in the editor - i starts editing"
			return false, nil
		}
		return false, a.writeFile(rest)
	case "y", "yank":
		return false, a.yankToFile(rest)
	case "pandoc":
		a.pandocStatus(strings.TrimSpace(rest) == "full")
		return false, nil
	case "pa", "paste":
		// :p is the previous page in this browser, so pasting to a file is :pa.
		return false, a.pasteToFile(rest)
	case "new":
		if nv := a.noteHere(); nv != nil && strings.TrimSpace(rest) == "" {
			return false, a.noteNew(ctx, nv)
		}
		if mv := a.mailHere(); mv != nil && strings.TrimSpace(rest) == "" {
			if strings.TrimSpace(mv.account) == "" {
				a.mailChooseAccount(ctx, mv)
				return false, nil
			}
			a.startCompose(ctx, composeNew, mv.account, mv, nil)
			return false, nil
		}
		a.newFile(rest)
		return false, nil
	case "raw", "source":
		a.toggleSource()
		return false, nil
	case "sl", "status":
		a.showMessages()
		return false, nil
	case "mail":
		return false, a.mailCommand(ctx, rest)
	case "notes":
		return false, a.notesCommand(ctx, rest)
	case "savenote":
		return false, a.saveNoteCommand(ctx, rest)
	case "note-edit":
		nv := a.noteHere()
		if nv == nil {
			a.msg = ":note-edit needs an open note"
			return false, nil
		}
		return false, a.noteEdit(ctx, nv)
	case "mbox", "mailbox":
		return false, a.mboxCommand(ctx, rest)
	case "folders":
		return false, a.foldersCommand(ctx, rest)
	case "send":
		return false, a.mailSend(ctx)
	case "reply":
		if a.noteHere() != nil {
			a.msg = ":reply is not available for notes"
			return false, nil
		}
		mv := a.mailHere()
		if mv == nil || mv.level != mailMessage || mv.msg == nil {
			a.msg = ":reply needs an open message"
			return false, nil
		}
		a.startCompose(ctx, composeReply, mv.account, mv, mv.msg)
		return false, nil
	case "forward":
		if a.noteHere() != nil {
			a.msg = ":forward is not available for notes"
			return false, nil
		}
		mv := a.mailHere()
		if mv == nil || mv.level != mailMessage || mv.msg == nil {
			a.msg = ":forward needs an open message"
			return false, nil
		}
		a.startCompose(ctx, composeForward, mv.account, mv, mv.msg)
		return false, nil
	case "seen":
		if a.noteHere() != nil {
			a.msg = ":seen is not available for notes"
			return false, nil
		}
		mv := a.mailHere()
		if mv == nil || mv.level != mailMessage {
			a.msg = ":seen needs an open message"
			return false, nil
		}
		if err := a.mailToggleFlag(ctx, mv, "seen"); err != nil {
			a.msg = err.Error()
		}
		return false, nil
	case "mark", "flag":
		if a.noteHere() != nil {
			a.msg = ":mark is not available for notes"
			return false, nil
		}
		mv := a.mailHere()
		if mv == nil || mv.level != mailMessage {
			a.msg = ":mark needs an open message"
			return false, nil
		}
		if err := a.mailToggleFlag(ctx, mv, "flagged"); err != nil {
			a.msg = err.Error()
		}
		return false, nil
	case "move":
		if a.noteHere() != nil {
			a.msg = ":move is not available for notes"
			return false, nil
		}
		mv := a.mailHere()
		if mv == nil {
			a.msg = ":move works only in the mail view"
			return false, nil
		}
		row, ok := a.mailSelectedRow(mv)
		if !ok {
			a.msg = "no message selected"
			return false, nil
		}
		to := strings.TrimSpace(rest)
		if to == "" {
			a.msg = "usage: :move <mailbox>"
			return false, nil
		}
		a.confirm = a.mailMoveConfirm(mv, row, to)
		a.msg = fmt.Sprintf("move %q to %s? y confirms", row.subject, to)
		return false, nil
	case "save":
		mv := a.mailHere()
		if mv == nil {
			a.msg = ":save works only in the mail view"
			return false, nil
		}
		path := strings.TrimSpace(rest)
		if path == "" {
			a.msg = "usage: :save <path>"
			return false, nil
		}
		if err := a.mailSaveAttachmentTo(ctx, mv, path); err != nil {
			a.msg = err.Error()
		}
		return false, nil
	case "search":
		mv := a.mailHere()
		if mv == nil || mv.level != mailEnvelopes {
			a.msg = ":search needs the envelope list"
			return false, nil
		}
		query := strings.TrimSpace(rest)
		if query == "" {
			if err := a.mailEnvelopes(ctx, mv, mv.account, mv.mailbox); err != nil {
				a.msg = err.Error()
			} else {
				a.msg = "search cleared"
			}
			return false, nil
		}
		if err := a.mailSearch(ctx, mv, query); err != nil {
			a.msg = err.Error()
		}
		return false, nil
	case "page":
		mv := a.mailHere()
		if mv == nil || mv.level != mailEnvelopes {
			a.msg = ":page needs the envelope list"
			return false, nil
		}
		arg := strings.TrimSpace(rest)
		var err error
		switch arg {
		case "next":
			err = a.mailNextPage(ctx, mv)
		case "prev":
			err = a.mailPrevPage(ctx, mv)
		default:
			a.msg = "usage: :page next | :page prev"
			return false, nil
		}
		if err != nil {
			a.msg = err.Error()
		}
		return false, nil
	case "back":
		if mv := a.mailHere(); mv != nil && mv.level == mailMessage {
			if err := a.mailBackToEnvelopes(ctx, mv); err != nil {
				a.msg = err.Error()
			}
			return false, nil
		}
		if nv := a.noteHere(); nv != nil && nv.level == noteMessage {
			if err := a.noteBackToNotes(ctx, nv); err != nil {
				a.msg = err.Error()
			}
			return false, nil
		}
		return false, a.back(ctx)
	case "close":
		if mv := a.mailHere(); mv != nil {
			a.mailClose()
			return false, nil
		}
		if nv := a.noteHere(); nv != nil {
			a.noteClose()
			return false, nil
		}
		a.msg = "no mail buffer in front"
		return false, nil
	case "account", "accounts":
		mv := a.mailHere()
		if mv == nil {
			a.msg = ":account works only in the mail view"
			return false, nil
		}
		if err := a.mailNextAccount(ctx, mv); err != nil {
			a.msg = err.Error()
		}
		return false, nil
	case "h", "help", "?":
		a.setPage(helpPage())
		return false, nil
	}
	// No command by that name: an address on its own is enough, so ":example.com"
	// works the way ":open example.com" does.
	if strings.HasPrefix(name, "!") {
		// The '!' belonged to the old rule ("': is the message', so commands
		// needed one). A reader with that habit gets a pointer instead of
		// "unknown command" (Martin, 07.12.).
		a.msg = "no '!' needed - :" + strings.TrimPrefix(name, "!") + " runs the command"
		return false, nil
	}
	if looksLikeAddress(line) {
		return false, a.openCommand(ctx, line)
	}
	a.msg = "unknown command: " + name + " - :help shows the list"
	return false, nil
}

// splitCommand takes the command word and the rest of the line.
func splitCommand(line string) (name, rest string) {
	line = strings.TrimSpace(line)
	if i := strings.IndexAny(line, " \t"); i >= 0 {
		return strings.ToLower(line[:i]), strings.TrimSpace(line[i+1:])
	}
	return strings.ToLower(line), ""
}

// looksLikeAddress is the test for ":<url>" without a command word.
func looksLikeAddress(s string) bool {
	if strings.Contains(s, "://") || strings.HasPrefix(s, "www.") {
		return true
	}
	if strings.ContainsAny(s, " \t") {
		return false
	}
	// A dot in the first segment and no path separator at its start: a host.
	head := s
	if i := strings.IndexAny(s, "/"); i >= 0 {
		head = s[:i]
	}
	return strings.Contains(head, ".")
}

func (a *app) openCommand(ctx context.Context, target string) error {
	if err := a.open(ctx, target); err != nil {
		a.msg = err.Error()
	}
	return nil
}

// reload loads the page's own address again. The page keeps what it was
// loaded from in Target, so a form result reloads correctly only when that
// address reproduces it.
func (a *app) reload(ctx context.Context) error {
	if a.srcActive() && a.src.doc.Src != nil && a.src.doc.Src.Path != "" {
		// The source view has no address of its own: the file behind it is what
		// is reloaded (found in the acceptance, suntoad-5ah.10).
		return a.open(ctx, a.src.doc.Src.Path)
	}
	if a.page.Built {
		a.msg = "there is nothing to load here"
		return nil
	}
	if err := a.open(ctx, a.page.Target); err != nil {
		a.msg = err.Error()
	}
	return nil
}

// clearHistory empties the profile's history, everything at once. When the
// history list is on screen it is rebuilt; the message about the old count
// stays the last word, so a rebuild cannot overwrite it.
func (a *app) clearHistory() error {
	if a.prof == nil {
		a.msg = "without a profile there is no history"
		return nil
	}
	n := len(a.prof.History())
	if n == 0 {
		a.msg = "the history is empty"
		return nil
	}
	a.prof.ClearHistory()
	if err := a.prof.Save(); err != nil {
		a.msg = "history not saved: " + err.Error()
		return nil
	}
	if a.page.Built {
		page, _ := a.historyPage()
		if page == nil {
			// An empty list still has to say so, or the old rows stay on screen.
			page = browser.ListPage("history", []browser.ListItem{{Text: "(the history is empty)"}})
		}
		a.setPage(page)
		a.view.CursorRow = 0
	}
	a.msg = fmt.Sprintf("history gelöscht: %d Einträge", n)
	return nil
}

// stepHistory walks the pages of this session: :prev 3 is three steps back,
// :next 2 two steps forward - the same list B and F walk, with a count. The
// profile's list of visits stays what v shows; it is a record, not a cursor.
func (a *app) stepHistory(ctx context.Context, arg string, dir int) error {
	steps := 1
	if arg != "" {
		n, err := strconv.Atoi(arg)
		if err != nil || n < 1 {
			a.msg = "how many steps? :prev 2 or :next 1"
			return nil
		}
		steps = n
	}
	done := 0
	for i := 0; i < steps; i++ {
		if dir < 0 {
			before := len(a.hist)
			if err := a.back(ctx); err != nil {
				return err
			}
			if len(a.hist) == before {
				break
			}
		} else {
			before := len(a.fwd)
			if err := a.forward(ctx); err != nil {
				return err
			}
			if len(a.fwd) == before {
				break
			}
		}
		done++
	}
	if done == 0 {
		if dir < 0 {
			a.msg = "no page before"
		} else {
			a.msg = "no page after"
		}
		return nil
	}
	if done < steps {
		a.msg = fmt.Sprintf("nur %d Schritte möglich", done)
	}
	return nil
}

// saveHTML writes the page's source, as fetched, to a file.
func (a *app) saveHTML(name string) error {
	if a.page.Built {
		a.msg = "this page has no source"
		return nil
	}
	file, err := saveName(name, a.suggestName(), ".html")
	if err != nil {
		a.msg = err.Error()
		return nil
	}
	if err := os.WriteFile(file, []byte(a.page.Source()), 0o644); err != nil {
		a.msg = "not saved: " + err.Error()
		return nil
	}
	a.msg = "HTML saved: " + file
	return nil
}

// saveDocx writes a .docx of the page. The source is the page's own HTML - a
// Markdown file is HTML by the time the page exists, so one path serves both.
// A page the browser built itself (the history list) has no source and says so,
// because a document of the browser's own list is not what the command means.
func (a *app) saveDocx(name string) error {
	if a.page.Built {
		a.msg = "this page has no source"
		return nil
	}
	file, err := saveName(name, a.suggestName(), ".docx")
	if err != nil {
		a.msg = err.Error()
		return nil
	}
	out, err := os.Create(file)
	if err != nil {
		a.msg = "no docx: " + err.Error()
		return nil
	}
	defer out.Close()
	ua := a.sess.Engine().UserAgent
	load := func(u string) ([]byte, error) { return loadImage(a.sess.Client(), ua, u) }
	if err := docx.FromHTMLFonts(out, []byte(a.page.Source()), a.page.BaseURL(), load, a.pageFonts()); err != nil {
		a.msg = "no docx: " + err.Error()
		return nil
	}
	a.msg = "docx saved: " + file + a.fontNote
	return nil
}

// saveEpub writes the page as an EPUB 3 book: the same source as the docx, the
// page's pictures inside, and a table of contents from its headings.
func (a *app) saveEpub(name string) error {
	if a.page.Built {
		a.msg = "this page has no source"
		return nil
	}
	file, err := saveName(name, a.suggestName(), ".epub")
	if err != nil {
		a.msg = err.Error()
		return nil
	}
	out, err := os.Create(file)
	if err != nil {
		a.msg = "no epub: " + err.Error()
		return nil
	}
	defer out.Close()
	ua := a.sess.Engine().UserAgent
	load := func(u string) ([]byte, error) { return loadImage(a.sess.Client(), ua, u) }
	meta := epub.Meta{Title: a.page.Title, Author: "suntoad", Fonts: a.pageFonts()}
	stats, err := epub.FromHTML(out, []byte(a.page.Source()), a.page.BaseURL(), meta, load)
	if err != nil {
		a.msg = "no epub: " + err.Error()
		return nil
	}
	a.msg = fmt.Sprintf("epub gespeichert: %s (%d Bilder, %d Schriften)%s", file, stats.Images, stats.Fonts, a.fontNote)
	return nil
}

// savePDF writes a tagged PDF through the same code cmd/html2pdf uses.
func (a *app) savePDF(name string) error {
	if a.page.Built {
		a.msg = "this page has no source"
		return nil
	}
	file, err := saveName(name, a.suggestName(), ".pdf")
	if err != nil {
		a.msg = err.Error()
		return nil
	}
	tmp, err := os.CreateTemp("", "suntoad-*.html")
	if err != nil {
		a.msg = "no intermediate file: " + err.Error()
		return nil
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.WriteString(a.page.Source()); err != nil {
		tmp.Close()
		a.msg = "no intermediate file: " + err.Error()
		return nil
	}
	tmp.Close()
	// The page carries a running title and "Seite N von M": on paper and in a
	// search that is how a reader knows where they are.
	stats, took, err := pdfdoc.BuildWith(tmpName, file, pdfdoc.Options{
		Tagged: true,
		Chrome: pdfdoc.Chrome{Header: true, Footer: true},
	})
	if err != nil {
		a.msg = "no PDF: " + err.Error()
		return nil
	}
	a.msg = fmt.Sprintf("PDF gespeichert: %s (%d Glyphen, %d Links, %s)",
		file, stats.Glyphs, stats.Links, took.Round(time.Millisecond))
	return nil
}

// suggestName is a file name from the page title, so :savePdf without a name
// lands somewhere sensible instead of asking again.
func (a *app) suggestName() string {
	base := a.page.Title
	if base == "" {
		base = a.page.URL
		if i := strings.Index(base, "://"); i >= 0 {
			base = base[i+3:]
		}
	}
	return safeFileName(base)
}

// safeFileName makes the page's own words usable as a file name. A title like
// "TCP/IP" otherwise writes into a directory called TCP and leaves the file
// named "IP.pdf" somewhere else - the reader sees a saved page and finds it
// nowhere. Only the characters a file system refuses are replaced; the rest of
// the title stays as the page wrote it.
func safeFileName(base string) string {
	base = strings.NewReplacer(
		"/", "-", `\`, "-", ":", "-",
		`<`, "-", `>`, "-", `"`, "-", `|`, "-", "?", "-", "*", "-",
	).Replace(base)
	base = strings.Trim(base, " .")
	// A name of nothing but separators still has to be a name.
	if base == "" || base == strings.Repeat("-", len(base)) {
		return "seite"
	}
	return base
}

// saveName turns what was typed into a path: "~/" expanded, a bare name in
// the current directory, a directory kept as it is.
func saveName(typed, suggest, ext string) (string, error) {
	name := strings.TrimSpace(typed)
	if name == "" {
		name = suggest + ext
	} else if !strings.HasSuffix(strings.ToLower(name), ext) && filepath.Ext(name) == "" {
		name += ext
	}
	if strings.HasPrefix(name, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		name = filepath.Join(home, name[2:])
	}
	abs, err := filepath.Abs(name)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return "", err
	}
	return abs, nil
}

// helpPage lists what the colon line takes, as a page of its own so it can be
// read with the same keys as everything else.
func helpPage() *browser.Page {
	rows := []string{
		"Commands after the colon",
		"",
		":open <address>   or simply :<address> - load a page",
		":open            without an address: the file browser; Enter opens, Esc closes",
		":fzopen <word>   fuzzy-search files under the directory and open them",
		":fv [word]       filter view: only matching lines, 3 lines of context",
		":fvr [pattern]   the same with a regular expression, :fvf fuzzy",
		":fc <n>          context lines of the filter view (also + and - there)",
		":fzs [word]      fuzzy search in the document (backslash searches regex)",
		":raw             show the source of the file (also R)",
		":w [file]        write (i starts editing); :w >>file appends,",
		"                 :w !command pipes the buffer to a command (runs it!)",
		":new [file]      new empty text buffer; in mail: write a new mail; in notes: new note",
		":y [a-z] file    write the selection (V) to a file",
		":pa [a-z] file   append a register to a file (p inserts it in the editor)",
		":pandoc [full]   whether pandoc is there and which formats it reads",
		":mail [account]  mail: accounts, or the mailboxes of one account",
		":notes [account [mailbox]]  notes: list Apple notes (default Notes); without account: choose",
		":saveNote [account [mailbox]]  put the page, selection, mail or note into a new note; :w saves",
		":note-edit       edit the open note in a Title/Markdown buffer; :w replaces it",
		":mbox <name>     the envelopes of a mailbox",
		":folders [acc]   mail: the mailbox list of the account in view",
		":reply           mail: reply to the open message",
		":forward         mail: forward the open message",
		":move <box>      mail: move the selected message (asks y)",
		":save <path>     mail: save the attachment under the cursor",
		":seen            mail: toggle seen on the open message",
		":mark            mail: toggle flagged on the open message",
		":search <text>   mail: engine search across the mailbox (empty clears)",
		":page next|prev  mail: next or previous page of envelopes",
		":account         mail: next account",
		":back            mail: back to the envelope list; elsewhere history back",
		":close           mail: close the mail buffer",
		":send            send the mail compose buffer (asks first)",
		":cdp [on|off]    read the page with the headless browser (obscura), or",
		"                 back to this one; without a word it toggles",
		":sh [command]    a shell buffer: external programs, their output as a page;",
		"                 inside it :!command runs ( cd X changes directory )",
		":reload          load the page again (also: r, :e)",
		":prev [n]        n pages back, like B (default 1)",
		":next [n]        n pages forward, like F (default 1)",
		":history         list the visited pages (dd deletes a line there)",
		":removeHistory   clear the whole history (also: rh)",
		":saveHtml <file>  save the source of the page",
		":savePdf <file>   save a tagged PDF of the page",
		":saveDocx <file>  save a Word document of the page",
		":saveEpub <file>  save an EPUB book of the page",
		":saveImage FILE  save the picture under the cursor (also: si)",
		":readImage       read the text in the picture under the cursor (also: T)",
		":display [read|md|html|article]  switch the view; bare it cycles",
		":status          the last status messages as a list (also: sl)",
		":focus [on|off]  in a conversation: show only the conversation or all blocks;",
		"                  bare it toggles",
		":msg <text>      in a conversation: send a message to the agent; writing a",
		"                  comment (i or o on a block) is the usual way",
		"in a conversation: i comments on the block under the cursor, o comments below it;",
		"                 Enter makes a new line, Ctrl+D, Ctrl+Enter or Esc stores the note and",
		"                 sends it at once; Ctrl+C discards. A note that could not go out stays",
		"                 and Ctrl+Enter or Ctrl+J sends it later",
		":s <line>        jump to a line number; bare it shows the position",
		":ls              the buffers as a list (also: buffers)",
		":linklist        all links of the page with numbers (Enter jumps to one)",
		":fields          all input fields with numbers (Enter jumps to one)",
		":b <no|name>     switch to a buffer; :bn and :bp move on",
		":onew <address>  load a page in a new buffer",
		"Shift-Enter      open a link in a new buffer",
		":help            this list (also: h)",
		":quit            quit (also: q)",
		"",
		"Without a file name, saveHtml, savePdf and saveDocx take the title of the page,",
		"saveImage takes the file name from the picture address.",
		"Links are clickable references in the Word document.",
		"Keys: v starts a character selection, V a line selection; s deletes the selection in editable buffers;",
		"/ and ? search, dd deletes a history line, B and F page back and forward,",
		"r reads the next pages of a scan, T reads the text in the picture of the line.",
		"o and O open a line below or above and enter insert in editable buffers;",
		"h/H go to the next/previous heading, l/L to the next/previous list, where the view has them.",
		"",
		"read shows the page as text (default), md as Markdown, html as source.",
		"Jumping (h/H, 1-6, l/L, Tab) and searching apply in every view and find",
		"what is written there - in the source that includes <div and href.",
	}
	items := make([]browser.ListItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, browser.ListItem{Text: r})
	}
	return browser.ListPage("Commands", items)
}

// saveImage writes the picture the cursor stands on. It needs no engine help:
// the page's "[Image: ...]" line carries the absolute address (Line.Image), and
// the bytes come from the same loader the PDF and docx exports use, so cookies
// and User-Agent are the page's own.
func (a *app) saveImage(name string) error {
	row := a.view.CursorRow
	if row < 0 || row >= len(a.page.Lines) {
		a.msg = "no picture here"
		return nil
	}
	src := a.page.Lines[row].Image
	if src == "" {
		a.msg = "no picture here - first move to a line \"[Bild: ...]\""
		return nil
	}
	data, err := loadImage(a.sess.Client(), a.sess.UserAgent(), src)
	if err != nil {
		a.msg = "not saved: " + err.Error()
		return nil
	}
	// A directory as the argument means "into this directory, under the
	// picture's own name": saveName would otherwise glue the suffix onto the
	// path itself and write /tmp/bilddir/.png.
	if dir := strings.TrimSpace(name); dir != "" {
		if st, err := os.Stat(dir); (err == nil && st.IsDir()) || strings.HasSuffix(dir, "/") {
			name = filepath.Join(dir, imageSuggest(src))
		}
	}
	ext := imageExt(src)
	file, err := saveName(name, imageSuggest(src), ext)
	if err != nil {
		a.msg = err.Error()
		return nil
	}
	if err := os.WriteFile(file, data, 0o644); err != nil {
		a.msg = "not saved: " + err.Error()
		return nil
	}
	a.msg = fmt.Sprintf("picture saved: %s (%d bytes)", file, len(data))
	return nil
}

// imageExt is the suffix a picture keeps: taken from its address, and png when
// the address says nothing, which is the common case for generated images.
func imageExt(src string) string {
	if u, err := url.Parse(src); err == nil {
		if e := strings.ToLower(filepath.Ext(u.Path)); e != "" && len(e) <= 5 {
			return e
		}
	}
	return ".png"
}

// imageSuggest is the file name the picture is saved under when none was typed.
func imageSuggest(src string) string {
	base := "image"
	if u, err := url.Parse(src); err == nil {
		if b := filepath.Base(u.Path); b != "" && b != "/" && b != "." {
			base = strings.TrimSuffix(b, filepath.Ext(b))
		}
	}
	return base
}

// loadImage reads the bytes behind an image address: a data: URL carries them,
// a file: URL points at them, and anything else is fetched with the session's
// client, so an embedded picture needs the same cookies the page did.
func loadImage(client *http.Client, userAgent, raw string) ([]byte, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	switch u.Scheme {
	case "data":
		_, data, ok := strings.Cut(u.Opaque, ",")
		if !ok {
			return nil, errors.New("data URL without comma")
		}
		if strings.Contains(u.Opaque, ";base64") {
			return base64.StdEncoding.DecodeString(data)
		}
		return []byte(data), nil
	case "file":
		return os.ReadFile(u.Path)
	case "http", "https":
		req, err := http.NewRequest(http.MethodGet, raw, nil)
		if err != nil {
			return nil, err
		}
		// Wikimedia (and others) answer 403 to a client without a name; the
		// page was fetched with the session's own agent, the picture has to
		// introduce itself the same way.
		if userAgent != "" {
			req.Header.Set("User-Agent", userAgent)
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("image %s: %s", raw, resp.Status)
		}
		return io.ReadAll(io.LimitReader(resp.Body, 20<<20))
	default:
		return nil, fmt.Errorf("image %s: unknown scheme %q", raw, u.Scheme)
	}
}

// pageFonts is what the page asks to be set in, when it can be had: the family
// from its own stylesheet, fetched from Google Fonts and checked. A miss is not
// an error - nil means the bundled set, and the document still looks right.
func (a *app) pageFonts() []webfonts.Family {
	a.fontNote = ""
	name := webfonts.Detect([]byte(a.page.Source()))
	if name == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	g := webfonts.Google{Client: a.sess.Client()}
	fam, err := g.Fetch(ctx, name)
	if err != nil {
		// No reason to fail the save: the bundled set keeps the document
		// readable, and the note says why the page's own font is missing.
		a.fontNote = ", font " + name + " not fetched - took Lora"
		return nil
	}
	lic := "license unknown"
	if len(fam.Faces) > 0 {
		lic = webfonts.NoticeOf(fam.Faces[0]).LicenseName()
	}
	a.fontNote = ", set in " + fam.Name + " (" + lic + ")"
	return webfonts.BookWith(fam)
}

// setDisplay switches the view. The lines come from the view, the cursor stays
// where it was as far as the new view has that line, and the jump index is built
// for the new lines - so h/H, 1-6, l/L and the search keep working, on what is
// now on the screen (suntoad-ra7).
func (a *app) setDisplay(ctx context.Context, d browser.Display) error {
	row := a.view.CursorRow
	cols, _ := a.scr.Size()
	if err := a.page.SetDisplay(d, a.sess, ctx, cols); err != nil {
		a.msg = err.Error()
		return nil
	}
	a.view.Lines = a.page.Runes()
	if len(a.view.Lines) == 0 {
		a.view.Lines = [][]rune{[]rune("")}
	}
	if row < len(a.view.Lines) {
		a.view.CursorRow = row
	} else {
		a.view.CursorRow = 0
	}
	a.view.EnsureBounds()
	a.msg = "view: " + d.String()
	return nil
}
