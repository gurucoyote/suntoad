package mail

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestMain lets the test binary act as a fake himalaya: when the child process
// carries the marker, it answers a command from the JSON fixtures in testdata.
// The adapter runs os.Args[0], so the tests need no shell script and behave the
// same on every platform.
func TestMain(m *testing.M) {
	if os.Getenv("MAIL_FAKE_HIMALAYA") == "1" {
		os.Exit(fakeHimalaya())
	}
	os.Exit(m.Run())
}

func fakeHimalaya() int {
	args := os.Args[1:]
	if p := os.Getenv("MAIL_FAKE_LOG"); p != "" {
		line, _ := json.Marshal(args)
		if f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
			f.Write(append(line, '\n'))
			f.Close()
		}
	}
	dir := os.Getenv("MAIL_FAKE_FIXTURES")
	key := strings.Join(commandWords(args), " ")
	switch key {
	case "account list":
		return emitFixture(dir, "account_list.json", 0)
	case "account check":
		// A failed backend exits 3 but still prints the full report.
		code := 0
		if contains(args, "fail") {
			code = 3
		}
		return emitFixture(dir, "account_check.json", code)
	case "mailbox list":
		return emitFixture(dir, "mailbox_list.json", 0)
	case "envelope list":
		return emitFixture(dir, "envelope_list.json", 0)
	case "envelope search":
		return emitFixture(dir, "envelope_search.json", 0)
	case "message read":
		if contains(args, "missing") {
			return emitFixture(dir, "error.json", 3)
		}
		if contains(args, "boom") {
			fmt.Fprintln(os.Stderr, "fatal: connection refused")
			return 1
		}
		return emitFixture(dir, "message_read.json", 0)
	case "flag add":
		if contains(args, "deny") {
			return emitFixture(dir, "item_error.json", 3)
		}
		return emitFixture(dir, "flag_add.json", 0)
	case "flag remove":
		return emitFixture(dir, "flag_remove.json", 0)
	case "message move":
		return emitFixture(dir, "message_move.json", 0)
	case "message delete":
		return emitFixture(dir, "message_delete.json", 0)
	case "message send":
		if p := os.Getenv("MAIL_FAKE_STDIN"); p != "" {
			raw, _ := io.ReadAll(os.Stdin)
			os.WriteFile(p, raw, 0o644)
		}
		return emitFixture(dir, "message_send.json", 0)
	case "attachment list":
		return emitFixture(dir, "attachment_list.json", 0)
	case "attachment download":
		raw, err := os.ReadFile(filepath.Join(dir, "attachment_download.bin"))
		if err != nil {
			return 1
		}
		os.Stdout.Write(raw)
		return 0
	case "imap status":
		if contains(args, "Missing") {
			return emitFixture(dir, "imap_status_no.json", 3)
		}
		return emitFixture(dir, "imap_status.json", 0)
	case "imap fetch":
		return emitFixture(dir, "imap_fetch.json", 0)
	case "imap append":
		if p := os.Getenv("MAIL_FAKE_STDIN"); p != "" {
			raw, _ := io.ReadAll(os.Stdin)
			os.WriteFile(p, raw, 0o644)
		}
		if contains(args, "NoAppendUID") {
			return emitFixture(dir, "imap_append_no_uid.json", 0)
		}
		if contains(args, "RefuseAppend") {
			return emitFixture(dir, "imap_append_no.json", 3)
		}
		return emitFixture(dir, "imap_append.json", 0)
	case "imap raw":
		rawCmd := rawArgument(args)
		switch {
		case strings.Contains(rawCmd, "UID SEARCH HEADER"):
			return emitFixture(dir, "imap_raw_search.jsonl", 0)
		case strings.Contains(rawCmd, "UID EXPUNGE"):
			if strings.Contains(rawCmd, "UID EXPUNGE 99") {
				return emitFixture(dir, "imap_raw_expunge_no.jsonl", 3)
			}
			return emitFixture(dir, "imap_raw_expunge.jsonl", 0)
		case strings.Contains(rawCmd, "CAPABILITY"):
			if contains(args, "no-uidplus") {
				return emitFixture(dir, "imap_raw_capability_no_uidplus.jsonl", 0)
			}
			return emitFixture(dir, "imap_raw_capability.jsonl", 0)
		default:
			fmt.Fprintf(os.Stderr, "fake himalaya: unknown raw command %q", rawCmd)
			return 2
		}
	default:
		fmt.Fprintf(os.Stderr, "fake himalaya: unknown command %q", key)
		return 2
	}
}

