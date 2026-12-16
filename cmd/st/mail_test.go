package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gurucoyote/suntoad/internal/browser"
	"github.com/gurucoyote/suntoad/internal/mail"
	"github.com/gurucoyote/suntoad/keymap"
)

// fakeMailSource is a mail.Source with canned answers; only the methods the
// mail buffer calls are filled in.
type fakeMailSource struct {
	mail.Source
	accounts    []mail.Account
	boxes       map[string][]mail.Mailbox
	pages       map[string]mail.Page
	messages    map[string]mail.Message
	downloads   map[string][]byte
	readErr     error
	downloadErr error
	sendErr     error
	sentRaw     []byte
	tokenPages  map[string]mail.Page
	tokenCalls  []string
	searchPages map[string]mail.Page
	movedTo     []string
	deletedIDs  []string
	moveErr     error
	deleteErr   error
	flagCalls   []string
	calls       []string
	health      map[string]mail.AccountStatus
	healthErr   map[string]error
}

// Check answers from the health map; without one the account looks active.
func (f *fakeMailSource) Check(_ context.Context, account string) (mail.AccountStatus, error) {
	if err, ok := f.healthErr[account]; ok {
		return mail.AccountStatus{}, err
	}
	if st, ok := f.health[account]; ok {
		return st, nil
	}
	return mail.AccountStatus{
		Account:  account,
		Backends: []mail.BackendCheck{{Backend: "imap", OK: true}},
	}, nil
}

func (f *fakeMailSource) Accounts(context.Context) ([]mail.Account, error) {
	f.calls = append(f.calls, "accounts")
	return f.accounts, nil
}

func (f *fakeMailSource) Mailboxes(_ context.Context, account string) ([]mail.Mailbox, error) {
	f.calls = append(f.calls, "mailboxes:"+account)
	return f.boxes[account], nil
}

func (f *fakeMailSource) Envelopes(_ context.Context, account string, opts mail.ListOptions) (mail.Page, error) {
	call := "envelopes:" + account + ":" + opts.Mailbox
	if opts.Query != "" {
		call = "search:" + account + ":" + opts.Mailbox + ":" + opts.Query
		f.calls = append(f.calls, call)
		if p, ok := f.searchPages[opts.Query]; ok {
			return p, nil
		}
		return f.pages[account+"/"+opts.Mailbox], nil
	}
	if opts.PageToken != "" {
		call += ":" + opts.PageToken
		f.tokenCalls = append(f.tokenCalls, opts.PageToken)
		if p, ok := f.tokenPages[opts.PageToken]; ok {
			f.calls = append(f.calls, call)
			return p, nil
		}
	}
	f.calls = append(f.calls, call)
	return f.pages[account+"/"+opts.Mailbox], nil
}

func (f *fakeMailSource) Read(_ context.Context, account, mailbox, id string) (mail.Message, error) {
	f.calls = append(f.calls, "read:"+id)
	if f.readErr != nil {
		return mail.Message{}, f.readErr
	}
	return f.messages[id], nil
}

func (f *fakeMailSource) SetFlag(_ context.Context, account, mailbox string, ids []string, flag string, on bool) (mail.FlagResult, error) {
	f.flagCalls = append(f.flagCalls, fmt.Sprintf("%s:%s:%t", strings.Join(ids, ","), flag, on))
	return mail.FlagResult{Count: len(ids), Flags: []string{flag}}, nil
}

func (f *fakeMailSource) Sender(context.Context, string) (mail.Address, error) {
	f.calls = append(f.calls, "sender")
	return mail.Address{Name: "Martin", Email: "martin@example.org"}, nil
}

func (f *fakeMailSource) Send(_ context.Context, account string, raw []byte) (mail.Receipt, error) {
	f.calls = append(f.calls, "send:"+account)
	if f.sendErr != nil {
		return mail.Receipt{}, f.sendErr
	}
	f.sentRaw = append([]byte(nil), raw...)
	return mail.Receipt{ID: "sent-1", Sent: true, Saved: true}, nil
}

func (f *fakeMailSource) Download(_ context.Context, account, mailbox, id, partID string, w io.Writer) (int64, error) {
	f.calls = append(f.calls, "download:"+partID)
	if f.downloadErr != nil {
		return 0, f.downloadErr
	}
	n, err := w.Write(f.downloads[partID])
	return int64(n), err
}

func (f *fakeMailSource) Move(_ context.Context, account, mailbox string, ids []string, to string) (int, error) {
	f.calls = append(f.calls, "move:"+account+":"+mailbox+":"+strings.Join(ids, ",")+":"+to)
	if f.moveErr != nil {
		return 0, f.moveErr
	}
	f.movedTo = append(f.movedTo, to)
	return len(ids), nil
}

func (f *fakeMailSource) Delete(_ context.Context, account, mailbox string, ids []string) (mail.DeleteResult, error) {
	f.calls = append(f.calls, "delete:"+account+":"+mailbox+":"+strings.Join(ids, ","))
	if f.deleteErr != nil {
		return mail.DeleteResult{}, f.deleteErr
	}
	f.deletedIDs = append(f.deletedIDs, ids...)
	return mail.DeleteResult{Action: "moved-to-trash", Count: len(ids), IDs: ids}, nil
}

// mailTestApp is the smallest app with one buffer whose page can become a mail
// page.
func mailTestApp(t *testing.T, src mail.Source) *app {
	t.Helper()
	a := newTestApp(t, textLines(1))
	a.bufs = []*buffer{{page: a.page, name: "start"}}
	a.cur = 0
	a.page = a.bufs[0].page
	old := newMailSource
	newMailSource = func() mail.Source { return src }
	t.Cleanup(func() { newMailSource = old })
	return a
}

func testSource() *fakeMailSource {
	return &fakeMailSource{
		accounts: []mail.Account{
			{Name: "work", Default: true, Backends: []string{"imap", "smtp"}},
			{Name: "gmail", Backends: []string{"gmail"}},
		},
		boxes: map[string][]mail.Mailbox{
			"work":  {{ID: "INBOX", Name: "INBOX", Role: "inbox", Total: 42, Unread: 3}},
			"gmail": {{ID: "INBOX", Name: "INBOX", Role: "inbox", Total: 5}},
		},
		pages: map[string]mail.Page{
			"work/INBOX": {Envelopes: []mail.Envelope{
				{ID: "101", Subject: "Hello", From: []mail.Address{{Name: "Alice", Email: "alice@example.org"}},
					Flags: []string{"seen"}, HasAttachment: true},
				{ID: "102", Subject: "", From: []mail.Address{{Email: "bob@example.org"}}},
			}, Total: intPtr(42)},
		},
	}
}

func intPtr(n int) *int { return &n }

func (f *fakeMailSource) envelopeCount() int {
	for _, c := range f.calls {
		if strings.HasPrefix(c, "envelopes:") {
			return 1
		}
	}
	return 0
}

