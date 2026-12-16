package main

// Apple IMAP notes in st: the note list, one opened note and the note editor.
// The format and the conflict-safe write protocol live in internal/mailnotes;
// this file only turns them into buffers, commands and status lines
// (docs/design/imap-notes.md, suntoad-dqh.4).

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gurucoyote/suntoad/internal/browser"
	"github.com/gurucoyote/suntoad/internal/doc"
	"github.com/gurucoyote/suntoad/internal/htmlmd"
	"github.com/gurucoyote/suntoad/internal/mail"
	"github.com/gurucoyote/suntoad/internal/mailnotes"
	"github.com/gurucoyote/suntoad/internal/viewer"
	"github.com/gurucoyote/suntoad/keymap"
)

type noteLevel int

const (
	noteAccounts noteLevel = iota
	noteList
	noteMessage
)

// noteSource is what the notes view needs from the engine: the account and
// envelope list from mail.Source plus the raw IMAP operations for exact UIDs.
// himalaya implements both in one value; tests replace it with a fake.
type noteSource interface {
	mail.Source
	mail.RawMailbox
}

func newNoteSource() noteSource { return &mail.Himalaya{} }

var newNoteSourceFunc = func() noteSource { return newNoteSource() }

type noteRow struct {
	account string
	mailbox string
	uid     uint32
	title   string
	date    time.Time
}

// notePendingSave carries a converted document through the account chooser of
// :saveNote when no account is known yet.
type notePendingSave struct {
	src      noteSource
	mailbox  string
	doc      mailnotes.DocumentNote
	markdown string
	summary  string
}

type noteView struct {
	src     noteSource
	account string
	mailbox string
	level   noteLevel
	rows    map[int]noteRow
	notes   []noteRow
	page    *browser.Page
	opened  *mailnotes.OpenedNote
	// listRow is the cursor row before a note opened, so back lands there.
	listRow int
	// dArmedAt is the first d of dd.
	dArmedAt time.Time
	// pickAction is "notes" or "save" while the account list chooses one.
	pickAction  string
	pickMailbox string
	pending     *notePendingSave
}

type noteCompose struct {
	account string
	mailbox string
	src     noteSource
	opened  *mailnotes.OpenedNote
	summary string
}

func newNoteView() *noteView { return &noteView{src: newNoteSourceFunc()} }

func (a *app) noteHere() *noteView {
	if len(a.bufs) == 0 || a.cur >= len(a.bufs) || a.bufs[a.cur] == nil {
		return nil
	}
	nv := a.bufs[a.cur].note
	if nv == nil || nv.page != a.page {
		return nil
	}
	return nv
}

func (a *app) noteComposeHere() *noteCompose {
	if len(a.bufs) == 0 || a.cur >= len(a.bufs) || a.bufs[a.cur] == nil {
		return nil
	}
	return a.bufs[a.cur].noteCompose
}

// currentIMAPAccount is the account the view in front already works with, if
// any. Mail and notes share the same account names.
func (a *app) currentIMAPAccount() string {
	if nv := a.noteHere(); nv != nil && nv.account != "" {
		return nv.account
	}
	if mv := a.mailHere(); mv != nil && mv.account != "" {
		return mv.account
	}
	return ""
}

// notesCommand runs ":notes [account [mailbox]]". Without an account the
// current one is used, otherwise the account list chooses one. The default
// mailbox is Notes; no mailbox is created.
func (a *app) notesCommand(ctx context.Context, rest string) error {
	fields := strings.Fields(rest)
	if len(fields) > 2 {
		a.msg = "usage: :notes [account [mailbox]]"
		return nil
	}
	account, mailbox := "", "Notes"
	if len(fields) >= 1 {
		account = fields[0]
	}
	if len(fields) >= 2 {
		mailbox = fields[1]
	}
	if account == "" {
		account = a.currentIMAPAccount()
	}
	nv := a.noteHere()
	if nv == nil {
		nv = newNoteView()
	}
	if account == "" {
		nv.pickAction = "notes"
		nv.pickMailbox = mailbox
		return a.noteAccounts(ctx, nv)
	}
	nv.pickMailbox = mailbox
	return a.notesLoad(ctx, nv, account, mailbox, 0)
}