func commandWords(args []string) []string {
	valFlags := map[string]bool{
		"-a": true, "--account": true, "-c": true, "--config": true,
		"-m": true, "--mailbox": true, "-p": true, "--page": true,
		"-s": true, "--page-size": true, "--page-token": true,
		"-f": true, "--flag": true, "-t": true, "--to": true,
		"-d": true, "--dir": true,
	}
	var words []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if valFlags[a] {
			i++
			continue
		}
		if strings.HasPrefix(a, "-") {
			continue
		}
		words = append(words, a)
		if len(words) == 2 {
			break
		}
	}
	return words
}

func contains(args []string, want string) bool {
	for _, a := range args {
		if a == want {
			return true
		}
	}
	return false
}

func rawArgument(args []string) string {
	for i, a := range args {
		if a == "--" && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

func emitFixture(dir, name string, code int) int {
	raw, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	os.Stdout.Write(raw)
	return code
}

func newFake(t *testing.T) (*Himalaya, string) {
	t.Helper()
	logPath := filepath.Join(t.TempDir(), "args.log")
	abs, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("MAIL_FAKE_HIMALAYA", "1")
	t.Setenv("MAIL_FAKE_FIXTURES", abs)
	t.Setenv("MAIL_FAKE_LOG", logPath)
	return &Himalaya{Binary: os.Args[0]}, logPath
}

func readArgs(t *testing.T, path string) [][]string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	var calls [][]string
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if line == "" {
			continue
		}
		var args []string
		if err := json.Unmarshal([]byte(line), &args); err != nil {
			t.Fatalf("bad log line %q: %v", line, err)
		}
		calls = append(calls, args)
	}
	return calls
}

