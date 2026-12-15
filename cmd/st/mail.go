package main

// The mail view: accounts, mailboxes and the envelope list of a mailbox, as
// pages of a buffer. The engine is behind internal/mail (himalaya); this file
// only lays the answers out as lines and maps a row to what Enter does
// (docs/design/mail-ansicht.md, suntoad-eb6).

import (
	"context"
	"fmt"
	"strings"

	"github.com/gurucoyote/suntoad/internal/browser"
	"github.com/gurucoyote/suntoad/internal/mail"
)

type mailLevel int

const (
	mailAccounts mailLevel = iota
	mailMailboxes
	mailEnvelopes
)

// mailRow is what Enter does on the line under the cursor: the account, the
// mailbox and (for an envelope) the message id.
type mailRow struct {
	account string
	mailbox string
	id      string
}

// mailView is the state of the mail page in front: which account and mailbox
// the rows belong to and which level is shown (suntoad-eb6).
type mailView struct {
	src     mail.Source
	account string
	mailbox string
	level   mailLevel
	rows    map[int]mailRow
	// page is the page this view built; it ties the view to the buffer page.
	page *browser.Page
}

// pageSize is how many envelopes one list asks for.
const mailPageSize = 50

// mailHere returns the mail view of the page in front, or nil when the page is
// not a mail page.
func (a *app) mailHere() *mailView {
	if len(a.bufs) == 0 || a.cur >= len(a.bufs) || a.bufs[a.cur] == nil {
		return nil
	}
	mv := a.bufs[a.cur].mail
	if mv == nil || mv.page != a.page {
		return nil
	}
	return mv
}

func newMailView() *mailView {
	return &mailView{src: newMailSource()}
}

// newMailSource is the engine a fresh mail view talks to; tests replace it.
var newMailSource = func() mail.Source { return &mail.Himalaya{} }

// mailCommand runs ":mail [account]": without an account the list of
// configured accounts, with one the mailboxes of that account.
func (a *app) mailCommand(ctx context.Context, rest string) error {
	mv := a.mailHere()
	if mv == nil {
		mv = newMailView()
	}
	if fields := strings.Fields(rest); len(fields) == 0 {
		return a.mailAccounts(ctx, mv)
	} else if len(fields) == 1 {
		return a.mailMailboxes(ctx, mv, fields[0])
	} else {
		return a.mailEnvelopes(ctx, mv, fields[0], fields[1])
	}
}

// mboxCommand runs ":mbox <mailbox>" in the account the mail view carries;
// ":mbox <account> <mailbox>" names both.
func (a *app) mboxCommand(ctx context.Context, rest string) error {
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		a.msg = ":mbox needs a mailbox - :mbox INBOX"
		return nil
	}
	mv := a.mailHere()
	if mv == nil {
		mv = newMailView()
		// Without a mail view in front, look up which account is default.
		accs, err := mv.src.Accounts(ctx)
		if err != nil {
			return err
		}
		for _, acc := range accs {
			if acc.Default {
				mv.account = acc.Name
				break
			}
		}
		if mv.account == "" && len(accs) > 0 {
			mv.account = accs[0].Name
		}
	}
	account, mailbox := mv.account, fields[0]
	if len(fields) >= 2 {
		account, mailbox = fields[0], fields[1]
	}
	if account == "" {
		a.msg = "no mail account - :mail lists them"
		return nil
	}
	return a.mailEnvelopes(ctx, mv, account, mailbox)
}

// mailAccounts lists the configured accounts as a page. Enter on a row shows
// its mailboxes.
func (a *app) mailAccounts(ctx context.Context, mv *mailView) error {
	accs, err := mv.src.Accounts(ctx)
	if err != nil {
		a.msg = err.Error()
		return err
	}
	rows := make([]string, 0, len(accs))
	targets := make([]mailRow, 0, len(accs))
	for _, acc := range accs {
		mark := " "
		if acc.Default {
			mark = "*"
		}
		text := fmt.Sprintf("%s %s  [%s]", mark, acc.Name, strings.Join(acc.Backends, ", "))
		if len(acc.NotBuilt) > 0 {
			text += "  (not built: " + strings.Join(acc.NotBuilt, ", ") + ")"
		}
		rows = append(rows, text)
		targets = append(targets, mailRow{account: acc.Name})
	}
	mv.level = mailAccounts
	mv.account = ""
	mv.mailbox = ""
	a.showMail(mv, "Mail: accounts", "mail:accounts", rows, targets,
		fmt.Sprintf("%d accounts - Enter shows the mailboxes", len(accs)))
	return nil
}

// mailMailboxes lists the folders of one account.
func (a *app) mailMailboxes(ctx context.Context, mv *mailView, account string) error {
	boxes, err := mv.src.Mailboxes(ctx, account)
	if err != nil {
		a.msg = err.Error()
		return err
	}
	rows := make([]string, 0, len(boxes))
	targets := make([]mailRow, 0, len(boxes))
	for _, box := range boxes {
		text := box.Name
		if box.Role != "" && box.Role != box.Name {
			text += "  [" + box.Role + "]"
		}
		if box.Total > 0 || box.Unread > 0 {
			text += fmt.Sprintf("  %d unread, %d total", box.Unread, box.Total)
		}
		rows = append(rows, text)
		targets = append(targets, mailRow{account: account, mailbox: box.ID})
	}
	mv.level = mailMailboxes
	mv.account = account
	mv.mailbox = ""
	a.showMail(mv, "Mail: mailboxes of "+account, "mail:mailboxes:"+account, rows, targets,
		fmt.Sprintf("%d mailboxes - Enter lists the envelopes", len(boxes)))
	return nil
}