// saveNoteCommand runs ":saveNote [account [mailbox]]": convert the page in
// front, an active selection, a mail message or an open note and open a note
// compose buffer for it. Without an account the chooser opens in its own
// buffer, so the document stays untouched behind it.
func (a *app) saveNoteCommand(ctx context.Context, rest string) error {
	fields := strings.Fields(rest)
	if len(fields) > 2 {
		a.msg = "usage: :saveNote [account [mailbox]]"
		return nil
	}
	account, mailbox := "", "Notes"
	if len(fields) >= 1 {
		account = fields[0]
	}
	if len(fields) >= 2 {
		mailbox = fields[1]
	}
	dn, markdown, summary, err := a.noteDocumentFromFront()
	if err != nil {
		a.msg = err.Error()
		return err
	}
	if account == "" {
		account = a.currentIMAPAccount()
	}
	src := newNoteSourceFunc()
	if nv := a.noteHere(); nv != nil && nv.src != nil {
		src = nv.src
	}
	if account != "" {
		return a.startNoteCompose(ctx, src, account, mailbox, dn.Title, markdown, nil, summary)
	}
	nv := newNoteView()
	nv.src = src
	nv.pickAction = "save"
	nv.pickMailbox = mailbox
	nv.pending = &notePendingSave{
		src:      src,
		mailbox:  mailbox,
		doc:      dn,
		markdown: markdown,
		summary:  summary,
	}
	a.saveBuffer()
	b := &buffer{page: &browser.Page{}, name: "Notes: choose account", note: nv}
	a.bufs = append(a.bufs, b)
	a.cur = len(a.bufs) - 1
	a.hist, a.fwd = nil, nil
	a.setPage(b.page)
	return a.noteAccounts(ctx, nv)
}

// noteDocumentFromFront chooses what :saveNote converts: an active selection
// first, then an open mail message or note, then the page's own source. Built
// pages without a message (lists, help, history) only work with a selection.
func (a *app) noteDocumentFromFront() (mailnotes.DocumentNote, string, string, error) {
	if a.page == nil {
		return mailnotes.DocumentNote{}, "", "", errors.New("no page in front")
	}
	if a.view.SelectMode != viewer.SelNone {
		sel := strings.TrimRight(a.view.SelectionText(), "\n")
		if strings.TrimSpace(sel) == "" {
			return mailnotes.DocumentNote{}, "", "", errors.New("the selection is empty")
		}
		title := selectionNoteTitle(sel, a.page)
		a.view.ClearSelection()
		dn, err := mailnotes.FromDocument(doc.Document{Title: title}, sel, "")
		if err != nil {
			return mailnotes.DocumentNote{}, "", "", err
		}
		lines := len(strings.Split(sel, "\n"))
		return dn, htmlmd.Convert(dn.HTML), fmt.Sprintf("%d selected line(s)", lines), nil
	}
	if mv := a.mailHere(); mv != nil && mv.level == mailMessage && mv.msg != nil {
		msg := mv.msg
		subject := messageSubject(msg)
		if strings.TrimSpace(subject) == "" {
			subject = "(no subject)"
		}
		d := doc.Document{Title: subject, Base: a.page.BaseURL()}
		text := msg.Text
		if strings.TrimSpace(msg.HTML) != "" {
			d.HTML = []byte(msg.HTML)
			if strings.TrimSpace(text) == "" {
				text = htmlmd.Convert(msg.HTML)
			}
		}
		dn, err := mailnotes.FromDocument(d, text, "")
		if err != nil {
			return mailnotes.DocumentNote{}, "", "", err
		}
		markdown := htmlmd.Convert(dn.HTML)
		if header := mailNoteHeaderText(msg); header != "" {
			if strings.TrimSpace(markdown) != "" {
				markdown = header + "\n\n" + markdown
			} else {
				markdown = header
			}
		}
		return dn, markdown, documentNoteSummary(dn), nil
	}
	if nv := a.noteHere(); nv != nil && nv.level == noteMessage && nv.opened != nil && nv.opened.Note != nil {
		note := nv.opened.Note
		d := doc.Document{HTML: []byte(note.HTML), Title: note.Title}
		dn, err := mailnotes.FromDocument(d, "", "")
		if err != nil {
			return mailnotes.DocumentNote{}, "", "", err
		}
		return dn, htmlmd.Convert(dn.HTML), documentNoteSummary(dn), nil
	}
	if strings.TrimSpace(a.page.Source()) == "" {
		return mailnotes.DocumentNote{}, "", "", errors.New("this page has no source to put into a note")
	}
	filename := ""
	if path := localPath(a.page.URL); path != "" {
		filename = filepath.Base(path)
	}
	dn, err := mailnotes.FromDocument(doc.Document{
		HTML:  []byte(a.page.Source()),
		Base:  a.page.BaseURL(),
		Title: a.page.Title,
	}, pageVisibleText(a.page), filename)
	if err != nil {
		return mailnotes.DocumentNote{}, "", "", err
	}
	return dn, htmlmd.Convert(dn.HTML), documentNoteSummary(dn), nil
}

