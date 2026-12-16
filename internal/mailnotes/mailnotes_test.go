package mailnotes

import (
	"errors"
	"io"
	"net/mail"
	"strings"
	"testing"
)

func fixtureMessage() []byte {
	return []byte(
		"From: Example Author <author@example.org>\r\n" +
			"Subject: =?utf-8?q?Einkauf_Gr=C3=BC=C3=9Fe?=\r\n" +
			"Date: Wed, 26 Aug 2026 12:00:00 +0000\r\n" +
			"X-Mail-Created-Date: Wed, 26 Aug 2026 12:00:00 +0000\r\n" +
			"X-Uniform-Type-Identifier: com.apple.mail-note\r\n" +
			"X-Universally-Unique-Identifier: 11111111-2222-4333-8444-555555555555\r\n" +
			"Message-Id: <apple-note-fixture@example.org>\r\n" +
			"X-Custom: keep me\r\n" +
			"X-Folded: first\r\n" +
			" second\r\n" +
			"MIME-Version: 1.0\r\n" +
			"Content-Type: text/html; charset=utf-8\r\n" +
			"Content-Transfer-Encoding: 8bit\r\n" +
			"\r\n" +
			`<!DOCTYPE html><html><head><meta charset="utf-8"></head><body style="word-wrap: break-word;">Einkauf<div>Milch</div><div>Brot</div></body></html>`,
	)
}

func fixtureNote(t *testing.T) *Note {
	t.Helper()
	n, err := Parse(fixtureMessage())
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return n
}

func TestParseNoteEnvelopeAndBody(t *testing.T) {
	raw := fixtureMessage()
	note := fixtureNote(t)

	if note.UUID != "11111111-2222-4333-8444-555555555555" {
		t.Errorf("UUID = %q", note.UUID)
	}
	if note.Title != "Einkauf Grüße" {
		t.Errorf("Title = %q", note.Title)
	}
	if note.From != "Example Author <author@example.org>" {
		t.Errorf("From = %q", note.From)
	}
	if note.Created != "Wed, 26 Aug 2026 12:00:00 +0000" {
		t.Errorf("Created = %q", note.Created)
	}
	wantHTML := `<!DOCTYPE html><html><head><meta charset="utf-8"></head><body style="word-wrap: break-word;">Einkauf<div>Milch</div><div>Brot</div></body></html>`
	if note.HTML != wantHTML {
		t.Errorf("HTML = %q", note.HTML)
	}
	if got, want := note.RawSHA256, Digest(raw); got != want || got == "" {
		t.Errorf("RawSHA256 = %q, want %q", got, want)
	}
	if string(note.Raw()) != string(raw) {
		t.Error("Raw does not return the original bytes")
	}
	if got := note.Editability(); !got.Editable || got.Reason != "" || !strings.Contains(got.Markdown, "Einkauf") || !strings.Contains(got.Markdown, "Milch") {
		t.Errorf("Editability = %+v", got)
	}
}

func TestEditedKeepsEnvelopeAndWrapper(t *testing.T) {
	note := fixtureNote(t)
	oldID := messageID(t, note.Raw())
	body := "# Überschrift\n\n**fett** und *kursiv* mit [Link](https://example.org/a)\n\n- eins\n- zwei\n\n> Zitat\n"
	raw, err := note.Edited("Neuer Titel", body)
	if err != nil {
		t.Fatalf("Edited: %v", err)
	}
	if hasBareLF(raw) {
		t.Error("built message contains bare LF")
	}
	if !strings.Contains(string(raw), "Content-Transfer-Encoding: quoted-printable\r\n") {
		t.Error("built message is not quoted-printable")
	}
	msg, err := mail.ReadMessage(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatalf("ReadMessage: %v", err)
	}
	if newID := msg.Header.Get("Message-ID"); newID == "" || newID == oldID {
		t.Errorf("Message-ID not renewed: old %q new %q", oldID, newID)
	}
	text, err := io.ReadAll(msg.Body)
	if err != nil {
		t.Fatal(err)
	}
	_ = text

	next, err := Parse(raw)
	if err != nil {
		t.Fatalf("Parse edited: %v", err)
	}
	if next.UUID != note.UUID {
		t.Errorf("UUID changed: %q -> %q", note.UUID, next.UUID)
	}
	if next.Created != note.Created {
		t.Errorf("Created changed: %q -> %q", note.Created, next.Created)
	}
	if next.Title != "Neuer Titel" {
		t.Errorf("Title = %q", next.Title)
	}
	if next.From != note.From {
		t.Errorf("From = %q", next.From)
	}
	if !strings.Contains(string(raw), "X-Custom: keep me\r\n") || !strings.Contains(string(raw), "X-Folded: first\r\n second\r\n") {
		t.Errorf("unknown headers not preserved in raw:\n%s", raw)
	}
	for _, want := range []string{
		`<h1>Überschrift</h1>`,
		"<strong>fett</strong>",
		"<em>kursiv</em>",
		`<a href="https://example.org/a">Link</a>`,
		"<li>eins</li>",
		"<blockquote>",
	} {
		if !strings.Contains(next.HTML, want) {
			t.Errorf("edited HTML lacks %q:\n%s", want, next.HTML)
		}
	}
	prefix := `<!DOCTYPE html><html><head><meta charset="utf-8"></head><body style="word-wrap: break-word;">`
	if !strings.HasPrefix(next.HTML, prefix) || !strings.HasSuffix(next.HTML, "</body></html>") {
		t.Errorf("wrapper changed:\n%s", next.HTML)
	}
}

