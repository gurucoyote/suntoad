package main

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/gurucoyote/suntoad/internal/browser"
	"github.com/gurucoyote/suntoad/internal/mail"
)

// fakeMailSource is a mail.Source with canned answers; only the methods the
// mail buffer calls are filled in.
type fakeMailSource struct {
	mail.Source
	accounts []mail.Account
	boxes    map[string][]mail.Mailbox
	pages    map[string]mail.Page
	calls    []string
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
	f.calls = append(f.calls, "envelopes:"+account+":"+opts.Mailbox)
	return f.pages[account+"/"+opts.Mailbox], nil
}

func (f *fakeMailSource) Download(context.Context, string, string, string, string, io.Writer) (int64, error) {
	return 0, nil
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

// TestMailAccountsAndDrillDown: :mail lists the accounts, Enter opens the
// mailboxes, Enter again the envelopes of the mailbox.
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
	if !strings.Contains(text, "* work") || !strings.Contains(text, "gmail") {
		t.Fatalf("the account list is %q", text)
	}

	mv := a.mailHere()
	if mv == nil {
		t.Fatal("no mail view in front after :mail")
	}
	if err := a.mailEnter(ctx, mv); err != nil {
		t.Fatal(err)
	}
	if mv.level != mailMailboxes || mv.account != "work" {
		t.Fatalf("after Enter up: level %d account %q", mv.level, mv.account)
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
	text = mailPageText(a)
	if !strings.Contains(text, "Hello") || !strings.Contains(text, "[attachment]") ||
		!strings.Contains(text, "[unread]") || !strings.Contains(text, "(no subject)") ||
		!strings.Contains(text, "bob@example.org") {
		t.Fatalf("the envelope list is %q", text)
	}
}

// TestMailEnvelopeRow: a seen envelope has no unread mark; date, sender and
// subject stay in one line.
func TestMailEnvelopeRow(t *testing.T) {
	row := envelopeRow(mail.Envelope{
		Subject: "Subject",
		From:    []mail.Address{{Name: "Alice", Email: "alice@example.org"}},
		Flags:   []string{"seen"},
		Date:    time.Date(2026, 12, 15, 12, 0, 0, 0, time.Local),
	})
	if strings.Contains(row, "[unread]") || strings.Contains(row, "[attachment]") {
		t.Fatalf("marks on a plain seen message: %q", row)
	}
	if !strings.HasPrefix(row, "2026-12-15 12:00") || !strings.Contains(row, "Alice") {
		t.Fatalf("row %q", row)
	}
}

// TestMailKeysNextAccountReloadClose: a moves to the next account's mailboxes,
// r reloads the same level, q closes the buffer when another one is behind.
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
	press(a, 'a')
	if mv.account != "gmail" || mv.level != mailMailboxes {
		t.Fatalf("after a: account %q level %d", mv.account, mv.level)
	}
	before := len(src.calls)
	press(a, 'r')
	if len(src.calls) <= before {
		t.Fatal("r did not ask the engine again")
	}
	press(a, 'q')
	if len(a.bufs) != 1 || a.cur != 0 {
		t.Fatalf("after q: %d buffers, cur %d", len(a.bufs), a.cur)
	}
	if a.mailHere() != nil {
		t.Fatal("the restored buffer still reads as a mail page")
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

// TestMailCloseLastBuffer: q on the only buffer says where quitting is.
func TestMailCloseLastBuffer(t *testing.T) {
	a := mailTestApp(t, testSource())
	if err := a.mailCommand(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	press(a, 'q')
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