func selectionNoteTitle(sel string, p *browser.Page) string {
	title := ""
	if p != nil {
		title = strings.TrimSpace(p.Title)
	}
	if title == "" {
		for _, line := range strings.Split(sel, "\n") {
			if t := strings.TrimSpace(line); t != "" {
				title = t
				break
			}
		}
	}
	title = strings.Join(strings.Fields(title), " ")
	if title == "" {
		title = "selection"
	}
	return title
}

func mailNoteHeaderText(msg *mail.Message) string {
	if msg == nil {
		return ""
	}
	h := msg.Headers
	if len(h.From) == 0 {
		h.From = msg.Envelope.From
	}
	if len(h.To) == 0 {
		h.To = msg.Envelope.To
	}
	lines := make([]string, 0, 5)
	if s := joinAddresses(h.From); s != "" {
		lines = append(lines, "From: "+s)
	}
	if s := joinAddresses(h.To); s != "" {
		lines = append(lines, "To: "+s)
	}
	if s := joinAddresses(h.Cc); s != "" {
		lines = append(lines, "Cc: "+s)
	}
	if !h.Date.IsZero() || !msg.Envelope.Date.IsZero() {
		d := h.Date
		if d.IsZero() {
			d = msg.Envelope.Date
		}
		lines = append(lines, "Date: "+d.Local().Format("2006-01-02 15:04"))
	}
	if attachments := messageAttachments(msg); len(attachments) > 0 {
		lines = append(lines, fmt.Sprintf("Attachments: %d", len(attachments)))
	}
	return strings.Join(lines, "\n\n")
}

func pageVisibleText(p *browser.Page) string {
	if p == nil {
		return ""
	}
	var b strings.Builder
	for i, l := range p.Lines {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(l.Text)
	}
	return b.String()
}

func documentNoteSummary(n mailnotes.DocumentNote) string {
	parts := make([]string, 0, 3)
	if n.Tables > 0 {
		parts = append(parts, fmt.Sprintf("%d table(s) flattened to text", n.Tables))
	}
	if n.Images > 0 {
		parts = append(parts, fmt.Sprintf("%d image(s) kept as alt text and address", n.Images))
	}
	if n.UsedTextFallback {
		parts = append(parts, "used text fallback")
	}
	return strings.Join(parts, ", ")
}

// noteAccounts lists the configured accounts as a chooser for :notes or
// :saveNote.
func (a *app) noteAccounts(ctx context.Context, nv *noteView) error {
	accs, err := nv.src.Accounts(ctx)
	if err != nil {
		a.msg = err.Error()
		return err
	}
	states := accountStates(ctx, nv.src, accs)
	rows := make([]string, 0, len(accs))
	targets := make([]noteRow, 0, len(accs))
	for _, acc := range accs {
		text := fmt.Sprintf("%s  [%s]", acc.Name, strings.Join(acc.Backends, ", "))
		if st, ok := states[acc.Name]; ok && !st.active {
			reason := st.reason
			if reason == "" {
				reason = "check failed"
			}
			text += "  (inactive: " + reason + ")"
		}
		rows = append(rows, text)
		targets = append(targets, noteRow{account: acc.Name})
	}
	nv.level = noteAccounts
	nv.account = ""
	nv.mailbox = ""
	nv.opened = nil
	nv.rows = make(map[int]noteRow, len(targets))
	title := "Notes: choose account"
	status := fmt.Sprintf("%d accounts - Enter chooses the account, q cancels", len(accs))
	a.showNote(nv, title, "notes:accounts", rows, targets, status)
	return nil
}