func hasSeq(args []string, seq ...string) bool {
	for i := 0; i+len(seq) <= len(args); i++ {
		ok := true
		for j := range seq {
			if args[i+j] != seq[j] {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

func TestAccounts(t *testing.T) {
	h, logPath := newFake(t)
	accs, err := h.Accounts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(accs) != 2 {
		t.Fatalf("got %d accounts, want 2", len(accs))
	}
	if accs[0].Name != "work" || !accs[0].Default || len(accs[0].Backends) != 2 {
		t.Errorf("account 0 = %+v", accs[0])
	}
	if accs[1].Name != "gmail" || accs[1].Backends[0] != "gmail" {
		t.Errorf("account 1 = %+v", accs[1])
	}
	calls := readArgs(t, logPath)
	if !hasSeq(calls[0], "account", "list", "--json") {
		t.Errorf("args = %v", calls[0])
	}
}

func TestAccountCheck(t *testing.T) {
	h, logPath := newFake(t)
	for _, account := range []string{"work", "fail"} {
		st, err := h.Check(context.Background(), account)
		if err != nil {
			// The fake binary exits 3 for "fail"; the report still counts.
			t.Fatalf("%s: %v", account, err)
		}
		if st.Account != "work" || len(st.Backends) != 2 {
			t.Fatalf("%s: status %+v", account, st)
		}
		if !st.Backends[0].OK || st.Backends[1].OK {
			t.Fatalf("%s: backends %+v", account, st.Backends)
		}
		if st.Backends[1].Backend != "smtp" || st.Backends[1].Code != "auth-failed" || st.Backends[1].Error != "login failed" {
			t.Fatalf("%s: failed backend %+v", account, st.Backends[1])
		}
	}
	calls := readArgs(t, logPath)
	if !hasSeq(calls[0], "-a", "work", "account", "check", "--json") {
		t.Errorf("args = %v", calls[0])
	}
}

func TestMailboxes(t *testing.T) {
	h, logPath := newFake(t)
	boxes, err := h.Mailboxes(context.Background(), "work")
	if err != nil {
		t.Fatal(err)
	}
	if len(boxes) != 2 {
		t.Fatalf("got %d mailboxes, want 2", len(boxes))
	}
	if boxes[0].ID != "INBOX" || boxes[0].Role != "inbox" || boxes[0].Total != 42 || boxes[0].Unread != 3 {
		t.Errorf("mailbox 0 = %+v", boxes[0])
	}
	// null counts decode to zero, null role to the empty string
	if boxes[1].Role != "" || boxes[1].Total != 0 || boxes[1].Unread != 0 {
		t.Errorf("mailbox 1 = %+v", boxes[1])
	}
	calls := readArgs(t, logPath)
	if !hasSeq(calls[0], "-a", "work", "mailbox", "list", "--json") {
		t.Errorf("args = %v", calls[0])
	}
}

func TestEnvelopesList(t *testing.T) {
	h, logPath := newFake(t)
	page, err := h.Envelopes(context.Background(), "work", ListOptions{
		Mailbox: "INBOX", PageSize: 20, HasAttachment: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Envelopes) != 2 {
		t.Fatalf("got %d envelopes, want 2", len(page.Envelopes))
	}
	e := page.Envelopes[0]
	if e.ID != "101" || len(e.Flags) != 1 || e.Flags[0] != "seen" || e.Subject != "Quarterly report" {
		t.Errorf("envelope 0 = %+v", e)
	}
	if len(e.From) != 1 || e.From[0].Name != "Alice" || e.From[0].Email != "alice@example.org" {
		t.Errorf("from = %+v", e.From)
	}
	wantDate := time.Date(2026, 12, 15, 10, 0, 0, 0, time.FixedZone("", 3600))
	if !e.Date.Equal(wantDate) {
		t.Errorf("date = %v, want %v", e.Date, wantDate)
	}
	if !e.HasAttachment || e.Size != 1234 {
		t.Errorf("envelope 0 flags/size = %+v", e)
	}
	e2 := page.Envelopes[1]
	if e2.MessageID != "" || e2.Subject != "" || !e2.Date.IsZero() || e2.Size != 0 || e2.HasAttachment {
		t.Errorf("envelope 1 should have zero values, got %+v", e2)
	}
	if page.NextPage != "2" || page.Total == nil || *page.Total != 42 {
		t.Errorf("page = %+v", page)
	}
	calls := readArgs(t, logPath)
	args := calls[0]
	if !hasSeq(args, "-a", "work", "envelope", "list", "-m", "INBOX", "-s", "20", "--has-attachment", "--json") {
		t.Errorf("args = %v", args)
	}
}

func TestEnvelopesSearch(t *testing.T) {
	h, logPath := newFake(t)
	page, err := h.Envelopes(context.Background(), "work", ListOptions{
		Mailbox: "INBOX", Query: "from:alice has:attachment", Page: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Envelopes) != 1 || page.Envelopes[0].ID != "101" {
		t.Fatalf("page = %+v", page)
	}
	if page.NextPage != "" || page.Total != nil {
		t.Errorf("page meta = %+v", page)
	}
	calls := readArgs(t, logPath)
	args := calls[0]
	if !hasSeq(args, "envelope", "search", "-m", "INBOX", "-p", "2") {
		t.Errorf("args = %v", args)
	}
	if args[len(args)-2] != "from:alice has:attachment" {
		t.Errorf("query not last before --json: %v", args)
	}
}

func TestRead(t *testing.T) {
	h, logPath := newFake(t)
	msg, err := h.Read(context.Background(), "work", "INBOX", "101")
	if err != nil {
		t.Fatal(err)
	}
	if msg.ID != "101" || msg.Subject != "Quarterly report" || msg.Text == "" || msg.HTML == "" {
		t.Errorf("message = %+v", msg)
	}
	if len(msg.Headers.Cc) != 1 || msg.Headers.Cc[0].Email != "carol@example.org" {
		t.Errorf("headers cc = %+v", msg.Headers.Cc)
	}
	if len(msg.Parts) != 2 || msg.Parts[1].Filename != "report.pdf" || msg.Parts[1].Role != "attachment" {
		t.Errorf("parts = %+v", msg.Parts)
	}
	calls := readArgs(t, logPath)
	if !hasSeq(calls[0], "-a", "work", "message", "read", "-m", "INBOX", "101", "--json") {
		t.Errorf("args = %v", calls[0])
	}
}

func TestReadErrorWithCode(t *testing.T) {
	h, _ := newFake(t)
	_, err := h.Read(context.Background(), "work", "INBOX", "missing")
	if err == nil {
		t.Fatal("want error, got nil")
	}
	var me *Error
	if !errors.As(err, &me) {
		t.Fatalf("error type %T: %v", err, err)
	}
	if me.Code != "message-not-found" || me.Message != "message not found" {
		t.Errorf("error = %+v", me)
	}
}

func TestReadErrorWithoutJSON(t *testing.T) {
	h, _ := newFake(t)
	_, err := h.Read(context.Background(), "work", "INBOX", "boom")
	if err == nil {
		t.Fatal("want error, got nil")
	}
	if !strings.Contains(err.Error(), "connection refused") {
		t.Errorf("error = %q", err)
	}
}

func TestSetFlag(t *testing.T) {
	h, logPath := newFake(t)
	res, err := h.SetFlag(context.Background(), "work", "INBOX", []string{"101", "102"}, "seen", true)
	if err != nil {
		t.Fatal(err)
	}
	if res.Count != 1 || len(res.Flags) != 1 || res.Flags[0] != "seen" {
		t.Errorf("result = %+v", res)
	}
	if _, err := h.SetFlag(context.Background(), "work", "INBOX", []string{"101"}, "seen", false); err != nil {
		t.Fatal(err)
	}
	calls := readArgs(t, logPath)
	if !hasSeq(calls[0], "flag", "add", "-m", "INBOX", "-f", "seen", "101", "102", "--json") {
		t.Errorf("args = %v", calls[0])
	}
	if !hasSeq(calls[1], "flag", "remove", "-m", "INBOX", "-f", "seen", "101", "--json") {
		t.Errorf("args = %v", calls[1])
	}
}

func TestSetFlagItemError(t *testing.T) {
	h, _ := newFake(t)
	_, err := h.SetFlag(context.Background(), "work", "INBOX", []string{"deny"}, "seen", true)
	if err == nil {
		t.Fatal("want error, got nil")
	}
	var me *Error
	if !errors.As(err, &me) || me.Code != "permission-denied" {
		t.Errorf("error = %v", err)
	}
}

func TestMove(t *testing.T) {
	h, logPath := newFake(t)
	n, err := h.Move(context.Background(), "work", "INBOX", []string{"101", "102"}, "Archive")
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Errorf("count = %d, want 2", n)
	}
	calls := readArgs(t, logPath)
	if !hasSeq(calls[0], "message", "move", "-f", "INBOX", "-t", "Archive", "101", "102", "--json") {
		t.Errorf("args = %v", calls[0])
	}
}

func TestDelete(t *testing.T) {
	h, logPath := newFake(t)
	res, err := h.Delete(context.Background(), "work", "INBOX", []string{"101"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Action != "moved-to-trash" || res.Count != 1 || len(res.IDs) != 1 || res.IDs[0] != "101" {
		t.Errorf("result = %+v", res)
	}
	calls := readArgs(t, logPath)
	if !hasSeq(calls[0], "message", "delete", "-m", "INBOX", "101", "--json") {
		t.Errorf("args = %v", calls[0])
	}
}

func TestSend(t *testing.T) {
	h, logPath := newFake(t)
	stdinPath := filepath.Join(t.TempDir(), "stdin.eml")
	t.Setenv("MAIL_FAKE_STDIN", stdinPath)
	raw := []byte("From: bob@example.org\r\nTo: alice@example.org\r\n\r\nhello\r\n")
	res, err := h.Send(context.Background(), "work", raw)
	if err != nil {
		t.Fatal(err)
	}
	if res.ID != "sent-1" || !res.Sent || !res.Saved || res.Queued {
		t.Errorf("receipt = %+v", res)
	}
	got, err := os.ReadFile(stdinPath)
	if err != nil {
		t.Fatalf("fake did not see stdin: %v", err)
	}
	if !bytes.Equal(got, raw) {
		t.Errorf("stdin = %q, want %q", got, raw)
	}
	calls := readArgs(t, logPath)
	if !hasSeq(calls[0], "message", "send", "--json") {
		t.Errorf("args = %v", calls[0])
	}
}

func TestAttachments(t *testing.T) {
	h, logPath := newFake(t)
	parts, err := h.Attachments(context.Background(), "gmail", "INBOX", "101")
	if err != nil {
		t.Fatal(err)
	}
	if len(parts) != 1 || parts[0].ID != "3" || parts[0].Filename != "report.pdf" || parts[0].MIME != "application/pdf" || parts[0].Size != 9 {
		t.Errorf("parts = %+v", parts)
	}
	if parts[0].Role != "attachment" {
		t.Errorf("role = %q", parts[0].Role)
	}
	calls := readArgs(t, logPath)
	if !hasSeq(calls[0], "-a", "gmail", "attachment", "list", "-m", "INBOX", "101", "--json") {
		t.Errorf("args = %v", calls[0])
	}
}

func TestDownload(t *testing.T) {
	h, logPath := newFake(t)
	var buf bytes.Buffer
	n, err := h.Download(context.Background(), "gmail", "INBOX", "101", "3", &buf)
	if err != nil {
		t.Fatal(err)
	}
	if n != 9 || buf.String() != "%PDF-1.4\n" {
		t.Errorf("n=%d body=%q", n, buf.String())
	}
	calls := readArgs(t, logPath)
	args := calls[0]
	if !hasSeq(args, "-a", "gmail", "attachment", "download", "-m", "INBOX", "--stdout", "101", "3") {
		t.Errorf("args = %v", args)
	}
	if contains(args, "--json") {
		t.Errorf("download must not pass --json: %v", args)
	}
}

func TestConfigPathIsPassed(t *testing.T) {
	h, logPath := newFake(t)
	h.Config = "/tmp/himalaya.toml"
	if _, err := h.Accounts(context.Background()); err != nil {
		t.Fatal(err)
	}
	calls := readArgs(t, logPath)
	if !hasSeq(calls[0], "-c", "/tmp/himalaya.toml", "account", "list", "--json") {
		t.Errorf("args = %v", calls[0])
	}
}
