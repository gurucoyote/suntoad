package mail

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// RawMailbox is the optional IMAP surface for callers that need exact UID
// handling, such as Apple IMAP notes. The normal mail view uses Source; this
// interface is implemented by the himalaya adapter and keeps all account
// access and authentication inside himalaya.
type RawMailbox interface {
	MailboxStatus(ctx context.Context, account, mailbox string) (MailboxStatus, error)
	RawMessage(ctx context.Context, account, mailbox string, uid uint32) (RawMessage, error)
	AppendRaw(ctx context.Context, account, mailbox string, raw []byte) (AppendResult, error)
	ExpungeUID(ctx context.Context, account, mailbox string, uid uint32) error
	SearchHeader(ctx context.Context, account, mailbox, header, value string) ([]uint32, error)
	Capabilities(ctx context.Context, account string) (Capabilities, error)
}

var _ RawMailbox = (*Himalaya)(nil)

// MailboxStatus is the mailbox state needed before writing notes.
type MailboxStatus struct {
	UIDValidity uint32
	Messages    int
	UIDNext     uint32
}

// RawMessage is one complete message as the server stores it.
type RawMessage struct {
	UID         uint32
	UIDValidity uint32
	Raw         []byte
	Flags       []string
}

// AppendResult identifies a message appended with APPENDUID. UID and
// UIDValidity are never guessed when the server did not return them.
type AppendResult struct {
	UID         uint32
	UIDValidity uint32
	Exists      int
}

// Capabilities names the server features the note editor depends on.
// AppendUID is true when UIDPLUS (which promises APPENDUID) or an explicit
// APPENDUID token is present.
type Capabilities struct {
	Tokens    []string
	UIDPLUS   bool
	AppendUID bool
}

// MailboxStatus reads message count and UIDVALIDITY without selecting the box.
func (h *Himalaya) MailboxStatus(ctx context.Context, account, mailbox string) (MailboxStatus, error) {
	if mailbox == "" {
		return MailboxStatus{}, &Error{Code: "invalid-mailbox", Message: "mailbox is empty"}
	}
	out, runErr := h.run(ctx, account, nil, "imap", "status", mailbox)
	var v struct {
		Status      string  `json:"status"`
		Text        string  `json:"text"`
		Messages    *int    `json:"messages"`
		UIDNext     *uint32 `json:"uidNext"`
		UIDValidity *uint32 `json:"uidValidity"`
	}
	if err := decodeIMAPOutcome(out, runErr, &v); err != nil {
		return MailboxStatus{}, err
	}
	if v.Messages == nil || v.UIDValidity == nil {
		return MailboxStatus{}, &Error{Code: "imap-missing-status", Message: "status response lacks messages or uidValidity"}
	}
	st := MailboxStatus{
		Messages:    *v.Messages,
		UIDValidity: *v.UIDValidity,
	}
	if v.UIDNext != nil {
		st.UIDNext = *v.UIDNext
	}
	return st, nil
}

// RawMessage fetches the raw bytes, flags, UID and current UIDVALIDITY of one
// message. The UID is a UID, not a sequence number.
func (h *Himalaya) RawMessage(ctx context.Context, account, mailbox string, uid uint32) (RawMessage, error) {
	if uid == 0 {
		return RawMessage{}, &Error{Code: "invalid-uid", Message: "UID must be greater than zero"}
	}
	if mailbox == "" {
		return RawMessage{}, &Error{Code: "invalid-mailbox", Message: "mailbox is empty"}
	}
	st, err := h.MailboxStatus(ctx, account, mailbox)
	if err != nil {
		return RawMessage{}, err
	}
	out, runErr := h.run(ctx, account, nil, "imap", "fetch", "-m", mailbox,
		"--body", "--flags", strconv.FormatUint(uint64(uid), 10))
	var v struct {
		Status   string `json:"status"`
		Text     string `json:"text"`
		Messages []struct {
			UID   *uint32  `json:"uid"`
			Flags []string `json:"flags"`
			Body  *string  `json:"body"`
		} `json:"messages"`
	}
	if err := decodeIMAPOutcome(out, runErr, &v); err != nil {
		return RawMessage{}, err
	}
	if len(v.Messages) == 0 {
		return RawMessage{}, &Error{Code: "message-not-found", Message: fmt.Sprintf("UID %d not found", uid)}
	}
	if len(v.Messages) != 1 {
		return RawMessage{}, &Error{Code: "imap-unexpected-response", Message: fmt.Sprintf("fetch returned %d messages for UID %d", len(v.Messages), uid)}
	}
	m := v.Messages[0]
	if m.UID == nil || *m.UID != uid {
		return RawMessage{}, &Error{Code: "imap-unexpected-uid", Message: fmt.Sprintf("fetch returned UID %s for requested UID %d", uidString(m.UID), uid)}
	}
	if m.Body == nil {
		return RawMessage{}, &Error{Code: "imap-missing-body", Message: "fetch response lacks body"}
	}
	raw, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, strings.NewReader(*m.Body)))
	if err != nil {
		return RawMessage{}, &Error{Code: "imap-invalid-body", Message: "fetch response body is not valid base64"}
	}
	flags := append([]string(nil), m.Flags...)
	return RawMessage{
		UID:         uid,
		UIDValidity: st.UIDValidity,
		Raw:         raw,
		Flags:       flags,
	}, nil
}