func (a *app) notesLoad(ctx context.Context, nv *noteView, account, mailbox string, selectUID uint32) error {
	page, err := nv.src.Envelopes(ctx, account, mail.ListOptions{
		Mailbox:  mailbox,
		PageSize: 200,
	})
	if err != nil {
		a.msg = err.Error()
		return err
	}
	nv.account, nv.mailbox = account, mailbox
	nv.pickMailbox = mailbox
	nv.level = noteList
	nv.opened = nil
	nv.notes = make([]noteRow, 0, len(page.Envelopes))
	for _, env := range page.Envelopes {
		uid64, err := strconv.ParseUint(strings.TrimSpace(env.ID), 10, 32)
		if err != nil || uid64 == 0 {
			continue
		}
		title := env.Subject
		if strings.TrimSpace(title) == "" {
			title = "(no title)"
		}
		nv.notes = append(nv.notes, noteRow{
			account: account,
			mailbox: mailbox,
			uid:     uint32(uid64),
			title:   title,
			date:    env.Date,
		})
	}
	a.renderNotes(nv)
	if selectUID != 0 {
		a.selectNoteUID(nv, selectUID)
	}
	return nil
}

func noteListLine(r noteRow, n int) string {
	when := "????-??-??"
	if !r.date.IsZero() {
		when = r.date.Local().Format("2006-01-02 15:04")
	}
	return fmt.Sprintf("%2d  %s  %s", n, r.title, when)
}

func (a *app) renderNotes(nv *noteView) {
	rows := make([]string, 0, len(nv.notes))
	targets := make([]noteRow, 0, len(nv.notes))
	for i, r := range nv.notes {
		rows = append(rows, noteListLine(r, i+1))
		targets = append(targets, r)
	}
	msg := fmt.Sprintf("%d notes - Enter reads, :new, dd delete, :reload, q accounts", len(nv.notes))
	title := "Notes: " + nv.mailbox + " (" + nv.account + ")"
	a.showNote(nv, title, "notes:list:"+nv.account+":"+nv.mailbox, rows, targets, msg)
}

// showNote lays the note rows out like showMail: one heading, wrapped rows,
// every line of a row pointing at the same target.
func (a *app) showNote(nv *noteView, heading, url string, rows []string, targets []noteRow, msg string) {
	cols := a.pageWidth()
	lines := []browser.Line{{Text: heading, Heading: 1}}
	mapping := make(map[int]noteRow, len(targets))
	if len(rows) == 0 {
		lines = append(lines, browser.Line{Text: "(empty)", Field: -1})
	}
	for i, text := range rows {
		for _, w := range wrap(text, cols) {
			if i < len(targets) {
				mapping[len(lines)] = targets[i]
			}
			lines = append(lines, browser.Line{Text: w, Field: -1})
		}
	}
	p := browser.BuiltPage(heading, lines)
	p.URL = url
	nv.rows = mapping
	nv.page = p
	if len(a.bufs) > 0 && a.cur < len(a.bufs) {
		a.bufs[a.cur].note = nv
	}
	a.setPage(p)
	a.msg = msg
	if len(lines) > 1 {
		a.view.CursorRow = 1
		a.view.EnsureBounds()
	}
}

func (a *app) selectNoteUID(nv *noteView, uid uint32) bool {
	for row := 0; row < len(a.view.Lines); row++ {
		if r, ok := nv.rows[row]; ok && r.uid == uid {
			a.view.CursorRow = row
			a.view.EnsureBounds()
			return true
		}
	}
	return false
}

func (a *app) noteSelectedRow(nv *noteView) (noteRow, bool) {
	switch nv.level {
	case noteList:
		row, ok := nv.rows[a.view.CursorRow]
		if ok && row.uid != 0 {
			return row, true
		}
	case noteMessage:
		if nv.opened != nil && nv.opened.Note != nil {
			return noteRow{
				account: nv.opened.Account,
				mailbox: nv.opened.Mailbox,
				uid:     nv.opened.UID,
				title:   nv.opened.Note.Title,
			}, true
		}
	}
	return noteRow{}, false
}

// noteEnter is Enter in a notes page: on the account list it chooses the
// account, on the list it opens a note, and in an open note links work like
// on any page.
func (a *app) noteEnter(ctx context.Context, nv *noteView) error {
	if nv.level == noteMessage {
		if l := a.currentLink(); l != nil {
			if err := a.open(ctx, l.Href); err != nil {
				a.msg = err.Error()
			}
			return nil
		}
	}
	row, ok := nv.rows[a.view.CursorRow]
	if !ok {
		a.msg = "no entry on this line"
		return nil
	}
	switch nv.level {
	case noteAccounts:
		return a.notePickAccount(ctx, nv, row)
	case noteList:
		nv.listRow = a.view.CursorRow
		return a.noteRead(ctx, nv, row.account, row.mailbox, row.uid)
	}
	return nil
}

