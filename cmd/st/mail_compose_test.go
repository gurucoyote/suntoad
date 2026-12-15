package main

import (
	"context"
	"strings"
	"testing"

	"github.com/gurucoyote/suntoad/internal/browser"
	"github.com/gurucoyote/suntoad/internal/mail"
	"github.com/gurucoyote/suntoad/keymap"
)

// TestComposeTemplates: a reply quotes the original under Re:, a forward
// carries the original header block under Fwd:, and an existing prefix is not
// doubled.
func TestComposeTemplates(t *testing.T) {
	msg := &mail.Message{
		Envelope: mail.Envelope{ID: "101", Subject: "Hello"},
		Headers: mail.Headers{
			From:    []mail.Address{{Name: "Alice", Email: "alice@example.org"}},
			To:      []mail.Address{{Name: "Bob", Email: "bob@example.org"}},
			Subject: "Hello",
		},
		Text: "line one\nline two",
	}
	from := mail.Address{Name: "Martin", Email: "martin@example.org"}

	reply := composeTemplate(composeReply, msg, from)
	for _, want := range []string{
		"From: Martin <martin@example.org>",
		"To: Alice <alice@example.org>",
		"Subject: Re: Hello",
		"> line one",
		"> line two",
	} {
		if !strings.Contains(reply, want) {
			t.Errorf("reply template lacks %q:\n%s", want, reply)
		}
	}
	fwd := composeTemplate(composeForward, msg, from)
	for _, want := range []string{
		"Subject: Fwd: Hello",
		"---------- Forwarded message ----------",
		"From: Alice <alice@example.org>",
		"line one",
	} {
		if !strings.Contains(fwd, want) {
			t.Errorf("forward template lacks %q:\n%s", want, fwd)
		}
	}
	if got := replySubject("Re: already"); got != "Re: already" {
		t.Errorf("replySubject doubled the prefix: %q", got)
	}
	if got := forwardSubject("Fwd: already"); got != "Fwd: already" {
		t.Errorf("forwardSubject doubled the prefix: %q", got)
	}
	if got := quoteText("a\n\nb"); got != "> a\n>\n> b" {
		t.Errorf("quoteText = %q", got)
	}
	// A message with only HTML is quoted as text.
	htmlOnly := *msg
	htmlOnly.Text = ""
	htmlOnly.HTML = "<p>Hi <b>there</b></p>"
	if q := composeTemplate(composeReply, &htmlOnly, from); !strings.Contains(q, "> Hi") {
		t.Errorf("HTML body not quoted:\n%s", q)
	}
}

// TestParseCompose: header lines become the Draft, the rest the body; an
// encoded subject is decoded and a missing To stays empty.
func TestParseCompose(t *testing.T) {
	text := "From: Martin <martin@example.org>\n" +
		"To: alice@example.org, Bob <bob@example.org>\n" +
		"Cc: \n" +
		"Subject: =?utf-8?q?Gr=C3=BC=C3=9Fe?=\n" +
		"X-Unknown: ignored\n" +
		"\n" +
		"Hallo Bob\nzweite Zeile\n"
	d, err := parseCompose(text)
	if err != nil {
		t.Fatal(err)
	}
	if d.From.Email != "martin@example.org" || d.From.Name != "Martin" {
		t.Fatalf("From = %+v", d.From)
	}
	if len(d.To) != 2 || d.To[0].Email != "alice@example.org" || d.To[1].Name != "Bob" {
		t.Fatalf("To = %+v", d.To)
	}
	if d.Subject != "Grüße" {
		t.Fatalf("Subject = %q", d.Subject)
	}
	if d.Body != "Hallo Bob\nzweite Zeile" {
		t.Fatalf("Body = %q", d.Body)
	}
	if _, err := parseCompose("From: a@example.org\nnot a header\n\nx"); err == nil {
		t.Fatal("malformed header line accepted")
	}
	if _, err := parseCompose("To: not an address\n\nx"); err == nil {
		t.Fatal("malformed address accepted")
	}
}

// TestMailSendNow: the receipt lands on the status line and the compose buffer
// is closed; an adapter error with code is shown and keeps the buffer.
func TestMailSendNow(t *testing.T) {
	src := testSource()
	a := mailTestApp(t, src)
	ctx := context.Background()
	back := &buffer{page: a.page, name: "behind"}
	a.bufs = append(a.bufs, back)
	b := &buffer{page: a.page, name: "compose", compose: &mailCompose{account: "work", src: src}}
	a.bufs = append(a.bufs, b)
	a.cur = len(a.bufs) - 1
	raw := []byte("From: martin@example.org\r\nTo: alice@example.org\r\nSubject: x\r\n\r\nbody\r\n")
	a.mailSendNow(ctx, b, raw)
	if string(src.sentRaw) != string(raw) {
		t.Fatal("raw message did not reach the adapter")
	}
	if !strings.Contains(a.msg, "sent id=sent-1") || !strings.Contains(a.msg, "sent=true") || !strings.Contains(a.msg, "errors=0") {
		t.Fatalf("receipt = %q", a.msg)
	}
	if len(a.bufs) != 2 || a.cur != len(a.bufs)-1 {
		t.Fatalf("compose buffer not closed: %d buffers, cur %d", len(a.bufs), a.cur)
	}

	src.sendErr = &mail.Error{Code: "recipient-refused", Message: "recipient refused"}
	b2 := &buffer{page: a.page, name: "compose", compose: &mailCompose{account: "work", src: src}}
	a.bufs = append(a.bufs, b2)
	a.cur = len(a.bufs) - 1
	a.mailSendNow(ctx, b2, raw)
	if !strings.Contains(a.msg, "recipient-refused") {
		t.Fatalf("error status = %q", a.msg)
	}
	if len(a.bufs) != 3 {
		t.Fatalf("buffer closed on error: %d buffers", len(a.bufs))
	}
}

