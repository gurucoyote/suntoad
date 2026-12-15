package mail

import (
	"io"
	"mime"
	"net/mail"
	"strings"
	"testing"
)

// TestBuildMessageRoundTrips: what BuildMessage writes is a valid RFC 5322
// message that net/mail reads back with the same headers and body.
func TestBuildMessageRoundTrips(t *testing.T) {
	d := Draft{
		From:    Address{Name: "Märty Muster", Email: "martin@example.org"},
		To:      []Address{{Name: "Alice", Email: "alice@example.org"}},
		Cc:      []Address{{Email: "cc@example.org"}},
		Bcc:     []Address{{Email: "bcc@example.org"}},
		Subject: "Grüße aus dem Terminal",
		Body:    "Zeile eins\nZeile zwei",
	}
	raw := BuildMessage(d)
	if !strings.Contains(string(raw), "\r\n") {
		t.Fatal("no CRLF line endings")
	}
	if strings.Contains(strings.ReplaceAll(string(raw), "\r\n", ""), "\n") {
		t.Fatal("bare LF left in the message")
	}
	msg, err := mail.ReadMessage(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatalf("not a valid message: %v", err)
	}
	from, err := msg.Header.AddressList("From")
	if err != nil || len(from) != 1 || from[0].Address != "martin@example.org" || from[0].Name != "Märty Muster" {
		t.Fatalf("From = %+v, err %v", from, err)
	}
	to, err := msg.Header.AddressList("To")
	if err != nil || len(to) != 1 || to[0].Address != "alice@example.org" {
		t.Fatalf("To = %+v, err %v", to, err)
	}
	if subj, err := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject")); err != nil || subj != "Grüße aus dem Terminal" {
		t.Fatalf("Subject = %q, err %v", subj, err)
	}
	if msg.Header.Get("Message-ID") == "" || msg.Header.Get("Date") == "" {
		t.Fatal("Message-ID or Date missing")
	}
	if ct := msg.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") || !strings.Contains(ct, "utf-8") {
		t.Fatalf("Content-Type = %q", ct)
	}
	body, err := io.ReadAll(msg.Body)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(body); got != "Zeile eins\r\nZeile zwei\r\n" {
		t.Fatalf("body = %q", got)
	}
}