func (a *app) notePickAccount(ctx context.Context, nv *noteView, row noteRow) error {
	if nv.pending != nil {
		pending := nv.pending
		nv.pending = nil
		// The chooser had its own buffer; close it before opening the compose
		// buffer on top of the document.
		a.endEditSilently()
		if len(a.bufs) > 1 && a.bufs[a.cur] != nil && a.bufs[a.cur].note == nv {
			i := a.cur
			a.bufs = append(a.bufs[:i], a.bufs[i+1:]...)
			if i >= len(a.bufs) {
				i = len(a.bufs) - 1
			}
			a.restoreBuffer(i)
		}
		return a.startNoteCompose(ctx, pending.src, row.account, pending.mailbox,
			pending.doc.Title, pending.markdown, nil, pending.summary)
	}
	nv.account = row.account
	nv.pickAction = ""
	return a.notesLoad(ctx, nv, row.account, nv.pickMailbox, 0)
}

// noteRead fetches one note raw, parses it and shows title, date and body.
func (a *app) noteRead(ctx context.Context, nv *noteView, account, mailbox string, uid uint32) error {
	opened, err := mailnotes.Open(ctx, nv.src, account, mailbox, uid)
	if err != nil {
		a.msg = err.Error()
		return err
	}
	nv.account, nv.mailbox = account, mailbox
	nv.opened = opened
	nv.level = noteMessage
	a.renderNoteMessage(ctx, nv)
	return nil
}

func (a *app) renderNoteMessage(ctx context.Context, nv *noteView) {
	note := nv.opened.Note
	title := note.Title
	if strings.TrimSpace(title) == "" {
		title = "(no title)"
	}
	cols := a.pageWidth()
	lines := []browser.Line{{Text: title, Heading: 1}}
	addLine := func(text string) {
		for _, w := range wrap(text, cols) {
			lines = append(lines, browser.Line{Text: w, Field: -1})
		}
	}
	if strings.TrimSpace(note.Created) != "" {
		addLine("Date: " + note.Created)
	}
	bodyLines := a.mailBodyLines(ctx, title, note.HTML, "", cols)
	lines = append(lines, browser.Line{Text: "", Field: -1})
	if len(bodyLines) == 0 {
		addLine("(no text body)")
	} else {
		lines = append(lines, bodyLines...)
	}
	heading := "Note: " + title
	p := browser.BuiltPage(heading, lines)
	p.URL = "note:message:" + nv.account + ":" + nv.mailbox + ":" + strconv.FormatUint(uint64(nv.opened.UID), 10)
	nv.page = p
	nv.rows = nil
	if len(a.bufs) > 0 && a.cur < len(a.bufs) {
		a.bufs[a.cur].note = nv
	}
	a.setPage(p)
	if len(lines) > 1 {
		a.view.CursorRow = 1
		a.view.EnsureBounds()
	}
	hint := "note - :note-edit, dd delete, q back"
	if edit := note.Editability(); !edit.Editable {
		reason := edit.Reason
		if reason == "" {
			reason = "not editable"
		}
		hint = "note read-only: " + reason + " - dd delete, q back"
	}
	a.msg = hint
}

func (a *app) noteBackToNotes(ctx context.Context, nv *noteView) error {
	nv.opened = nil
	nv.level = noteList
	a.renderNotes(nv)
	if nv.listRow > 0 && nv.listRow < len(a.view.Lines) {
		a.view.CursorRow = nv.listRow
		a.view.EnsureBounds()
	}
	return nil
}

// noteUp is b, B and q in the notes view, mirroring mailUp.
func (a *app) noteUp(ctx context.Context, nv *noteView) error {
	switch nv.level {
	case noteMessage:
		return a.noteBackToNotes(ctx, nv)
	case noteList:
		return a.noteAccounts(ctx, nv)
	case noteAccounts:
		if nv.pending != nil {
			nv.pending = nil
			if len(a.bufs) > 1 && a.bufs[a.cur] != nil && a.bufs[a.cur].note == nv {
				i := a.cur
				a.bufs = append(a.bufs[:i], a.bufs[i+1:]...)
				if i >= len(a.bufs) {
					i = len(a.bufs) - 1
				}
				a.restoreBuffer(i)
				a.msg = "save note cancelled"
				return nil
			}
		}
		a.noteClose()
	}
	return nil
}