func TestNewNoteBuildsAndRoundTrips(t *testing.T) {
	const html = `<!DOCTYPE html><html><head><meta charset="utf-8"></head><body><h1>Titel</h1><p>Text mit ä</p></body></html>`
	note, err := New("Grüße & Test", "Example Author <author@example.org>", html)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	raw, err := note.Build()
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if hasBareLF(raw) {
		t.Error("built message contains bare LF")
	}
	if !strings.Contains(string(raw), "Subject: =?utf-8?") {
		t.Errorf("subject is not RFC 2047 encoded:\n%s", raw)
	}
	if !strings.Contains(string(raw), "Content-Type: text/html; charset=utf-8\r\n") {
		t.Error("missing text/html content type")
	}
	if !strings.Contains(string(raw), "Content-Transfer-Encoding: quoted-printable\r\n") {
		t.Error("missing quoted-printable encoding")
	}
	if !strings.Contains(string(raw), "X-Uniform-Type-Identifier: com.apple.mail-note\r\n") {
		t.Error("missing Apple note type")
	}
	next, err := Parse(raw)
	if err != nil {
		t.Fatalf("Parse built: %v", err)
	}
	if next.UUID == "" || next.UUID != note.UUID {
		t.Errorf("UUID = %q, want %q", next.UUID, note.UUID)
	}
	if next.Title != "Grüße & Test" || next.From != note.From || next.Created != note.Created {
		t.Errorf("roundtrip fields = %q / %q / %q", next.Title, next.From, next.Created)
	}
	if next.HTML != html {
		t.Errorf("HTML changed:\n got %q\nwant %q", next.HTML, html)
	}
	if got := next.Editability(); !got.Editable || !strings.Contains(got.Markdown, "# Titel") || !strings.Contains(got.Markdown, "Text mit ä") {
		t.Errorf("Editability = %+v", got)
	}

	raw2, err := note.Build()
	if err != nil {
		t.Fatal(err)
	}
	if messageID(t, raw) == messageID(t, raw2) {
		t.Error("Build reused the same Message-ID")
	}
}

func TestParseRejectsNonAppleNote(t *testing.T) {
	raw := []byte("From: author@example.org\r\nSubject: hi\r\nContent-Type: text/plain\r\n\r\nhi\r\n")
	if _, err := Parse(raw); !errors.Is(err, ErrNotNote) {
		t.Errorf("Parse non-note error = %v, want ErrNotNote", err)
	}
}

func TestReadOnlyNotesGiveReason(t *testing.T) {
	cases := []struct {
		name string
		raw  []byte
		want string
	}{
		{name: "missing UUID", raw: noteWith(noteHeaders{"X-Universally-Unique-Identifier": ""}, `<html><body><p>Text</p></body></html>`), want: "UUID"},
		{name: "invalid UUID", raw: noteWith(noteHeaders{"X-Universally-Unique-Identifier": "not-a-uuid"}, `<html><body><p>Text</p></body></html>`), want: "UUID"},
		{name: "table", raw: noteWith(nil, `<html><body><table><tr><td>a</td><td>b</td></tr></table></body></html>`), want: "table"},
		{name: "image", raw: noteWith(nil, `<html><body><p>x</p><img src="https://example.org/b.png" alt="Bild"></body></html>`), want: "image"},
		{name: "object", raw: noteWith(nil, `<html><body><p>Foto</p><object type="application/x-apple-msg-attachment" data="cid:foto"></object></body></html>`), want: "object"},
		{name: "style element", raw: noteWith(nil, `<html><head><style>b{color:red}</style></head><body><p>Text</p></body></html>`), want: "style"},
		{name: "style attribute in body", raw: noteWith(nil, `<html><body><p style="color:red">Text</p></body></html>`), want: "style"},
		{name: "unknown tag", raw: noteWith(nil, `<html><body><span>Text</span></body></html>`), want: "span"},
		{name: "missing created date", raw: noteWith(noteHeaders{"X-Mail-Created-Date": ""}, `<html><body><p>Text</p></body></html>`), want: "Created"},
		{name: "multipart/related", raw: multipartNoteWithImage(), want: "multipart"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			note, err := Parse(c.raw)
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			got := note.Editability()
			if got.Editable {
				t.Errorf("note is editable, want read-only")
			}
			if !strings.Contains(strings.ToLower(got.Reason), strings.ToLower(c.want)) {
				t.Errorf("reason = %q, want containing %q", got.Reason, c.want)
			}
			if _, err := note.Edited("Titel", "Text"); !errors.Is(err, ErrReadOnly) {
				t.Errorf("Edited error = %v, want ErrReadOnly", err)
			}
		})
	}
}

