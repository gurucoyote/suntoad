package mail

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"mime"
	"net/mail"
	"strings"
	"time"
)

// Draft is one message to send: the headers the compose buffer carries and
// the body as prose. BuildMessage turns it into a raw RFC 5322 message, the
// form `himalaya message send` takes on standard input.
type Draft struct {
	From    Address
	To      []Address
	Cc      []Address
	Bcc     []Address
	Subject string
	Body    string
}

// BuildMessage lays a Draft out as RFC 5322: CRLF line endings, a Date and a
// Message-ID when the draft has none, encoded subject and display names, and a
// UTF-8 text/plain body.
func BuildMessage(d Draft) []byte {
	var b strings.Builder
	if d.From.Email != "" || d.From.Name != "" {
		fmt.Fprintf(&b, "From: %s\r\n", formatAddress(d.From))
	}
	writeAddressHeader(&b, "To", d.To)
	writeAddressHeader(&b, "Cc", d.Cc)
	writeAddressHeader(&b, "Bcc", d.Bcc)
	fmt.Fprintf(&b, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", d.Subject))
	fmt.Fprintf(&b, "Date: %s\r\n", time.Now().Format(time.RFC1123Z))
	fmt.Fprintf(&b, "Message-ID: %s\r\n", newMessageID(d.From))
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=utf-8\r\n")
	b.WriteString("Content-Transfer-Encoding: 8bit\r\n")
	b.WriteString("\r\n")
	body := strings.ReplaceAll(d.Body, "\r\n", "\n")
	body = strings.ReplaceAll(body, "\r", "\n")
	body = strings.ReplaceAll(body, "\n", "\r\n")
	if body != "" && !strings.HasSuffix(body, "\r\n") {
		body += "\r\n"
	}
	b.WriteString(body)
	return []byte(b.String())
}

func writeAddressHeader(b *strings.Builder, name string, addrs []Address) {
	if len(addrs) == 0 {
		return
	}
	parts := make([]string, 0, len(addrs))
	for _, a := range addrs {
		parts = append(parts, formatAddress(a))
	}
	fmt.Fprintf(b, "%s: %s\r\n", name, strings.Join(parts, ", "))
}

func formatAddress(a Address) string {
	if a.Name == "" {
		return a.Email
	}
	// Plain ASCII names read as they are; anything needing quoting or an
	// encoded word goes through net/mail.
	if isPlainASCII(a.Name) && !strings.ContainsAny(a.Name, `",()<>@;:\.[]`) {
		return a.Name + " <" + a.Email + ">"
	}
	return (&mail.Address{Name: a.Name, Address: a.Email}).String()
}

func isPlainASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 32 || s[i] > 126 {
			return false
		}
	}
	return true
}

func newMessageID(from Address) string {
	domain := "localhost"
	if i := strings.LastIndexByte(from.Email, '@'); i >= 0 && i+1 < len(from.Email) {
		domain = from.Email[i+1:]
	}
	var rnd [8]byte
	_, _ = rand.Read(rnd[:])
	return fmt.Sprintf("<%d.%s@%s>", time.Now().UnixNano(), hex.EncodeToString(rnd[:]), domain)
}