// mailEnvelopes lists one page of a mailbox.
func (a *app) mailEnvelopes(ctx context.Context, mv *mailView, account, mailbox string) error {
	page, err := mv.src.Envelopes(ctx, account, mail.ListOptions{
		Mailbox:  mailbox,
		PageSize: mailPageSize,
	})
	if err != nil {
		a.msg = err.Error()
		return err
	}
	rows := make([]string, 0, len(page.Envelopes))
	targets := make([]mailRow, 0, len(page.Envelopes))
	for _, env := range page.Envelopes {
		rows = append(rows, envelopeRow(env))
		targets = append(targets, mailRow{account: account, mailbox: mailbox, id: env.ID})
	}
	mv.level = mailEnvelopes
	mv.account = account
	mv.mailbox = mailbox
	count := len(page.Envelopes)
	total := ""
	if page.Total != nil {
		total = fmt.Sprintf(" of %d", *page.Total)
	}
	msg := fmt.Sprintf("%d envelopes%s - Enter opens, r reloads, a next account", count, total)
	if page.NextPage != "" {
		msg += " (more pages)"
	}
	a.showMail(mv, "Mail: "+mailbox+" ("+account+")", "mail:envelopes:"+account+":"+mailbox, rows, targets, msg)
	return nil
}

// envelopeRow is one list line: date, sender, subject and the marks a reader
// needs to pick a message, kept short for a screenreader.
func envelopeRow(env mail.Envelope) string {
	when := "????-??-??"
	if !env.Date.IsZero() {
		when = env.Date.Local().Format("2006-01-02 15:04")
	}
	from := envelopeFrom(env.From)
	subject := env.Subject
	if strings.TrimSpace(subject) == "" {
		subject = "(no subject)"
	}
	text := when + "  " + from + "  " + subject
	if !mailSeen(env.Flags) {
		text += "  [unread]"
	}
	if env.HasAttachment {
		text += "  [attachment]"
	}
	return text
}

func envelopeFrom(addrs []mail.Address) string {
	if len(addrs) == 0 {
		return "(no sender)"
	}
	a := addrs[0]
	if a.Name != "" {
		return a.Name
	}
	if a.Email != "" {
		return a.Email
	}
	return "(no sender)"
}

func mailSeen(flags []string) bool {
	for _, f := range flags {
		if strings.EqualFold(strings.TrimPrefix(f, "\\"), "seen") {
			return true
		}
	}
	return false
}

// showMail lays the mail rows out as the page of the buffer: one heading, then
// the rows, each wrapped to the width; every line of a row points at the same
// target.
func (a *app) showMail(mv *mailView, heading, url string, rows []string, targets []mailRow, msg string) {
	cols := a.pageWidth()
	lines := []browser.Line{{Text: heading, Heading: 1}}
	mapping := make(map[int]mailRow, len(targets))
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
	mv.rows = mapping
	mv.page = p
	if len(a.bufs) > 0 && a.cur < len(a.bufs) {
		a.bufs[a.cur].mail = mv
	}
	a.setPage(p)
	a.msg = msg
	// Skip the heading: the cursor starts on the first row.
	if len(lines) > 1 {
		a.view.CursorRow = 1
		a.view.EnsureBounds()
	}
}

// mailEnter is Enter on a mail page: a row goes one level deeper.
func (a *app) mailEnter(ctx context.Context, mv *mailView) error {
	row, ok := mv.rows[a.view.CursorRow]
	if !ok {
		a.msg = "no entry on this line"
		return nil
	}
	switch mv.level {
	case mailAccounts:
		return a.mailMailboxes(ctx, mv, row.account)
	case mailMailboxes:
		return a.mailEnvelopes(ctx, mv, row.account, row.mailbox)
	case mailEnvelopes:
		a.msg = "reading a message comes with suntoad-eb6.5"
		return nil
	}
	return nil
}

// mailReload is r on a mail page: the same level again from the engine.
func (a *app) mailReload(ctx context.Context, mv *mailView) error {
	switch mv.level {
	case mailAccounts:
		return a.mailAccounts(ctx, mv)
	case mailMailboxes:
		return a.mailMailboxes(ctx, mv, mv.account)
	case mailEnvelopes:
		return a.mailEnvelopes(ctx, mv, mv.account, mv.mailbox)
	}
	return nil
}

// mailNextAccount is a on a mail page: the next account's mailboxes.
func (a *app) mailNextAccount(ctx context.Context, mv *mailView) error {
	accs, err := mv.src.Accounts(ctx)
	if err != nil {
		a.msg = err.Error()
		return err
	}
	if len(accs) == 0 {
		a.msg = "no accounts configured"
		return nil
	}
	next := 0
	for i, acc := range accs {
		if acc.Name == mv.account {
			next = (i + 1) % len(accs)
			break
		}
	}
	return a.mailMailboxes(ctx, mv, accs[next].Name)
}

// mailClose is q on a mail page: the buffer goes, the one behind comes back.
func (a *app) mailClose() {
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
	a.msg = "mail closed - " + a.msg
}
