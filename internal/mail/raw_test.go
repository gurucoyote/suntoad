package mail

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRawMailboxStatus(t *testing.T) {
	h, logPath := newFake(t)
	st, err := h.MailboxStatus(context.Background(), "work", "Notes")
	if err != nil {
		t.Fatal(err)
	}
	if st.Messages != 4 || st.UIDNext != 12 || st.UIDValidity != 1769361360 {
		t.Errorf("status = %+v", st)
	}
	calls := readArgs(t, logPath)
	if !hasSeq(calls[0], "-a", "work", "imap", "status", "Notes", "--json") {
		t.Errorf("args = %v", calls[0])
	}
}

func TestRawMailboxStatusRefusal(t *testing.T) {
	h, _ := newFake(t)
	_, err := h.MailboxStatus(context.Background(), "work", "Missing")
	var me *Error
	if !errors.As(err, &me) {
		t.Fatalf("error type %T: %v", err, err)
	}
	if me.Code != "imap-no" || !strings.Contains(me.Message, "mailbox does not exist") {
		t.Errorf("error = %+v", me)
	}
}

func TestRawMessageFetchesBodyFlagsAndUIDValidity(t *testing.T) {
	h, logPath := newFake(t)
	msg, err := h.RawMessage(context.Background(), "work", "Notes", 7)
	if err != nil {
		t.Fatal(err)
	}
	const wantRaw = "From: Example Author <author@example.org>\r\n" +
		"Subject: Note\r\n" +
		"X-Uniform-Type-Identifier: com.apple.mail-note\r\n" +
		"X-Universally-Unique-Identifier: 11111111-2222-4333-8444-555555555555\r\n" +
		"Content-Type: text/html; charset=utf-8\r\n" +
		"\r\n" +
		"<html><body><p>Text</p></body></html>"
	if string(msg.Raw) != wantRaw {
		t.Errorf("raw = %q", msg.Raw)
	}
	if msg.UID != 7 || msg.UIDValidity != 1769361360 || len(msg.Flags) != 1 || msg.Flags[0] != `\Seen` {
		t.Errorf("message = %+v", msg)
	}
	calls := readArgs(t, logPath)
	if len(calls) != 2 {
		t.Fatalf("calls = %v", calls)
	}
	if !hasSeq(calls[0], "-a", "work", "imap", "status", "Notes", "--json") {
		t.Errorf("status args = %v", calls[0])
	}
	if !hasSeq(calls[1], "-a", "work", "imap", "fetch", "-m", "Notes", "--body", "--flags", "7", "--json") {
		t.Errorf("fetch args = %v", calls[1])
	}
}

func TestAppendRawPassesBytesAndReadsAppendUID(t *testing.T) {
	h, logPath := newFake(t)
	stdinPath := filepath.Join(t.TempDir(), "append.eml")
	t.Setenv("MAIL_FAKE_STDIN", stdinPath)
	raw := []byte("From: author@example.org\r\nSubject: Note\r\n\r\nText\r\n")
	res, err := h.AppendRaw(context.Background(), "work", "Notes", raw)
	if err != nil {
		t.Fatal(err)
	}
	if res.UID != 42 || res.UIDValidity != 1769361360 || res.Exists != 5 {
		t.Errorf("append result = %+v", res)
	}
	got, err := os.ReadFile(stdinPath)
	if err != nil {
		t.Fatalf("fake did not see stdin: %v", err)
	}
	if !bytes.Equal(got, raw) {
		t.Errorf("stdin = %q, want %q", got, raw)
	}
	calls := readArgs(t, logPath)
	if !hasSeq(calls[0], "-a", "work", "imap", "append", "-f", `\Seen`, "Notes", "--json") {
		t.Errorf("args = %v", calls[0])
	}
}

func TestAppendRawRequiresAppendUID(t *testing.T) {
	h, _ := newFake(t)
	_, err := h.AppendRaw(context.Background(), "work", "NoAppendUID", []byte("raw"))
	var me *Error
	if !errors.As(err, &me) {
		t.Fatalf("error type %T: %v", err, err)
	}
	if me.Code != "imap-missing-appenduid" || !strings.Contains(me.Message, "APPENDUID") {
		t.Errorf("error = %+v", me)
	}
}