// TestMailAccountsInactiveMarkedAndLast: an account whose check fails is
// marked inactive and moved below the active ones; the status counts it.
func TestMailAccountsInactiveMarkedAndLast(t *testing.T) {
	src := testSource()
	src.health = map[string]mail.AccountStatus{
		"work": {
			Account: "work",
			Backends: []mail.BackendCheck{
				{Backend: "imap", OK: false, Code: "auth-failed", Error: "login failed"},
				{Backend: "smtp", OK: true},
			},
		},
	}
	a := mailTestApp(t, src)
	if err := a.mailCommand(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	text := mailPageText(a)
	lines := strings.Split(text, "\n")
	rowWork, rowGmail := -1, -1
	for i, l := range lines {
		if strings.Contains(l, "work [imap, smtp]") {
			rowWork = i
		}
		if strings.Contains(l, "gmail [gmail]") {
			rowGmail = i
		}
	}
	if rowWork < 0 || rowGmail < 0 {
		t.Fatalf("accounts missing in:\n%s", text)
	}
	if rowGmail > rowWork {
		t.Fatalf("inactive work should come after active gmail:\n%s", text)
	}
	if !strings.Contains(lines[rowWork], "(inactive: imap auth-failed)") {
		t.Fatalf("work row lacks the inactive mark: %q", lines[rowWork])
	}
	if strings.Contains(lines[rowGmail], "inactive") {
		t.Fatalf("active gmail is marked inactive: %q", lines[rowGmail])
	}
	if !strings.Contains(a.msg, "2 accounts, 1 inactive") {
		t.Fatalf("status %q", a.msg)
	}
}

// TestNewWithoutAccountChooses: :new on the account list (no account in
// front) shows a chooser; Enter starts a compose from that account instead of
// silently taking the default.
func TestNewWithoutAccountChooses(t *testing.T) {
	src := testSource()
	a := mailTestApp(t, src)
	ctx := context.Background()
	a.curCtx = ctx
	if err := a.mailCommand(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := a.command(ctx, "new"); err != nil {
		t.Fatal(err)
	}
	mv := a.mailHere()
	if mv == nil || !mv.pickAccount {
		t.Fatalf(":new on accounts did not open the chooser: %+v", mv)
	}
	if a.page.Title != "Mail: new mail - choose account" {
		t.Fatalf("chooser title %q", a.page.Title)
	}
	if !strings.Contains(a.msg, "Enter starts a new mail") {
		t.Fatalf("chooser status %q", a.msg)
	}
	if a.edit != nil {
		t.Fatal("compose opened before choosing an account")
	}
	// Row 1 is inside the list: the second account, gmail.
	gmailRow := -1
	for i, l := range a.page.Runes() {
		if strings.Contains(string(l), "gmail [gmail]") {
			gmailRow = i
			break
		}
	}
	if gmailRow < 0 {
		t.Fatalf("gmail row missing:\n%s", mailPageText(a))
	}
	a.view.CursorRow = gmailRow
	if err := a.follow(ctx); err != nil {
		t.Fatal(err)
	}
	if a.edit == nil || len(a.bufs) == 0 || a.bufs[a.cur].compose == nil {
		t.Fatal("no compose editor after choosing gmail")
	}
	if got := a.bufs[a.cur].compose.account; got != "gmail" {
		t.Fatalf("compose account %q, want gmail", got)
	}
}

// TestMailAccountsAndDrillDown: :mail lists the accounts, Enter opens the
// INBOX of the account directly; :folders shows the mailboxes and Enter on one
// lists its envelopes.
func TestMailAccountsAndDrillDown(t *testing.T) {
	src := testSource()
	a := mailTestApp(t, src)
	ctx := context.Background()

	if err := a.mailCommand(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if a.page.Title != "Mail: accounts" {
		t.Fatalf("title %q", a.page.Title)
	}
	if a.view.CursorRow != 1 {
		t.Fatalf("cursor starts on row %d, want the first row below the heading", a.view.CursorRow)
	}
	text := mailPageText(a)
	if !strings.Contains(text, "work [imap, smtp]") || !strings.Contains(text, "gmail") {
		t.Fatalf("the account list is %q", text)
	}
	if strings.Contains(text, "*") {
		t.Fatalf("the account list still has a default star: %q", text)
	}

	mv := a.mailHere()
	if mv == nil {
		t.Fatal("no mail view in front after :mail")
	}
	if err := a.mailEnter(ctx, mv); err != nil {
		t.Fatal(err)
	}
	if mv.level != mailEnvelopes || mv.account != "work" || mv.mailbox != "INBOX" {
		t.Fatalf("after Enter on account: level %d account %q mailbox %q", mv.level, mv.account, mv.mailbox)
	}
	text = mailPageText(a)
	if !strings.Contains(text, "Hello") || !strings.Contains(text, "[attachment]") ||
		!strings.Contains(text, "[unread]") || !strings.Contains(text, "(no subject)") ||
		!strings.Contains(text, "bob@example.org") {
		t.Fatalf("the envelope list is %q", text)
	}
	// :folders shows the mailboxes of the account in view; Enter opens one.
	if err := a.mailCommand(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if mv.level != mailAccounts {
		t.Fatalf("after :mail: level %d", mv.level)
	}
	a.view.CursorRow = 1
	if _, err := a.command(ctx, "folders"); err != nil {
		t.Fatal(err)
	}
	if mv.level != mailMailboxes || mv.account != "work" {
		t.Fatalf("after :folders: level %d account %q", mv.level, mv.account)
	}
	if !strings.Contains(mailPageText(a), "INBOX") || !strings.Contains(mailPageText(a), "3 unread, 42 total") {
		t.Fatalf("the mailbox list is %q", mailPageText(a))
	}
	a.view.CursorRow = 1
	if err := a.mailEnter(ctx, mv); err != nil {
		t.Fatal(err)
	}
	if mv.level != mailEnvelopes || mv.mailbox != "INBOX" {
		t.Fatalf("after Enter on mailbox: level %d mailbox %q", mv.level, mv.mailbox)
	}
}

// TestMailEnvelopeRow: a seen envelope has no unread mark; the line is
// number, sender, subject, then date, kept short for a screenreader.
func TestMailEnvelopeRow(t *testing.T) {
	row := envelopeRow(mail.Envelope{
		Subject: "Subject",
		From:    []mail.Address{{Name: "Alice", Email: "alice@example.org"}},
		Flags:   []string{"seen"},
		Date:    time.Date(2026, 12, 15, 12, 0, 0, 0, time.Local),
	}, 7)
	if strings.Contains(row, "[unread]") || strings.Contains(row, "[attachment]") {
		t.Fatalf("marks on a plain seen message: %q", row)
	}
	want := " 7  Alice  Subject  2026-12-15 12:00"
	if row != want {
		t.Fatalf("row %q, want %q", row, want)
	}
}

// TestMailCommandsNextAccountReloadClose: :account moves to the next account's
// mailboxes, :reload reloads the same level, :close closes the buffer when
// another one is behind.
func TestMailKeysNextAccountReloadClose(t *testing.T) {
	src := testSource()
	a := mailTestApp(t, src)
	back := &buffer{page: a.page, name: "behind"}
	a.bufs = append(a.bufs, back)
	ctx := context.Background()
	if err := a.mailCommand(ctx, "work INBOX"); err != nil {
		t.Fatal(err)
	}
	mv := a.mailHere()
	if mv == nil || mv.level != mailEnvelopes {
		t.Fatalf(":mail work INBOX did not open the envelopes: %+v", mv)
	}
	if _, err := a.command(ctx, "account"); err != nil {
		t.Fatal(err)
	}
	if mv.account != "gmail" || mv.level != mailMailboxes {
		t.Fatalf("after :account: account %q level %d", mv.account, mv.level)
	}
	before := len(src.calls)
	if _, err := a.command(ctx, "reload"); err != nil {
		t.Fatal(err)
	}
	if len(src.calls) <= before {
		t.Fatal(":reload did not ask the engine again")
	}
	if _, err := a.command(ctx, "close"); err != nil {
		t.Fatal(err)
	}
	if len(a.bufs) != 1 || a.cur != 0 {
		t.Fatalf("after :close: %d buffers, cur %d", len(a.bufs), a.cur)
	}
	if a.mailHere() != nil {
		t.Fatal("the restored buffer still reads as a mail page")
	}
}

// TestMailQHierarchy: q walks up the mail view: message to envelopes,
// envelopes or folders to accounts, and the account list closes the mail
// buffer (the buffer behind it comes back).
func TestMailQHierarchy(t *testing.T) {
	src := testSource()
	src.messages = map[string]mail.Message{"101": sampleMessage()}
	a := mailTestApp(t, src)
	back := &buffer{page: a.page, name: "behind"}
	a.bufs = append(a.bufs, back)
	ctx := context.Background()
	a.curCtx = ctx
	if err := a.mailCommand(ctx, "work INBOX"); err != nil {
		t.Fatal(err)
	}
	mv := a.mailHere()
	a.view.CursorRow = 1
	if err := a.follow(ctx); err != nil {
		t.Fatal(err)
	}
	if mv.level != mailMessage {
		t.Fatalf("not on message level: %d", mv.level)
	}
	press(a, 'q')
	if mv.level != mailEnvelopes {
		t.Fatalf("q from message: level %d", mv.level)
	}
	press(a, 'q')
	if mv.level != mailAccounts || a.page.Title != "Mail: accounts" {
		t.Fatalf("q from envelopes: level %d title %q", mv.level, a.page.Title)
	}
	press(a, 'q')
	if len(a.bufs) != 1 || a.cur != 0 || a.mailHere() != nil {
		t.Fatalf("q from accounts: %d buffers, cur %d, mail %v", len(a.bufs), a.cur, a.mailHere())
	}

	// Folders also go up to accounts with q.
	b := mailTestApp(t, testSource())
	b.curCtx = ctx
	if err := b.mailCommand(ctx, "work INBOX"); err != nil {
		t.Fatal(err)
	}
	if _, err := b.command(ctx, "folders"); err != nil {
		t.Fatal(err)
	}
	bmv := b.mailHere()
	if bmv.level != mailMailboxes {
		t.Fatalf("not on folders: %d", bmv.level)
	}
	press(b, 'q')
	if bmv.level != mailAccounts {
		t.Fatalf("q from folders: level %d", bmv.level)
	}
}

// TestMailBWalksUp: lowercase b is the browser back habit and steps up the
// mail view like q; outside mail it remains page up.
func TestMailBWalksUp(t *testing.T) {
	src := testSource()
	src.messages = map[string]mail.Message{"101": sampleMessage()}
	a := mailTestApp(t, src)
	back := &buffer{page: a.page, name: "behind"}
	a.bufs = append(a.bufs, back)
	ctx := context.Background()
	a.curCtx = ctx
	if err := a.mailCommand(ctx, "work INBOX"); err != nil {
		t.Fatal(err)
	}
	mv := a.mailHere()
	a.view.CursorRow = 1
	if err := a.follow(ctx); err != nil {
		t.Fatal(err)
	}
	if mv.level != mailMessage {
		t.Fatalf("not on message level: %d", mv.level)
	}
	press(a, 'b')
	if mv.level != mailEnvelopes {
		t.Fatalf("b from message: level %d", mv.level)
	}
	press(a, 'b')
	if mv.level != mailAccounts {
		t.Fatalf("b from envelopes: level %d", mv.level)
	}
	press(a, 'b')
	if len(a.bufs) != 1 || a.cur != 0 || a.mailHere() != nil {
		t.Fatalf("b from accounts: %d buffers, cur %d, mail %v", len(a.bufs), a.cur, a.mailHere())
	}
}

// TestMailOpenAttachment: Enter on an attachment line downloads it and opens
// it like a local file; a PDF gets its extension from the filename or MIME
// type and is read by the document reader.
func TestMailOpenAttachment(t *testing.T) {
	a, src := readApp(t)
	msg := sampleMessage()
	msg.Parts[1].Filename = "scan.pdf"
	msg.Parts[1].MIME = "application/pdf"
	src.messages["101"] = msg
	src.downloads["2"] = []byte("%PDF-1.4 test attachment")
	if err := a.follow(context.Background()); err != nil {
		t.Fatal(err)
	}
	row := -1
	for i, l := range a.page.Lines {
		if strings.Contains(l.Text, "scan.pdf") {
			row = i
			break
		}
	}
	if row < 0 {
		t.Fatalf("attachment line not found:\n%s", mailPageText(a))
	}
	a.view.CursorRow = row
	a.view.CursorCol = 0
	r := &testRenderer{}
	a.ways = map[string]renderer{"engine": r}
	if err := a.follow(context.Background()); err != nil {
		t.Fatal(err)
	}
	if r.got == "" || !strings.HasSuffix(r.got, ".pdf") {
		t.Fatalf("opened %q, want a .pdf path", r.got)
	}
	data, err := os.ReadFile(r.got)
	if err != nil || string(data) != "%PDF-1.4 test attachment" {
		t.Fatalf("cached attachment %q, err %v", data, err)
	}
	if a.page.URL != r.got || !strings.Contains(a.msg, "attachment scan.pdf") {
		t.Fatalf("after Enter: url %q msg %q", a.page.URL, a.msg)
	}
	// b, q, Esc and :back all return from the attachment to the message.
	for _, how := range []string{"b", "q", "esc", ":back"} {
		if len(a.bufs) == 0 || a.bufs[a.cur].mail == nil {
			t.Fatalf("%s: mail view was lost on the attachment page", how)
		}
		switch how {
		case "b":
			press(a, 'b')
		case "q":
			press(a, 'q')
		case "esc":
			a.escape(context.Background())
		case ":back":
			if _, err := a.command(context.Background(), "back"); err != nil {
				t.Fatal(err)
			}
		}
		mv := a.mailHere()
		if mv == nil || mv.level != mailMessage || !strings.Contains(mailPageText(a), "scan.pdf") {
			t.Fatalf("%s did not return to the message: mv %+v\n%s", how, mv, mailPageText(a))
		}
		a.view.CursorRow = row
		if err := a.follow(context.Background()); err != nil {
			t.Fatalf("%s reopen: %v", how, err)
		}
		if a.page.URL != r.got {
			t.Fatalf("%s reopen url %q", how, a.page.URL)
		}
	}
}

// TestMboxWithoutViewUsesDefaultAccount: :mbox INBOX before any :mail picks the
// default account.
func TestMboxWithoutViewUsesDefaultAccount(t *testing.T) {
	src := testSource()
	a := mailTestApp(t, src)
	if err := a.mboxCommand(context.Background(), "INBOX"); err != nil {
		t.Fatal(err)
	}
	mv := a.mailHere()
	if mv == nil || mv.account != "work" || mv.mailbox != "INBOX" {
		t.Fatalf(":mbox gave %+v", mv)
	}
}

// TestMailCloseLastBuffer: :close on the only buffer says where quitting is.
func TestMailCloseLastBuffer(t *testing.T) {
	a := mailTestApp(t, testSource())
	if err := a.mailCommand(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	if _, err := a.command(context.Background(), "close"); err != nil {
		t.Fatal(err)
	}
	if len(a.bufs) != 1 || !strings.Contains(a.msg, ":q quits") {
		t.Fatalf("last buffer: %d buffers, msg %q", len(a.bufs), a.msg)
	}
}

// TestMailLeavingPageClearsView: a page that is not the mail page clears the
// view, so the keys do not stay bound to mail.
func TestMailLeavingPageClearsView(t *testing.T) {
	a := mailTestApp(t, testSource())
	ctx := context.Background()
	if err := a.mailCommand(ctx, ""); err != nil {
		t.Fatal(err)
	}
	a.setPage(browser.BuiltPage("other", []browser.Line{{Text: "other"}}))
	if a.mailHere() != nil {
		t.Fatal("mail view survived another page")
	}
}

// mailPageText joins the visible lines of the page in front.
func mailPageText(a *app) string {
	lines := a.page.Runes()
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = string(l)
	}
	return strings.Join(out, "\n")
}

// readApp opens work/INBOX and returns the app with the cursor on the first
// envelope, ready for Enter.
func readApp(t *testing.T) (*app, *fakeMailSource) {
	t.Helper()
	src := testSource()
	src.messages = map[string]mail.Message{}
	src.downloads = map[string][]byte{}
	a := mailTestApp(t, src)
	if err := a.mailCommand(context.Background(), "work INBOX"); err != nil {
		t.Fatal(err)
	}
	mv := a.mailHere()
	if mv == nil || mv.level != mailEnvelopes {
		t.Fatalf("not on the envelope list: %+v", mv)
	}
	a.view.CursorRow = 1
	return a, src
}

func sampleMessage() mail.Message {
	return mail.Message{
		Envelope: mail.Envelope{ID: "101", Subject: "Hello"},
		Headers: mail.Headers{
			From:    []mail.Address{{Name: "Alice", Email: "alice@example.org"}},
			To:      []mail.Address{{Name: "Bob", Email: "bob@example.org"}},
			Cc:      []mail.Address{{Name: "Carol", Email: "carol@example.org"}},
			Subject: "Hello",
			Date:    time.Date(2026, 12, 15, 12, 0, 0, 0, time.Local),
		},
		Text: "Hello body",
		Parts: []mail.Part{
			{ID: "1", Role: "body", MIME: "text/plain"},
			{ID: "2", Role: "attachment", MIME: "text/plain", Filename: "note.txt", Size: 1234},
		},
	}
}

// TestMailReadMessage: Enter on an envelope shows the header block, the
// attachments and the plain text body.
func TestMailReadMessage(t *testing.T) {
	a, src := readApp(t)
	msg := sampleMessage()
	src.messages["101"] = msg
	ctx := context.Background()
	if err := a.follow(ctx); err != nil {
		t.Fatal(err)
	}
	mv := a.mailHere()
	if mv == nil || mv.level != mailMessage || mv.msg == nil {
		t.Fatalf("not on the message: %+v", mv)
	}
	text := mailPageText(a)
	for _, want := range []string{
		"From: Alice <alice@example.org>",
		"To: Bob <bob@example.org>",
		"Cc: Carol <carol@example.org>",
		"Date: 2026-12-15 12:00",
		"Attachments: 1",
		"note.txt (text/plain, 1,2 KB)",
		"Hello body",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("message page lacks %q:\n%s", want, text)
		}
	}
}

// TestMailHtmlRenderedView: an HTML message is laid out by the engine as an
// HTML page (HTML wins over the plain-text alternative), not turned into
// Markdown and not shown as markup.
func TestMailHtmlRenderedView(t *testing.T) {
	a, src := readApp(t)
	msg := sampleMessage()
	msg.Text = "plain alternative"
	msg.HTML = `<html><body><h1>Heading</h1><p>First <a href="https://example.org/">link</a></p>` +
		`<ul><li>item one</li><li>item two</li></ul><p>&nbsp;</p><p>&nbsp;</p><p>Last</p>` +
		`<img src="http://example.org/x.png"><script>alert(1)</script></body></html>`
	src.messages["101"] = msg
	if err := a.follow(context.Background()); err != nil {
		t.Fatal(err)
	}
	text := mailPageText(a)
	for _, want := range []string{"Heading", "First", "link", "item one", "item two", "Last"} {
		if !strings.Contains(text, want) {
			t.Fatalf("HTML body lacks %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "plain alternative") {
		t.Fatalf("plain text won over HTML:\n%s", text)
	}
	for _, bad := range []string{"<p>", "<img", "<h1>", "# Heading", "**"} {
		if strings.Contains(text, bad) {
			t.Fatalf("markup or Markdown leaked (%q):\n%s", bad, text)
		}
	}
	if strings.Contains(text, "alert(1)") {
		t.Fatalf("script text leaked:\n%s", text)
	}
	if n := maxBlankRun(text); n > 1 {
		t.Fatalf("%d blank lines in a row:\n%s", n, text)
	}
}

// TestMailHtmlOnlyUsesHTMLMD keeps the old safety checks for an HTML-only
// message: readable text, no markup, no fetched resources.
func TestMailHtmlOnlyUsesHTMLMD(t *testing.T) {
	a, src := readApp(t)
	msg := sampleMessage()
	msg.Text = ""
	msg.HTML = `<html><body><p>Hi <b>there</b></p><img src="http://example.org/x.png"></body></html>`
	src.messages["101"] = msg
	if err := a.follow(context.Background()); err != nil {
		t.Fatal(err)
	}
	text := mailPageText(a)
	if !strings.Contains(text, "Hi") || !strings.Contains(text, "there") {
		t.Fatalf("HTML body not converted:\n%s", text)
	}
	if strings.Contains(text, "<p>") || strings.Contains(text, "<img") {
		t.Fatalf("markup leaked:\n%s", text)
	}
}

// TestMailBlankLinesCollapsed: runs of empty or whitespace-only lines in a
// plain message collapse to one blank line.
func TestMailBlankLinesCollapsed(t *testing.T) {
	a, src := readApp(t)
	msg := sampleMessage()
	msg.Text = "first\n\n\n   \n\nsecond\r\n\r\n\r\nthird\n\n\n"
	src.messages["101"] = msg
	if err := a.follow(context.Background()); err != nil {
		t.Fatal(err)
	}
	text := mailPageText(a)
	for _, want := range []string{"first", "second", "third"} {
		if !strings.Contains(text, want) {
			t.Fatalf("body lacks %q:\n%s", want, text)
		}
	}
	if n := maxBlankRun(text); n != 1 {
		t.Fatalf("want one blank line in a row, got %d:\n%s", n, text)
	}
}

// maxBlankRun is the longest run of whitespace-only lines in text.
func maxBlankRun(text string) int {
	best, cur := 0, 0
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) == "" {
			cur++
			if cur > best {
				best = cur
			}
		} else {
			cur = 0
		}
	}
	return best
}

// testRenderer answers every open with a built page and records the target;
// no network is touched.
type testRenderer struct {
	got string
}

func (r *testRenderer) Name() string  { return "engine" }
func (r *testRenderer) Label() string { return "engine" }
func (r *testRenderer) Load(ctx context.Context, target, dir string, cols int, log func(string)) (*browser.Page, error) {
	r.got = target
	p := browser.BuiltPage("Ziel", []browser.Line{{Text: "geladene Seite", Field: -1}})
	p.URL = target
	return p, nil
}

// TestMailEnterOpensHTMLLink: Enter on a link line in an HTML message opens
// the target in the browser instead of saying "no entry on this line".
func TestMailEnterOpensHTMLLink(t *testing.T) {
	a, src := readApp(t)
	msg := sampleMessage()
	msg.Text = ""
	msg.HTML = `<html><body><p><a href="https://example.org/page">hier klicken</a></p></body></html>`
	src.messages["101"] = msg
	if err := a.follow(context.Background()); err != nil {
		t.Fatal(err)
	}
	r := &testRenderer{}
	a.ways = map[string]renderer{"engine": r}
	linkRow := -1
	for i, l := range a.page.Lines {
		if len(l.Links) > 0 {
			if linkRow >= 0 {
				t.Fatalf("more than one link line: %+v", a.page.Lines)
			}
			linkRow = i
		}
	}
	if linkRow < 0 {
		t.Fatalf("HTML link not attached to a line:\n%s", mailPageText(a))
	}
	a.view.CursorRow = linkRow
	a.view.CursorCol = 0
	if err := a.follow(context.Background()); err != nil {
		t.Fatal(err)
	}
	if r.got != "https://example.org/page" {
		t.Fatalf("opened %q (msg %q)", r.got, a.msg)
	}
	if a.page.URL != "https://example.org/page" || !strings.Contains(mailPageText(a), "geladene Seite") {
		t.Fatalf("page after Enter: %q %q", a.page.URL, mailPageText(a))
	}
	// b returns from the opened link to the mail message.
	press(a, 'b')
	if a.mailHere() == nil || !strings.Contains(mailPageText(a), "hier klicken") {
		t.Fatalf("b did not return to the message:\n%s", mailPageText(a))
	}
}

// TestMailEnterOpensPlainURL: a URL in a text-only message is clickable too.
func TestMailEnterOpensPlainURL(t *testing.T) {
	a, src := readApp(t)
	msg := sampleMessage()
	msg.Text = "siehe https://example.org/plain, danke."
	src.messages["101"] = msg
	if err := a.follow(context.Background()); err != nil {
		t.Fatal(err)
	}
	r := &testRenderer{}
	a.ways = map[string]renderer{"engine": r}
	linkRow := -1
	for i, l := range a.page.Lines {
		if len(l.Links) > 0 {
			linkRow = i
			if l.Links[0].Href != "https://example.org/plain" {
				t.Fatalf("href %q", l.Links[0].Href)
			}
		}
	}
	if linkRow < 0 {
		t.Fatalf("plain URL not attached to a line:\n%s", mailPageText(a))
	}
	a.view.CursorRow = linkRow
	a.view.CursorCol = 0
	if err := a.follow(context.Background()); err != nil {
		t.Fatal(err)
	}
	if r.got != "https://example.org/plain" {
		t.Fatalf("opened %q (msg %q)", r.got, a.msg)
	}
}

// TestMailFlagsToggle: :seen flips seen and :mark flips flagged on the server;
// the answer shows on the status line and the page is drawn again.
func TestMailFlagsToggle(t *testing.T) {
	a, src := readApp(t)
	src.messages["101"] = sampleMessage()
	if err := a.follow(context.Background()); err != nil {
		t.Fatal(err)
	}
	mv := a.mailHere()
	ctx := context.Background()
	if _, err := a.command(ctx, "seen"); err != nil {
		t.Fatal(err)
	}
	if len(src.flagCalls) != 1 || src.flagCalls[0] != "101:seen:true" {
		t.Fatalf(":seen calls %v", src.flagCalls)
	}
	if !mailHasFlag(mv.msg.Envelope.Flags, "seen") || !strings.Contains(a.msg, "seen added") {
		t.Fatalf("after :seen: flags %v msg %q", mv.msg.Envelope.Flags, a.msg)
	}
	if _, err := a.command(ctx, "seen"); err != nil {
		t.Fatal(err)
	}
	if src.flagCalls[1] != "101:seen:false" || mailHasFlag(mv.msg.Envelope.Flags, "seen") {
		t.Fatalf("second :seen: calls %v flags %v", src.flagCalls, mv.msg.Envelope.Flags)
	}
	if _, err := a.command(ctx, "mark"); err != nil {
		t.Fatal(err)
	}
	if src.flagCalls[2] != "101:flagged:true" || !mailHasFlag(mv.msg.Envelope.Flags, "flagged") {
		t.Fatalf(":mark: calls %v flags %v", src.flagCalls, mv.msg.Envelope.Flags)
	}
}

// TestMailSaveAttachment: s saves the attachment under the cursor and never
// overwrites an existing file; a failed download leaves no file.
func TestMailSaveAttachment(t *testing.T) {
	a, src := readApp(t)
	src.messages["101"] = sampleMessage()
	src.downloads["2"] = []byte("attachment bytes")
	if err := a.follow(context.Background()); err != nil {
		t.Fatal(err)
	}
	mv := a.mailHere()
	dir := t.TempDir()
	path := filepath.Join(dir, "note.txt")
	n, err := a.saveAttachmentFile(context.Background(), mv, "2", path)
	if err != nil {
		t.Fatal(err)
	}
	if n != int64(len("attachment bytes")) {
		t.Fatalf("wrote %d bytes", n)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "attachment bytes" {
		t.Fatalf("file content %q, err %v", got, err)
	}
	if _, err := a.saveAttachmentFile(context.Background(), mv, "2", path); err == nil || !strings.Contains(err.Error(), "not overwritten") {
		t.Fatalf("second save: err %v", err)
	}
	if got, _ := os.ReadFile(path); string(got) != "attachment bytes" {
		t.Fatalf("existing file changed to %q", got)
	}
	src.downloadErr = fmt.Errorf("download failed")
	failed := filepath.Join(dir, "failed.bin")
	if _, err := a.saveAttachmentFile(context.Background(), mv, "2", failed); err == nil {
		t.Fatal("download failure not reported")
	}
	if _, err := os.Stat(failed); !os.IsNotExist(err) {
		t.Fatalf("failed download left a file: %v", err)
	}
}

// TestMailReadNotFound: a message the engine cannot find leaves the list in
// place and shows the error code.
func TestMailReadNotFound(t *testing.T) {
	a, src := readApp(t)
	src.readErr = &mail.Error{Code: "message-not-found", Message: "no such message"}
	err := a.follow(context.Background())
	if err == nil {
		t.Fatal("missing message reported no error")
	}
	if !strings.Contains(a.msg, "message-not-found") {
		t.Fatalf("status line %q", a.msg)
	}
	if mv := a.mailHere(); mv == nil || mv.level != mailEnvelopes {
		t.Fatalf("left the envelope list: %+v", mv)
	}
}

// TestMailDeleteOnLoadedPage: deleting on a later loaded page leaves the
// pages in place and puts the cursor on the next envelope, without fetching.
func TestMailDeleteOnLoadedPage(t *testing.T) {
	src := testSource()
	src.pages["work/INBOX"] = mail.Page{
		Envelopes: []mail.Envelope{{ID: "101", Subject: "Page one"}},
		NextPage:  "tok-2",
		Total:     intPtr(60),
	}
	src.tokenPages = map[string]mail.Page{
		"tok-2": {
			Envelopes: []mail.Envelope{
				{ID: "102", Subject: "Page two first"},
				{ID: "103", Subject: "Page two second"},
			},
			Total: intPtr(60),
		},
	}
	a := mailTestApp(t, src)
	ctx := context.Background()
	a.curCtx = ctx
	if err := a.mailCommand(ctx, "work INBOX"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.command(ctx, "page next"); err != nil {
		t.Fatal(err)
	}
	mv := a.mailHere()
	a.view.CursorRow = 2
	row, ok := a.mailSelectedRow(mv)
	if !ok || row.id != "102" {
		t.Fatalf("cursor before delete: row %d %+v", a.view.CursorRow, row)
	}
	press(a, 'd')
	press(a, 'd')
	if last := src.calls[len(src.calls)-1]; last != "delete:work:INBOX:102" {
		t.Fatalf("delete fetched again, last call %q", last)
	}
	if text := mailPageText(a); strings.Contains(text, "Page two first") || !strings.Contains(text, "Page one") || !strings.Contains(text, "Page two second") {
		t.Fatalf("list after delete on page 2: %q", text)
	}
	row, ok = a.mailSelectedRow(mv)
	if !ok || row.id != "103" || a.view.CursorRow != 2 {
		t.Fatalf("cursor after delete: row %d %+v ok %v", a.view.CursorRow, row, ok)
	}
	if mv.pageNum != 2 || len(mv.pageSizes) != 2 || mv.pageSizes[1] != 1 {
		t.Fatalf("pages after delete: page %d sizes %v", mv.pageNum, mv.pageSizes)
	}
}

// TestMailBackFromMessage: q and :back on a message return to the loaded
// envelope list without asking the engine again.
func TestMailBackFromMessage(t *testing.T) {
	a, src := readApp(t)
	src.messages["101"] = sampleMessage()
	if err := a.follow(context.Background()); err != nil {
		t.Fatal(err)
	}
	a.curCtx = context.Background()
	calls := len(src.calls)
	press(a, 'q')
	mv := a.mailHere()
	if mv == nil || mv.level != mailEnvelopes {
		t.Fatalf("after q: %+v", mv)
	}
	if mv.msg != nil {
		t.Fatal("message kept after going back")
	}
	if len(src.calls) != calls {
		t.Fatalf("back asked the engine again: %v", src.calls[calls:])
	}
}

// TestMailStart: "st mail [account [mailbox]]" opens INBOX of the default
// account without arguments, the named account's INBOX with one, and the named
// mailbox with two.
func TestMailStart(t *testing.T) {
	src := testSource()
	a := mailTestApp(t, src)
	ctx := context.Background()
	if err := a.mailStart(ctx, ""); err != nil {
		t.Fatal(err)
	}
	mv := a.mailHere()
	if mv == nil || mv.level != mailAccounts {
		t.Fatalf("st mail: %+v", mv)
	}
	if !strings.Contains(mailPageText(a), "work") || !strings.Contains(mailPageText(a), "gmail") {
		t.Fatalf("st mail page %q", mailPageText(a))
	}
	// Enter on the first account opens its INBOX.
	a.view.CursorRow = 1
	if err := a.mailEnter(ctx, mv); err != nil {
		t.Fatal(err)
	}
	if mv.level != mailEnvelopes || mv.account != "work" || mv.mailbox != "INBOX" {
		t.Fatalf("after Enter on account: %+v", mv)
	}
	if !strings.Contains(mailPageText(a), "Hello") {
		t.Fatalf("st mail INBOX page %q", mailPageText(a))
	}
	// A resize (reflow) keeps the mail page, not the profile history.
	a.reflow(ctx, 90)
	if !strings.Contains(mailPageText(a), "Hello") {
		t.Fatalf("after reflow: %q", mailPageText(a))
	}
	if err := a.mailStart(ctx, "gmail"); err != nil {
		t.Fatal(err)
	}
	mv = a.mailHere()
	if mv.account != "gmail" || mv.mailbox != "INBOX" || mv.level != mailEnvelopes {
		t.Fatalf("st mail gmail: %+v", mv)
	}
	if err := a.mailStart(ctx, "work Archive"); err != nil {
		t.Fatal(err)
	}
	mv = a.mailHere()
	if mv.account != "work" || mv.mailbox != "Archive" || mv.level != mailEnvelopes {
		t.Fatalf("st mail work Archive: %+v", mv)
	}
	if err := a.mailStart(ctx, "a b c"); err == nil || !strings.Contains(err.Error(), "usage: st mail") {
		t.Fatalf("three arguments: %v", err)
	}
}

// TestMailFilter: / and ? on the envelope list filter the loaded buffer rows;
// empty clears, a regex uses the regex search modes, a bad pattern is reported
// and keeps the old filter. Enter then opens the message that is on the row.
func TestMailFilter(t *testing.T) {
	src := testSource()
	src.messages = map[string]mail.Message{"101": sampleMessage()}
	a := mailTestApp(t, src)
	ctx := context.Background()
	if err := a.mailCommand(ctx, "work INBOX"); err != nil {
		t.Fatal(err)
	}
	mv := a.mailHere()
	before := len(src.calls)
	a.mailFilterSet(mv, "alice", searchLiteral)
	if len(src.calls) != before {
		t.Fatalf("filter asked the engine: %v", src.calls[before:])
	}
	text := mailPageText(a)
	if !strings.Contains(text, "Hello") || strings.Contains(text, "bob@") {
		t.Fatalf("filtered page: %q", text)
	}
	if !strings.Contains(a.page.Title, `filter "alice"`) || !strings.Contains(a.msg, `1 of 2 envelopes (filter "alice")`) {
		t.Fatalf("title %q msg %q", a.page.Title, a.msg)
	}
	if err := a.follow(ctx); err != nil {
		t.Fatal(err)
	}
	if mv.level != mailMessage || mv.msg == nil || mv.msg.Envelope.ID != "101" {
		t.Fatalf("Enter on filtered row: %+v", mv.msg)
	}
	if _, err := a.command(ctx, "back"); err != nil {
		t.Fatal(err)
	}
	// Bad regex keeps the filter and reports the error.
	a.mailFilterSet(mv, "[bad", searchRegex)
	if !strings.HasPrefix(a.msg, "Regex: ") || mv.filterTerm != "alice" {
		t.Fatalf("bad regex: msg %q term %q", a.msg, mv.filterTerm)
	}
	// No hit says so; empty clears and shows both rows again.
	a.mailFilterSet(mv, "zzz-no-hit", searchLiteral)
	if !strings.Contains(a.msg, "no match") || strings.Contains(mailPageText(a), "Hello") {
		t.Fatalf("no-hit msg %q page %q", a.msg, mailPageText(a))
	}
	a.mailFilterSet(mv, "", searchLiteral)
	if a.msg != "filter cleared" || !strings.Contains(mailPageText(a), "Hello") || !strings.Contains(mailPageText(a), "bob@") {
		t.Fatalf("cleared msg %q page %q", a.msg, mailPageText(a))
	}
	// Regex mode across both rows.
	a.mailFilterSet(mv, "hello|bob", searchRegex)
	if !strings.Contains(a.msg, "2 of 2 envelopes") {
		t.Fatalf("regex filter msg %q", a.msg)
	}
	// A new engine search drops the local filter.
	if err := a.mailSearch(ctx, mv, "from:alice"); err != nil {
		t.Fatal(err)
	}
	if mv.filterTerm != "" || strings.Contains(a.page.Title, "filter") {
		t.Fatalf("engine search kept filter %q title %q", mv.filterTerm, a.page.Title)
	}
}

// TestMailSearch: a query goes to Envelopes as Query, the title and status name
// it, r reloads the same search and closing the search lists the mailbox again.
func TestMailSearch(t *testing.T) {
	src := testSource()
	src.searchPages = map[string]mail.Page{
		"from:alice": {Envelopes: []mail.Envelope{{ID: "201", Subject: "Found", From: []mail.Address{{Email: "alice@example.org"}}}}, Total: intPtr(1)},
	}
	a := mailTestApp(t, src)
	ctx := context.Background()
	if err := a.mailCommand(ctx, "work INBOX"); err != nil {
		t.Fatal(err)
	}
	mv := a.mailHere()
	if err := a.mailSearch(ctx, mv, "from:alice"); err != nil {
		t.Fatal(err)
	}
	if mv.query != "from:alice" || !strings.Contains(mailPageText(a), "Found") {
		t.Fatalf("search result: query %q page %q", mv.query, mailPageText(a))
	}
	if !strings.Contains(a.page.Title, `search "from:alice" in INBOX (work)`) || !strings.Contains(a.msg, `1 matches for "from:alice"`) {
		t.Fatalf("title %q status %q", a.page.Title, a.msg)
	}
	if !strings.Contains(a.msg, ":search, :move, dd delete") {
		t.Fatalf("status lacks hints: %q", a.msg)
	}
	if _, err := a.command(ctx, "reload"); err != nil {
		t.Fatal(err)
	}
	last := src.calls[len(src.calls)-1]
	if last != "search:work:INBOX:from:alice" {
		t.Fatalf(":reload reloaded %q", last)
	}
	src.pages["work/INBOX"] = mail.Page{Envelopes: []mail.Envelope{{ID: "101", Subject: "Hello"}}}
	if err := a.mailEnvelopes(ctx, mv, "work", "INBOX"); err != nil {
		t.Fatal(err)
	}
	if mv.query != "" || !strings.Contains(mailPageText(a), "Hello") {
		t.Fatalf("after clearing: query %q page %q", mv.query, mailPageText(a))
	}
}

// TestMailMoveDelete: m and d ask with y/n, call Move/Delete with the selected
// id, return to the list and say what happened.
func TestMailMoveDelete(t *testing.T) {
	src := testSource()
	src.pages["work/INBOX"] = mail.Page{Envelopes: []mail.Envelope{
		{ID: "101", Subject: "Hello"},
		{ID: "102", Subject: "Second"},
		{ID: "103", Subject: "Third"},
		{ID: "104", Subject: "Fourth"},
	}}
	msg := sampleMessage()
	msg.Envelope.ID, msg.Envelope.Subject = "103", "Third"
	src.messages = map[string]mail.Message{"103": msg}
	a := mailTestApp(t, src)
	ctx := context.Background()
	if err := a.mailCommand(ctx, "work INBOX"); err != nil {
		t.Fatal(err)
	}
	mv := a.mailHere()
	a.view.CursorRow = 1
	row, ok := a.mailSelectedRow(mv)
	if !ok || row.id != "101" || row.subject != "Hello" {
		t.Fatalf("selected row %+v ok %v", row, ok)
	}
	// dd: the first d asks, the second deletes; n? there is no cancel key,
	// the arm expires after two seconds.
	a.curCtx = ctx
	press(a, 'd')
	if len(src.deletedIDs) != 0 || !strings.Contains(a.msg, "press d again") {
		t.Fatalf("first d deleted or msg %q", a.msg)
	}
	press(a, 'd')
	if len(src.deletedIDs) != 1 || src.deletedIDs[0] != "101" {
		t.Fatalf("deleted %v", src.deletedIDs)
	}
	last := src.calls[len(src.calls)-1]
	if last != "delete:work:INBOX:101" {
		t.Fatalf("delete fetched the list again, last call %q", last)
	}
	if a.msg != "deleted 1 message(s) (moved-to-trash)" || mv.level != mailEnvelopes {
		t.Fatalf("msg %q level %d", a.msg, mv.level)
	}
	if text := mailPageText(a); strings.Contains(text, "Hello") || !strings.Contains(text, "Second") || !strings.Contains(text, "Third") {
		t.Fatalf("list after delete: %q", text)
	}
	row, ok = a.mailSelectedRow(mv)
	if !ok || row.id != "102" || a.view.CursorRow != 1 {
		t.Fatalf("cursor after delete: row %d selected %+v ok %v", a.view.CursorRow, row, ok)
	}
	// :move <mailbox> asks y/n; only y moves.
	a.confirm = nil
	if _, err := a.command(ctx, "move Archive"); err != nil {
		t.Fatal(err)
	}
	if a.confirm == nil {
		t.Fatal(":move did not ask")
	}
	a.confirm(keymap.Key{Code: keymap.KeyRune, Rune: 'n'})
	a.confirm = nil
	if len(src.movedTo) != 0 || a.msg != "move cancelled" {
		t.Fatalf("n moved or msg %q", a.msg)
	}
	if _, err := a.command(ctx, "move Archive"); err != nil {
		t.Fatal(err)
	}
	a.confirm(keymap.Key{Code: keymap.KeyRune, Rune: 'y'})
	a.confirm = nil
	if len(src.movedTo) != 1 || src.movedTo[0] != "Archive" || a.msg != "moved 1 message(s) to Archive" {
		t.Fatalf("moved %v msg %q", src.movedTo, a.msg)
	}
	if text := mailPageText(a); strings.Contains(text, "Second") || !strings.Contains(text, "Third") {
		t.Fatalf("list after move: %q", text)
	}
	row, ok = a.mailSelectedRow(mv)
	if !ok || row.id != "103" || a.view.CursorRow != 1 {
		t.Fatalf("cursor after move: row %d selected %+v ok %v", a.view.CursorRow, row, ok)
	}
	// On the message level :move acts on the open message and falls back to the list.
	if err := a.follow(ctx); err != nil {
		t.Fatal(err)
	}
	if mv.level != mailMessage {
		t.Fatalf("not on message level, %d", mv.level)
	}
	row, ok = a.mailSelectedRow(mv)
	if !ok || row.id != "103" {
		t.Fatalf("message-level row %+v ok %v", row, ok)
	}
	if _, err := a.command(ctx, "move Archive"); err != nil {
		t.Fatal(err)
	}
	a.confirm(keymap.Key{Code: keymap.KeyRune, Rune: 'y'})
	a.confirm = nil
	if mv.level != mailEnvelopes {
		t.Fatalf("move from message level left level %d", mv.level)
	}
	// Errors from the engine surface on the status line and keep the list.
	src.deleteErr = fmt.Errorf("message-not-found")
	if err := a.mailDeleteNow(ctx, mv, row); err == nil || !strings.Contains(err.Error(), "message-not-found") {
		t.Fatalf("delete error %v", err)
	}
	mv.dArmedAt = time.Now()
	press(a, 'd')
	if a.msg != "message-not-found" {
		t.Fatalf("error not shown: %q", a.msg)
	}
}

// TestMailPaging: loaded pages stay in the list; :page next appends the next
// page or jumps to one already loaded, :page prev jumps back without
// unloading, :reload starts at the first page again, and going back from a
// message keeps every loaded page and the cursor row.
func TestMailPaging(t *testing.T) {
	src := testSource()
	src.pages["work/INBOX"] = mail.Page{
		Envelopes: []mail.Envelope{{ID: "101", Subject: "Page one"}},
		NextPage:  "tok-2",
		Total:     intPtr(60),
	}
	src.tokenPages = map[string]mail.Page{
		"tok-2": {
			Envelopes: []mail.Envelope{{ID: "102", Subject: "Page two"}},
			NextPage:  "tok-3",
			Total:     intPtr(60),
		},
		"tok-3": {
			Envelopes: []mail.Envelope{{ID: "103", Subject: "Page three"}},
			Total:     intPtr(60),
		},
	}
	src.messages = map[string]mail.Message{"103": sampleMessage()}
	a := mailTestApp(t, src)
	ctx := context.Background()
	a.curCtx = ctx
	if err := a.mailCommand(ctx, "work INBOX"); err != nil {
		t.Fatal(err)
	}
	mv := a.mailHere()
	if !strings.Contains(a.msg, ":page next") || mv.nextPage != "tok-2" {
		t.Fatalf("first page: msg %q next %q", a.msg, mv.nextPage)
	}
	if _, err := a.command(ctx, "page prev"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(a.msg, "first page") {
		t.Fatalf(":page prev on first page: %q", a.msg)
	}
	if _, err := a.command(ctx, "page next"); err != nil {
		t.Fatal(err)
	}
	if mv.pageToken != "tok-2" || mv.pageNum != 2 || !strings.Contains(mailPageText(a), "Page one") || !strings.Contains(mailPageText(a), "Page two") {
		t.Fatalf("after :page next: token %q page %d page %q", mv.pageToken, mv.pageNum, mailPageText(a))
	}
	if a.page.Title != "Mail: INBOX (work), page 2" {
		t.Fatalf("title on page 2 = %q", a.page.Title)
	}
	if !strings.Contains(a.msg, "page 2") || !strings.Contains(a.msg, ":page next") || !strings.Contains(a.msg, ":page prev") {
		t.Fatalf("status on page 2 = %q", a.msg)
	}
	if _, err := a.command(ctx, "page next"); err != nil {
		t.Fatal(err)
	}
	if mv.pageToken != "tok-3" || mv.nextPage != "" || mv.pageNum != 3 {
		t.Fatalf("after second :page next: token %q next %q page %d msg %q", mv.pageToken, mv.nextPage, mv.pageNum, a.msg)
	}
	tokensBefore := len(src.tokenCalls)
	if _, err := a.command(ctx, "page next"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(a.msg, "no more pages") {
		t.Fatalf(":page next on last page: %q", a.msg)
	}
	// :reload drops the loaded later pages and starts at the first page.
	if _, err := a.command(ctx, "reload"); err != nil {
		t.Fatal(err)
	}
	if mv.pageNum != 1 || strings.Contains(mailPageText(a), "Page two") || len(src.tokenCalls) != tokensBefore {
		t.Fatalf("after :reload: page %d tokens %v page %q", mv.pageNum, src.tokenCalls, mailPageText(a))
	}
	// Load both further pages again and open the last envelope.
	for _, cmd := range []string{"page next", "page next"} {
		if _, err := a.command(ctx, cmd); err != nil {
			t.Fatal(err)
		}
	}
	a.view.CursorRow = 3
	if err := a.follow(ctx); err != nil {
		t.Fatal(err)
	}
	if mv.level != mailMessage {
		t.Fatalf("did not open the message, level %d", mv.level)
	}
	calls := len(src.calls)
	if _, err := a.command(ctx, "back"); err != nil {
		t.Fatal(err)
	}
	if mv.level != mailEnvelopes || mv.pageToken != "tok-3" || mv.pageNum != 3 {
		t.Fatalf("after :back: level %d token %q page %d", mv.level, mv.pageToken, mv.pageNum)
	}
	if len(src.calls) != calls {
		t.Fatalf(":back asked the engine again: %v", src.calls[calls:])
	}
	if !strings.Contains(mailPageText(a), "Page one") || !strings.Contains(mailPageText(a), "Page three") || a.view.CursorRow != 3 {
		t.Fatalf("loaded pages or cursor lost after :back: row %d page %q", a.view.CursorRow, mailPageText(a))
	}
	// :page prev only moves the page in front; nothing is unloaded.
	tokens := len(src.tokenCalls)
	if _, err := a.command(ctx, "page prev"); err != nil {
		t.Fatal(err)
	}
	if mv.pageToken != "tok-2" || mv.pageNum != 2 || !strings.Contains(mailPageText(a), "Page three") || len(src.tokenCalls) != tokens {
		t.Fatalf("after :page prev: token %q page %d tokens %v", mv.pageToken, mv.pageNum, src.tokenCalls)
	}
	// Going forward to the already loaded third page asks nothing.
	if _, err := a.command(ctx, "page next"); err != nil {
		t.Fatal(err)
	}
	if mv.pageNum != 3 || len(src.tokenCalls) != tokens {
		t.Fatalf("jump to loaded page: page %d tokens %v", mv.pageNum, src.tokenCalls)
	}
}

// TestMailLoadNextOnDown: pressing down on the last envelope loads the next
// page and moves onto its first row; pages already loaded stay.
func TestMailLoadNextOnDown(t *testing.T) {
	src := testSource()
	src.pages["work/INBOX"] = mail.Page{
		Envelopes: []mail.Envelope{{ID: "101", Subject: "Page one"}},
		NextPage:  "tok-2",
		Total:     intPtr(60),
	}
	src.tokenPages = map[string]mail.Page{
		"tok-2": {
			Envelopes: []mail.Envelope{{ID: "102", Subject: "Page two"}},
			NextPage:  "tok-3",
			Total:     intPtr(60),
		},
		"tok-3": {
			Envelopes: []mail.Envelope{{ID: "103", Subject: "Page three"}},
			Total:     intPtr(60),
		},
	}
	a := mailTestApp(t, src)
	ctx := context.Background()
	a.curCtx = ctx
	if err := a.mailCommand(ctx, "work INBOX"); err != nil {
		t.Fatal(err)
	}
	mv := a.mailHere()
	if a.view.CursorRow != 1 {
		t.Fatalf("cursor starts on %d", a.view.CursorRow)
	}
	press(a, 'j')
	if mv.pageNum != 2 || !strings.Contains(mailPageText(a), "Page one") || !strings.Contains(mailPageText(a), "Page two") {
		t.Fatalf("down did not load page 2: page %d %q", mv.pageNum, mailPageText(a))
	}
	if a.view.CursorRow != 2 {
		t.Fatalf("cursor after load is row %d, want the first new envelope", a.view.CursorRow)
	}
	if !strings.Contains(a.msg, "loaded page 2") {
		t.Fatalf("status after load %q", a.msg)
	}
	press(a, 'j')
	if mv.pageNum != 3 || !strings.Contains(mailPageText(a), "Page three") || a.view.CursorRow != 3 {
		t.Fatalf("second down: page %d row %d %q", mv.pageNum, a.view.CursorRow, mailPageText(a))
	}
	if len(src.tokenCalls) != 2 || src.tokenCalls[0] != "tok-2" || src.tokenCalls[1] != "tok-3" {
		t.Fatalf("tokens fetched: %v", src.tokenCalls)
	}
	// No further token: down stays on the last row and asks nothing.
	press(a, 'j')
	if a.view.CursorRow != 3 || len(src.tokenCalls) != 2 {
		t.Fatalf("down at the real end: row %d tokens %v", a.view.CursorRow, src.tokenCalls)
	}
	// :page prev jumps to the start of the previous loaded page.
	if _, err := a.command(ctx, "page prev"); err != nil {
		t.Fatal(err)
	}
	if mv.pageNum != 2 || a.view.CursorRow != 2 || len(src.tokenCalls) != 2 {
		t.Fatalf("after page prev: page %d row %d tokens %v", mv.pageNum, a.view.CursorRow, src.tokenCalls)
	}
}

// TestHumanSize: decimal, with a comma.
func TestHumanSize(t *testing.T) {
	cases := map[int]string{999: "999 B", 1000: "1,0 KB", 1234: "1,2 KB", 1500000: "1,5 MB"}
	for in, want := range cases {
		if got := humanSize(in); got != want {
			t.Errorf("humanSize(%d) = %q, want %q", in, got, want)
		}
	}
}