func (a *app) noteReload(ctx context.Context, nv *noteView) error {
	switch nv.level {
	case noteAccounts:
		return a.noteAccounts(ctx, nv)
	case noteList:
		uid := uint32(0)
		if row, ok := nv.rows[a.view.CursorRow]; ok {
			uid = row.uid
		}
		return a.notesLoad(ctx, nv, nv.account, nv.mailbox, uid)
	case noteMessage:
		if nv.opened != nil {
			return a.noteRead(ctx, nv, nv.account, nv.mailbox, nv.opened.UID)
		}
	}
	return nil
}

func (a *app) noteClose() {
	if len(a.bufs) <= 1 {
		a.msg = "last buffer - :q quits st"
		return
	}
	i := a.cur
	a.bufs = append(a.bufs[:i], a.bufs[i+1:]...)
	if i >= len(a.bufs) {
		i = len(a.bufs) - 1
	}
	a.restoreBuffer(i)
	a.msg = "notes closed - " + a.msg
}

// noteNew starts a new note compose buffer in the account and mailbox in view.
func (a *app) noteNew(ctx context.Context, nv *noteView) error {
	if nv.account == "" {
		a.msg = "no account selected - open :notes first"
		return nil
	}
	return a.startNoteCompose(ctx, nv.src, nv.account, nv.mailbox, "", "", nil, "")
}

// startNoteCompose opens the note editor buffer: Title line, blank line, then
// Markdown body. opened is nil for a new note and the baseline for an edit.
func (a *app) startNoteCompose(ctx context.Context, src noteSource, account, mailbox, title, markdown string, opened *mailnotes.OpenedNote, summary string) error {
	if src == nil {
		src = newNoteSourceFunc()
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Title: %s\n\n", title)
	b.WriteString(strings.TrimRight(markdown, "\n"))
	text := b.String()
	var lines []string
	if strings.TrimSpace(markdown) == "" {
		lines = []string{"Title: " + title, "", ""}
	} else {
		lines = strings.Split(text, "\n")
	}
	if len(lines) == 0 {
		lines = []string{"Title: ", "", ""}
	}
	ends := make([]string, len(lines))
	pageLines := make([]browser.Line, len(lines))
	for i, l := range lines {
		ends[i] = "\n"
		pageLines[i] = browser.Line{Text: l, Field: -1}
	}
	pageTitle := "note: new"
	if opened != nil {
		pageTitle = "note: edit"
	}
	page := &browser.Page{Title: pageTitle, Lines: pageLines, Src: &browser.Source{Lines: lines, Ends: ends}, Built: true}
	page.URL = "note:compose"
	a.saveBuffer()
	buf := &buffer{page: page, name: pageTitle, noteCompose: &noteCompose{
		account: account,
		mailbox: mailbox,
		src:     src,
		opened:  opened,
		summary: summary,
	}}
	a.bufs = append(a.bufs, buf)
	a.cur = len(a.bufs) - 1
	a.hist, a.fwd = nil, nil
	a.setPage(page)
	a.startEdit()
	if a.edit != nil {
		// Start at the end of the Title line, so the title can be changed at once.
		a.edit.ed.SetCursor(0, len([]rune("Title: "))+len([]rune(title)))
		a.drawEditView()
	}
	msg := "note: edit, :w saves, Esc ends insert"
	if summary != "" {
		msg += " - " + summary
	}
	a.msg = msg
	return nil
}

// noteComposeText reads the note buffer even after its editor was closed: the
// source page behind the source view keeps the lines.
func (a *app) noteComposeText(b *buffer) string {
	if a.edit != nil {
		return a.edit.ed.Text()
	}
	if doc := a.sourceDoc(); doc != nil && doc.Src != nil {
		return strings.Join(doc.Src.Lines, "\n")
	}
	return composeText(b, nil)
}

func parseNoteCompose(text string) (title, markdown string, err error) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	head, body, _ := strings.Cut(text, "\n\n")
	lines := strings.Split(head, "\n")
	for len(lines) > 1 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) > 1 {
		return "", "", errors.New("note editor: only a Title line belongs before the blank line")
	}
	first := ""
	if len(lines) > 0 {
		first = lines[0]
	}
	key, val, ok := strings.Cut(first, ":")
	if !ok || !strings.EqualFold(strings.TrimSpace(key), "title") {
		return "", "", errors.New("note editor: first line must be Title: <title>")
	}
	title = strings.TrimSpace(val)
	if title == "" {
		return "", "", errors.New("note editor: title must not be empty")
	}
	markdown = strings.TrimRight(body, "\n")
	return title, markdown, nil
}