// TestReplyCommandOpensCompose: :reply on a message opens a compose buffer
// with the quoted original in the editor; the key R does not any more (R is
// the source view outside mail).
func TestReplyKeyOpensCompose(t *testing.T) {
	a, src := readApp(t)
	src.messages["101"] = sampleMessage()
	if err := a.follow(context.Background()); err != nil {
		t.Fatal(err)
	}
	bufsBefore := len(a.bufs)
	press(a, 'R')
	if len(a.bufs) != bufsBefore {
		t.Fatalf("R still opened %d buffers", len(a.bufs)-bufsBefore)
	}
	if _, err := a.command(context.Background(), "reply"); err != nil {
		t.Fatal(err)
	}
	if len(a.bufs) != bufsBefore+1 {
		t.Fatalf(":reply opened %d buffers", len(a.bufs)-bufsBefore)
	}
	b := a.bufs[a.cur]
	if b.compose == nil || b.compose.account != "work" {
		t.Fatalf("compose = %+v", b.compose)
	}
	if a.edit == nil {
		t.Fatal("editor not open in compose buffer")
	}
	text := composeText(b, a.edit)
	if !strings.Contains(text, "Subject: Re: Hello") || !strings.Contains(text, "> Hello body") {
		t.Fatalf("compose text:\n%s", text)
	}
}

// TestMailSendAsksFirst: :send builds the raw message and waits for y; only
// then does it reach the adapter.
func TestMailSendAsksFirst(t *testing.T) {
	src := testSource()
	a := mailTestApp(t, src)
	back := &buffer{page: a.page, name: "behind"}
	a.bufs = append(a.bufs, back)
	srcDoc := &browser.Source{
		Lines: []string{"From: Martin <martin@example.org>", "To: alice@example.org", "Cc: ", "Subject: Hi", "", "Body text"},
		Ends:  []string{"\n", "\n", "\n", "\n", "\n", "\n"},
	}
	page := &browser.Page{Title: "mail: new", Src: srcDoc, Built: true}
	b := &buffer{page: page, name: "mail: new", compose: &mailCompose{account: "work", src: src}}
	a.bufs = append(a.bufs, b)
	a.cur = len(a.bufs) - 1
	ctx := context.Background()
	if err := a.mailSend(ctx); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(a.msg, "send to alice@example.org?") {
		t.Fatalf("confirmation = %q", a.msg)
	}
	if src.sentRaw != nil {
		t.Fatal("message sent before the answer")
	}
	if a.confirm == nil {
		t.Fatal("no confirmation asked")
	}
	// any other key cancels
	a.confirm(keymap.Key{Code: keymap.KeyRune, Rune: 'n'})
	if src.sentRaw != nil || !strings.Contains(a.msg, "cancelled") {
		t.Fatalf("cancel: raw %q msg %q", src.sentRaw, a.msg)
	}
	a.confirm = nil
	if err := a.mailSend(ctx); err != nil {
		t.Fatal(err)
	}
	a.confirm(keymap.Key{Code: keymap.KeyRune, Rune: 'y'})
	if src.sentRaw == nil {
		t.Fatal("y did not send")
	}
	raw := string(src.sentRaw)
	for _, want := range []string{"From: Martin <martin@example.org>", "To: alice@example.org", "Subject: Hi", "Body text"} {
		if !strings.Contains(raw, want) {
			t.Errorf("raw lacks %q:\n%s", want, raw)
		}
	}
	if len(a.bufs) != 2 {
		t.Fatalf("compose buffer not closed after send: %d", len(a.bufs))
	}
}

// TestNewCommandOnEnvelopeList: :new starts a new message for the account in
// view; the key n does nothing to the compose buffer (it stays the normal n,
// the next search match).
func TestNewCommandOnEnvelopeList(t *testing.T) {
	a, _ := readApp(t)
	bufsBefore := len(a.bufs)
	press(a, 'n')
	if len(a.bufs) != bufsBefore || a.bufs[a.cur].compose != nil {
		t.Fatalf("n must not open compose, buffers %d -> %d", bufsBefore, len(a.bufs))
	}
	if done, err := a.command(context.Background(), "new"); done || err != nil {
		t.Fatalf(":new in mail view: done %v err %v", done, err)
	}
	if len(a.bufs) != bufsBefore+1 {
		t.Fatalf(":new opened %d buffers", len(a.bufs)-bufsBefore)
	}
	b := a.bufs[a.cur]
	if b.compose == nil || b.compose.account != "work" {
		t.Fatalf("compose = %+v", b.compose)
	}
	text := composeText(b, a.edit)
	if !strings.Contains(text, "Subject: ") || strings.Contains(text, "Re:") {
		t.Fatalf("new compose template:\n%s", text)
	}
	// Outside the mail view :new stays the empty text buffer.
	other := newTestApp(t, textLines(1))
	if done, err := other.command(context.Background(), "new"); done || err != nil {
		t.Fatalf(":new outside mail: done %v err %v", done, err)
	}
	if other.bufs[other.cur].compose != nil {
		t.Fatal(":new outside mail created a mail compose buffer")
	}
}