// AppendRaw uploads a complete RFC 5322 message with the \Seen flag. It
// requires APPENDUID from the server; without it the new UID is unknown and
// the append is reported as an error rather than guessed.
func (h *Himalaya) AppendRaw(ctx context.Context, account, mailbox string, raw []byte) (AppendResult, error) {
	if mailbox == "" {
		return AppendResult{}, &Error{Code: "invalid-mailbox", Message: "mailbox is empty"}
	}
	if len(raw) == 0 {
		return AppendResult{}, &Error{Code: "invalid-message", Message: "message is empty"}
	}
	out, runErr := h.run(ctx, account, raw, "imap", "append", "-f", `\Seen`, mailbox)
	var v struct {
		Status      string  `json:"status"`
		Text        string  `json:"text"`
		UID         *uint32 `json:"uid"`
		UIDValidity *uint32 `json:"uidValidity"`
		Exists      *int    `json:"exists"`
	}
	if err := decodeIMAPOutcome(out, runErr, &v); err != nil {
		return AppendResult{}, err
	}
	if v.UID == nil || *v.UID == 0 || v.UIDValidity == nil {
		return AppendResult{}, &Error{
			Code:    "imap-missing-appenduid",
			Message: "server did not return APPENDUID; the new UID is unknown",
		}
	}
	res := AppendResult{UID: *v.UID, UIDValidity: *v.UIDValidity}
	if v.Exists != nil {
		res.Exists = *v.Exists
	}
	return res, nil
}

// ExpungeUID removes exactly one UID. The three commands go as one raw batch:
// SELECT, UID STORE +FLAGS (\Deleted), UID EXPUNGE <uid>. A mailbox-wide
// EXPUNGE is never sent.
func (h *Himalaya) ExpungeUID(ctx context.Context, account, mailbox string, uid uint32) error {
	if uid == 0 {
		return &Error{Code: "invalid-uid", Message: "UID must be greater than zero"}
	}
	mbox, err := imapMailboxArg(mailbox)
	if err != nil {
		return err
	}
	id := strconv.FormatUint(uint64(uid), 10)
	batch := "a1 SELECT " + mbox + "\r\n" +
		"a2 UID STORE " + id + " +FLAGS (\\Deleted)\r\n" +
		"a3 UID EXPUNGE " + id
	_, err = h.rawBatch(ctx, account, batch, 3)
	return err
}

// SearchHeader finds UIDs whose header contains value. It uses
// UID SEARCH HEADER and returns the numeric UIDs in server order.
func (h *Himalaya) SearchHeader(ctx context.Context, account, mailbox, header, value string) ([]uint32, error) {
	mbox, err := imapMailboxArg(mailbox)
	if err != nil {
		return nil, err
	}
	if !validHeaderName(header) {
		return nil, &Error{Code: "invalid-header", Message: fmt.Sprintf("invalid header name %q", header)}
	}
	quoted, err := imapQuotedString(value)
	if err != nil {
		return nil, err
	}
	batch := "a1 SELECT " + mbox + "\r\na2 UID SEARCH HEADER " + header + " " + quoted
	events, err := h.rawBatch(ctx, account, batch, 2)
	if err != nil {
		return nil, err
	}
	var uids []uint32
	for _, e := range events {
		if !strings.EqualFold(e.Event, "untagged") || !strings.EqualFold(e.Kind, "SEARCH") {
			continue
		}
		for _, field := range strings.Fields(e.Text) {
			n, err := strconv.ParseUint(field, 10, 32)
			if err != nil || n == 0 {
				return nil, &Error{Code: "imap-invalid-search-response", Message: fmt.Sprintf("search returned %q", field)}
			}
			uids = append(uids, uint32(n))
		}
	}
	return uids, nil
}

// Capabilities reads the server CAPABILITY line over imap raw.
func (h *Himalaya) Capabilities(ctx context.Context, account string) (Capabilities, error) {
	events, err := h.rawBatch(ctx, account, "a1 CAPABILITY", 1)
	if err != nil {
		return Capabilities{}, err
	}
	var caps Capabilities
	for _, e := range events {
		if !strings.EqualFold(e.Event, "untagged") || !strings.EqualFold(e.Kind, "CAPABILITY") {
			continue
		}
		for _, tok := range strings.Fields(e.Text) {
			caps.Tokens = append(caps.Tokens, tok)
			switch {
			case strings.EqualFold(tok, "UIDPLUS"):
				caps.UIDPLUS = true
			case strings.EqualFold(tok, "APPENDUID"):
				caps.AppendUID = true
			}
		}
	}
	if len(caps.Tokens) == 0 {
		return Capabilities{}, &Error{Code: "imap-missing-capabilities", Message: "CAPABILITY response was empty"}
	}
	if caps.UIDPLUS {
		caps.AppendUID = true
	}
	return caps, nil
}