// noteComposeSavePrompt is bare :w in a note buffer: parse, show account,
// mailbox and title, and wait for y.
func (a *app) noteComposeSavePrompt(ctx context.Context) error {
	if len(a.bufs) == 0 || a.cur >= len(a.bufs) {
		return nil
	}
	b := a.bufs[a.cur]
	nc := b.noteCompose
	if nc == nil {
		return nil
	}
	title, markdown, err := parseNoteCompose(a.noteComposeText(b))
	if err != nil {
		a.msg = err.Error()
		return err
	}
	action := "save new note"
	if nc.opened != nil {
		action = "replace note"
	}
	msg := fmt.Sprintf("%s %q in %s/%s? y saves, any other key cancels", action, title, nc.account, nc.mailbox)
	if nc.summary != "" {
		msg += " - " + nc.summary
	}
	a.msg = msg
	a.confirm = func(k keymap.Key) {
		if k.Code == keymap.KeyRune && (k.Rune == 'y' || k.Rune == 'Y') {
			a.noteComposeSaveNow(a.curCtx, b, title, markdown)
			return
		}
		a.msg = "save cancelled"
	}
	return nil
}

func (a *app) noteComposeSaveNow(ctx context.Context, b *buffer, title, markdown string) {
	if ctx == nil {
		ctx = context.Background()
	}
	nc := b.noteCompose
	if nc == nil {
		a.msg = "no note buffer"
		return
	}
	if nc.opened != nil {
		res, err := mailnotes.Replace(ctx, nc.src, nc.opened, title, markdown)
		if err != nil {
			a.msg = noteWriteError(err)
			return
		}
		a.finishNoteCompose(ctx, b, title, nc.opened.UID, res.NewUID)
		a.msg = fmt.Sprintf("note replaced: UID %d -> UID %d in %s/%s: %q", nc.opened.UID, res.NewUID, nc.account, nc.mailbox, title)
		return
	}
	html, err := mailnotes.HTMLFromMarkdown(markdown)
	if err != nil {
		a.msg = err.Error()
		return
	}
	from, err := nc.src.Sender(ctx, nc.account)
	if err != nil {
		a.msg = err.Error()
		return
	}
	res, err := mailnotes.Create(ctx, nc.src, nc.account, nc.mailbox, title, joinAddresses([]mail.Address{from}), html)
	if err != nil {
		a.msg = noteWriteError(err)
		return
	}
	a.finishNoteCompose(ctx, b, title, 0, res.UID)
	a.msg = fmt.Sprintf("note saved: UID %d in %s/%s: %q", res.UID, nc.account, nc.mailbox, title)
}

func noteWriteError(err error) string {
	if errors.Is(err, mailnotes.ErrConflict) {
		return "conflict: " + err.Error() + " - buffer kept, :reload reads the current version"
	}
	return err.Error()
}

// finishNoteCompose closes the note buffer and updates the notes view behind
// it: the row keeps its place and carries the new UID.
func (a *app) finishNoteCompose(ctx context.Context, b *buffer, title string, oldUID, newUID uint32) {
	a.endEditSilently()
	idx := -1
	for i, x := range a.bufs {
		if x == b {
			idx = i
			break
		}
	}
	if idx >= 0 && len(a.bufs) > 1 {
		a.bufs = append(a.bufs[:idx], a.bufs[idx+1:]...)
		if idx >= len(a.bufs) {
			idx = len(a.bufs) - 1
		}
		a.restoreBuffer(idx)
	}
	nv := a.noteHere()
	if nv == nil {
		return
	}
	if oldUID != 0 {
		for i := range nv.notes {
			if nv.notes[i].uid == oldUID {
				nv.notes[i].uid = newUID
				nv.notes[i].title = title
				nv.notes[i].date = time.Now()
				break
			}
		}
	}
	switch nv.level {
	case noteList:
		if oldUID == 0 {
			nv.notes = append([]noteRow{{
				account: nv.account,
				mailbox: nv.mailbox,
				uid:     newUID,
				title:   title,
				date:    time.Now(),
			}}, nv.notes...)
		}
		a.renderNotes(nv)
		a.selectNoteUID(nv, newUID)
	case noteMessage:
		if err := a.noteRead(ctx, nv, nv.account, nv.mailbox, newUID); err != nil {
			a.msg = err.Error()
		}
	}
}