func TestUnderlineRoundTrips(t *testing.T) {
	note, err := Parse(noteWith(nil, `<html><body><p>Bitte <u>wichtig</u> lesen</p></body></html>`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	edit := note.Editability()
	if !edit.Editable || !strings.Contains(edit.Markdown, "<u>wichtig</u>") {
		t.Fatalf("Editability = %+v", edit)
	}
	raw, err := note.Edited("Titel", edit.Markdown)
	if err != nil {
		t.Fatalf("Edited: %v", err)
	}
	next, err := Parse(raw)
	if err != nil {
		t.Fatalf("Parse edited: %v", err)
	}
	if !strings.Contains(next.HTML, "<u>wichtig</u>") {
		t.Errorf("underline lost:\n%s", next.HTML)
	}
}

func TestEditedRejectsUnsupportedMarkdown(t *testing.T) {
	note := fixtureNote(t)
	for _, md := range []string{"#### zu tief\n", "![Bild](https://example.org/b.png)\n"} {
		if _, err := note.Edited("Titel", md); err == nil {
			t.Errorf("Edited(%q) succeeded, want error", md)
		}
	}
}

func TestTitleGuard(t *testing.T) {
	if _, err := New("a\r\nBcc: example@example.org", "author@example.org", `<html><body>x</body></html>`); err == nil {
		t.Error("New accepted a title with a line break")
	}
	if _, err := New("", "author@example.org", `<html><body>x</body></html>`); err == nil {
		t.Error("New accepted an empty title")
	}
	note := fixtureNote(t)
	if _, err := note.Edited("a\nb", "Text"); err == nil {
		t.Error("Edited accepted a title with a line break")
	}
}

func noteWith(overrides noteHeaders, html string) []byte {
	headers := noteHeaders{
		"From":                            "Example Author <author@example.org>",
		"Subject":                         "Titel",
		"Date":                            "Wed, 26 Aug 2026 12:00:00 +0000",
		"X-Mail-Created-Date":             "Wed, 26 Aug 2026 12:00:00 +0000",
		"X-Uniform-Type-Identifier":       "com.apple.mail-note",
		"X-Universally-Unique-Identifier": "11111111-2222-4333-8444-555555555555",
		"Message-Id":                      "<note@example.org>",
		"MIME-Version":                    "1.0",
		"Content-Type":                    "text/html; charset=utf-8",
		"Content-Transfer-Encoding":       "8bit",
	}
	for k, v := range overrides {
		headers[k] = v
	}
	var b strings.Builder
	for _, name := range []string{
		"From", "Subject", "Date", "X-Mail-Created-Date",
		"X-Uniform-Type-Identifier", "X-Universally-Unique-Identifier", "Message-Id",
		"MIME-Version", "Content-Type", "Content-Transfer-Encoding",
	} {
		if v := headers[name]; v != "" {
			b.WriteString(name + ": " + v + "\r\n")
		}
	}
	b.WriteString("\r\n")
	b.WriteString(html)
	return []byte(b.String())
}

func multipartNoteWithImage() []byte {
	const boundary = "example-boundary"
	raw := "From: Example Author <author@example.org>\r\n" +
		"Subject: Foto\r\n" +
		"Date: Wed, 26 Aug 2026 12:00:00 +0000\r\n" +
		"X-Mail-Created-Date: Wed, 26 Aug 2026 12:00:00 +0000\r\n" +
		"X-Uniform-Type-Identifier: com.apple.mail-note\r\n" +
		"X-Universally-Unique-Identifier: 11111111-2222-4333-8444-555555555555\r\n" +
		"Message-Id: <photo@example.org>\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: multipart/related; boundary=\"" + boundary + "\"\r\n" +
		"\r\n" +
		"--" + boundary + "\r\n" +
		"Content-Type: text/html; charset=utf-8\r\n" +
		"Content-Transfer-Encoding: 8bit\r\n" +
		"\r\n" +
		`<html><body><p>Foto</p><object type="application/x-apple-msg-attachment" data="cid:foto"></object></body></html>` + "\r\n" +
		"--" + boundary + "\r\n" +
		"Content-Type: image/png\r\n" +
		"Content-Transfer-Encoding: base64\r\n" +
		"Content-ID: <foto>\r\n" +
		"\r\niVBORw0KGgo=\r\n" +
		"--" + boundary + "--\r\n"
	return []byte(raw)
}

type noteHeaders map[string]string

func hasBareLF(raw []byte) bool {
	return strings.Contains(strings.ReplaceAll(string(raw), "\r\n", ""), "\n")
}

func messageID(t *testing.T, raw []byte) string {
	t.Helper()
	msg, err := mail.ReadMessage(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatalf("ReadMessage: %v", err)
	}
	return msg.Header.Get("Message-ID")
}