func decodeIMAPOutcome(out []byte, runErr error, dst any) error {
	if len(out) > 0 {
		if err := json.Unmarshal(bytes.TrimSpace(out), dst); err == nil {
			var res struct {
				Status string `json:"status"`
				Text   string `json:"text"`
			}
			_ = json.Unmarshal(bytes.TrimSpace(out), &res)
			if res.Status != "" {
				if res.Status != "OK" {
					return &Error{Code: "imap-" + strings.ToLower(res.Status), Message: res.Text}
				}
				if runErr != nil {
					return runErr
				}
				return nil
			}
		}
	}
	if runErr != nil {
		return runErr
	}
	return badJSON(errors.New("empty imap response"))
}

type rawEvent struct {
	Event  string `json:"event"`
	Kind   string `json:"kind"`
	Number *int   `json:"number"`
	Text   string `json:"text"`
}

type rawCompletion struct {
	Tag    string  `json:"tag"`
	Status string  `json:"status"`
	Code   *string `json:"code"`
	Text   string  `json:"text"`
}

func (h *Himalaya) rawBatch(ctx context.Context, account, batch string, expected int) ([]rawEvent, error) {
	// h.run appends --json at the end; imap raw needs --json before the "--"
	// separator, so this call builds the argument list itself.
	cmd := h.command(ctx, account, []string{"imap", "raw", "--json", "--", batch}, nil)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	runErr := cmd.Run()
	events, completions, parseErr := parseRawOutput(stdout.Bytes())
	if parseErr != nil {
		if runErr != nil {
			return nil, h.failure(stdout.Bytes(), stderr.Bytes(), runErr)
		}
		return nil, badJSON(parseErr)
	}
	if err := checkRawCompletions(completions, expected); err != nil {
		return events, err
	}
	if runErr != nil {
		return events, h.failure(stdout.Bytes(), stderr.Bytes(), runErr)
	}
	return events, nil
}

func parseRawOutput(out []byte) ([]rawEvent, []rawCompletion, error) {
	var events []rawEvent
	var completions []rawCompletion
	sawResult := false
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var probe map[string]json.RawMessage
		if err := json.Unmarshal([]byte(line), &probe); err != nil {
			return nil, nil, fmt.Errorf("invalid raw JSON line: %w", err)
		}
		if raw, ok := probe["completions"]; ok {
			if sawResult {
				return nil, nil, errors.New("multiple raw completions blocks")
			}
			if err := json.Unmarshal(raw, &completions); err != nil {
				return nil, nil, fmt.Errorf("decode raw completions: %w", err)
			}
			sawResult = true
			continue
		}
		var ev rawEvent
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			return nil, nil, fmt.Errorf("decode raw event: %w", err)
		}
		events = append(events, ev)
	}
	if !sawResult {
		return nil, nil, errors.New("raw response has no completions")
	}
	return events, completions, nil
}

func checkRawCompletions(completions []rawCompletion, expected int) error {
	if len(completions) != expected {
		return &Error{
			Code:    "imap-incomplete-response",
			Message: fmt.Sprintf("got %d completion(s), want %d", len(completions), expected),
		}
	}
	for _, c := range completions {
		if c.Status != "OK" {
			msg := c.Text
			if msg == "" {
				msg = fmt.Sprintf("tag %s completed with %s", c.Tag, c.Status)
			}
			return &Error{Code: "imap-" + strings.ToLower(c.Status), Message: msg}
		}
	}
	return nil
}

func imapMailboxArg(name string) (string, error) {
	if name == "" {
		return "", &Error{Code: "invalid-mailbox", Message: "mailbox is empty"}
	}
	safe := true
	for i := 0; i < len(name); i++ {
		c := name[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || strings.ContainsRune("._/-", rune(c)) {
			continue
		}
		safe = false
		break
	}
	if safe {
		return name, nil
	}
	return imapQuotedString(name)
}

func imapQuotedString(s string) (string, error) {
	if strings.ContainsAny(s, "\r\n\x00") {
		return "", &Error{Code: "invalid-imap-string", Message: "value must not contain a line break or NUL"}
	}
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		if r == '\\' || r == '"' {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	b.WriteByte('"')
	return b.String(), nil
}

func validHeaderName(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			continue
		}
		return false
	}
	return true
}

func uidString(uid *uint32) string {
	if uid == nil {
		return "none"
	}
	return strconv.FormatUint(uint64(*uid), 10)
}