func TestAppendRawRefusal(t *testing.T) {
	h, _ := newFake(t)
	_, err := h.AppendRaw(context.Background(), "work", "RefuseAppend", []byte("raw"))
	var me *Error
	if !errors.As(err, &me) || me.Code != "imap-no" || !strings.Contains(me.Message, "append failed") {
		t.Errorf("error = %v", err)
	}
}

func TestExpungeUIDTargetsOnlyGivenUID(t *testing.T) {
	h, logPath := newFake(t)
	if err := h.ExpungeUID(context.Background(), "work", "Notes", 7); err != nil {
		t.Fatal(err)
	}
	calls := readArgs(t, logPath)
	args := calls[0]
	if !hasSeq(args, "-a", "work", "imap", "raw", "--json", "--") {
		t.Fatalf("args = %v", args)
	}
	rawCmd := rawArgument(args)
	const want = "a1 SELECT Notes\r\na2 UID STORE 7 +FLAGS (\\Deleted)\r\na3 UID EXPUNGE 7"
	if rawCmd != want {
		t.Errorf("raw command = %q, want %q", rawCmd, want)
	}
	if strings.Contains(rawCmd, "\r\nEXPUNGE") || strings.Contains(rawCmd, "\nEXPUNGE") {
		t.Errorf("raw command contains mailbox-wide EXPUNGE: %q", rawCmd)
	}
	if strings.Contains(rawCmd, "UID EXPUNGE 7 ") || strings.Contains(rawCmd, "UID EXPUNGE 7\r\n") {
		t.Errorf("UID EXPUNGE is not the final command: %q", rawCmd)
	}
}

func TestExpungeUIDRefusal(t *testing.T) {
	h, _ := newFake(t)
	err := h.ExpungeUID(context.Background(), "work", "Notes", 99)
	var me *Error
	if !errors.As(err, &me) {
		t.Fatalf("error type %T: %v", err, err)
	}
	if me.Code != "imap-no" || !strings.Contains(me.Message, "UID EXPUNGE not supported") {
		t.Errorf("error = %+v", me)
	}
}

func TestSearchHeader(t *testing.T) {
	h, logPath := newFake(t)
	uids, err := h.SearchHeader(context.Background(), "work", "Notes",
		"X-Universally-Unique-Identifier", "11111111-2222-4333-8444-555555555555")
	if err != nil {
		t.Fatal(err)
	}
	if len(uids) != 2 || uids[0] != 7 || uids[1] != 9 {
		t.Errorf("uids = %v", uids)
	}
	calls := readArgs(t, logPath)
	args := calls[0]
	if !hasSeq(args, "-a", "work", "imap", "raw", "--json", "--") {
		t.Fatalf("args = %v", args)
	}
	const want = "a1 SELECT Notes\r\na2 UID SEARCH HEADER X-Universally-Unique-Identifier \"11111111-2222-4333-8444-555555555555\""
	if got := rawArgument(args); got != want {
		t.Errorf("raw command = %q, want %q", got, want)
	}
}

func TestCapabilities(t *testing.T) {
	h, logPath := newFake(t)
	caps, err := h.Capabilities(context.Background(), "work")
	if err != nil {
		t.Fatal(err)
	}
	if !caps.UIDPLUS || !caps.AppendUID || len(caps.Tokens) == 0 {
		t.Errorf("capabilities = %+v", caps)
	}
	calls := readArgs(t, logPath)
	if !hasSeq(calls[0], "-a", "work", "imap", "raw", "--json", "--") {
		t.Errorf("args = %v", calls[0])
	}
	if got := rawArgument(calls[0]); got != "a1 CAPABILITY" {
		t.Errorf("raw command = %q", got)
	}

	without, err := h.Capabilities(context.Background(), "no-uidplus")
	if err != nil {
		t.Fatal(err)
	}
	if without.UIDPLUS || without.AppendUID {
		t.Errorf("capabilities without UIDPLUS = %+v", without)
	}
}