// noteEdit opens the editor for the note in front, unless Editability refuses
// it. A read-only note never gets an editor buffer.
func (a *app) noteEdit(ctx context.Context, nv *noteView) error {
	if nv.level != noteMessage || nv.opened == nil {
		a.msg = ":note-edit needs an open note"
		return nil
	}
	edit := nv.opened.Note.Editability()
	if !edit.Editable {
		reason := edit.Reason
		if reason == "" {
			reason = "not editable"
		}
		a.msg = "note read-only: " + reason
		return nil
	}
	return a.startNoteCompose(ctx, nv.src, nv.account, nv.mailbox, nv.opened.Note.Title, edit.Markdown, nv.opened, "")
}

// noteKey handles the direct keys of a note compose buffer (q closes it in
// normal mode, with a question when text changed) and the notes view: dd
// deletes the note under the cursor (or the open note) after asking once.
func (a *app) noteKey(k keymap.Key) bool {
	if a.noteComposeHere() != nil {
		if k.Code == keymap.KeyRune && k.Mod == keymap.ModNone && k.Rune == 'q' {
			a.noteComposeQuit()
			return true
		}
		return false
	}
	nv := a.noteHere()
	if nv == nil {
		return false
	}
	if k.Code != keymap.KeyRune || k.Mod != keymap.ModNone {
		return false
	}
	if k.Rune == 'd' && (nv.level == noteList || nv.level == noteMessage) {
		return a.noteDeleteKey(a.curCtx, nv)
	}
	return false
}

func (a *app) noteComposeQuit() {
	if a.edit != nil && a.edit.dirty {
		a.msg = "unsaved note - y discards and closes, any other key keeps editing"
		a.confirm = func(k keymap.Key) {
			if k.Code == keymap.KeyRune && (k.Rune == 'y' || k.Rune == 'Y') {
				a.noteComposeCloseNow()
				return
			}
			a.msg = "kept editing the note"
		}
		return
	}
	a.noteComposeCloseNow()
}

func (a *app) noteComposeCloseNow() {
	if a.noteComposeHere() == nil {
		return
	}
	a.endEditSilently()
	i := a.cur
	if len(a.bufs) <= 1 {
		a.msg = "last buffer - :q quits st"
		return
	}
	a.bufs = append(a.bufs[:i], a.bufs[i+1:]...)
	if i >= len(a.bufs) {
		i = len(a.bufs) - 1
	}
	a.restoreBuffer(i)
	a.msg = "note closed - " + a.msg
}

func (a *app) noteDeleteKey(ctx context.Context, nv *noteView) bool {
	row, ok := a.noteSelectedRow(nv)
	if !ok {
		a.msg = "no note selected"
		return true
	}
	if nv.dArmedAt.IsZero() || time.Since(nv.dArmedAt) > 2*time.Second {
		nv.dArmedAt = time.Now()
		a.msg = fmt.Sprintf("press d again to delete %q", row.title)
		return true
	}
	nv.dArmedAt = time.Time{}
	if err := a.noteDeleteNow(ctx, nv, row); err != nil {
		a.msg = err.Error()
	}
	return true
}

func (a *app) noteDeleteNow(ctx context.Context, nv *noteView, row noteRow) error {
	if ctx == nil {
		ctx = context.Background()
	}
	opened, err := mailnotes.Open(ctx, nv.src, row.account, row.mailbox, row.uid)
	if err != nil {
		return err
	}
	if err := mailnotes.Delete(ctx, nv.src, opened); err != nil {
		return err
	}
	idx := -1
	for i, n := range nv.notes {
		if n.uid == row.uid && n.account == row.account && n.mailbox == row.mailbox {
			idx = i
			break
		}
	}
	if idx >= 0 {
		nv.notes = append(nv.notes[:idx], nv.notes[idx+1:]...)
	}
	nv.opened = nil
	nv.level = noteList
	a.renderNotes(nv)
	if idx < 0 {
		idx = 0
	}
	if len(nv.notes) > 0 {
		if idx >= len(nv.notes) {
			idx = len(nv.notes) - 1
		}
		row := nv.notes[idx]
		a.selectNoteUID(nv, row.uid)
	}
	a.msg = fmt.Sprintf("note deleted: UID %d", row.uid)
	return nil
}
