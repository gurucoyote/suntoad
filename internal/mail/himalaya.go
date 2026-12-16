package mail

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Himalaya is the Source backed by the himalaya command line tool, version 3
// (docs/design/mail-ansicht.md). Every call runs it with --json and reads the
// documented shapes; a failure carries the stable error code from its JSON
// error object.
type Himalaya struct {
	// Binary is the himalaya executable. Empty means ST_HIMALAYA, then
	// "himalaya" from PATH.
	Binary string
	// Config is passed as -c. Empty leaves the choice to himalaya itself
	// (its default configuration paths).
	Config string
}

var _ Source = (*Himalaya)(nil)

// Accounts lists the accounts himalaya's configuration declares.
func (h *Himalaya) Accounts(ctx context.Context) ([]Account, error) {
	out, err := h.run(ctx, "", nil, "account", "list")
	if err != nil {
		return nil, err
	}
	var v struct {
		Accounts []struct {
			Name     string   `json:"name"`
			Default  bool     `json:"default"`
			Backends []string `json:"backends"`
			NotBuilt []string `json:"notBuilt"`
		} `json:"accounts"`
	}
	if err := json.Unmarshal(out, &v); err != nil {
		return nil, badJSON(err)
	}
	accs := make([]Account, 0, len(v.Accounts))
	for _, a := range v.Accounts {
		accs = append(accs, Account{
			Name:     a.Name,
			Default:  a.Default,
			Backends: a.Backends,
			NotBuilt: a.NotBuilt,
		})
	}
	return accs, nil
}

// Check validates one account's configuration and login. himalaya exits with
// status 3 when a backend fails but still prints the whole report, so the JSON
// in stdout is read before the process error is considered.
func (h *Himalaya) Check(ctx context.Context, account string) (AccountStatus, error) {
	out, runErr := h.run(ctx, account, nil, "account", "check")
	var v struct {
		Accounts []struct {
			Account  string `json:"account"`
			Backends []struct {
				Backend string  `json:"backend"`
				OK      bool    `json:"ok"`
				Code    *string `json:"code"`
				Error   *string `json:"error"`
			} `json:"backends"`
		} `json:"accounts"`
	}
	if err := json.Unmarshal(out, &v); err != nil || len(v.Accounts) == 0 {
		if runErr != nil {
			return AccountStatus{}, runErr
		}
		if err != nil {
			return AccountStatus{}, badJSON(err)
		}
		return AccountStatus{}, fmt.Errorf("mail: account check returned no account")
	}
	row := v.Accounts[0]
	status := AccountStatus{Account: row.Account}
	if status.Account == "" {
		status.Account = account
	}
	for _, b := range row.Backends {
		status.Backends = append(status.Backends, BackendCheck{
			Backend: b.Backend,
			OK:      b.OK,
			Code:    str(b.Code),
			Error:   str(b.Error),
		})
	}
	return status, nil
}

// Mailboxes lists the folders of one account.
func (h *Himalaya) Mailboxes(ctx context.Context, account string) ([]Mailbox, error) {
	out, err := h.run(ctx, account, nil, "mailbox", "list")
	if err != nil {
		return nil, err
	}
	var v struct {
		Mailboxes []struct {
			ID     string  `json:"id"`
			Name   string  `json:"name"`
			Role   *string `json:"role"`
			Total  *int    `json:"total"`
			Unread *int    `json:"unread"`
		} `json:"mailboxes"`
		Errors []itemErrorJSON `json:"errors"`
	}
	if err := json.Unmarshal(out, &v); err != nil {
		return nil, badJSON(err)
	}
	boxes := make([]Mailbox, 0, len(v.Mailboxes))
	for _, b := range v.Mailboxes {
		boxes = append(boxes, Mailbox{
			ID:     b.ID,
			Name:   b.Name,
			Role:   str(b.Role),
			Total:  num(b.Total),
			Unread: num(b.Unread),
		})
	}
	if err := firstItemError(v.Errors); err != nil {
		return boxes, err
	}
	return boxes, nil
}

// Envelopes lists one page of a mailbox, or searches it when opts.Query is
// set.
func (h *Himalaya) Envelopes(ctx context.Context, account string, opts ListOptions) (Page, error) {
	args := []string{"envelope", "list"}
	if opts.Query != "" {
		args[1] = "search"
	}
	if opts.Mailbox != "" {
		args = append(args, "-m", opts.Mailbox)
	}
	if opts.Page > 0 {
		args = append(args, "-p", strconv.Itoa(opts.Page))
	}
	if opts.PageSize > 0 {
		args = append(args, "-s", strconv.Itoa(opts.PageSize))
	}
	if opts.PageToken != "" {
		args = append(args, "--page-token", opts.PageToken)
	}
	if opts.HasAttachment {
		args = append(args, "--has-attachment")
	}
	if opts.Query != "" {
		if strings.HasPrefix(opts.Query, "-") {
			args = append(args, "--")
		}
		args = append(args, opts.Query)
	}
	out, err := h.run(ctx, account, nil, args...)
	if err != nil {
		return Page{}, err
	}
	var v struct {
		Envelopes []envelopeJSON  `json:"envelopes"`
		NextPage  *string         `json:"nextPage"`
		Total     *int            `json:"total"`
		Errors    []itemErrorJSON `json:"errors"`
	}
	if err := json.Unmarshal(out, &v); err != nil {
		return Page{}, badJSON(err)
	}
	page := Page{NextPage: str(v.NextPage), Total: v.Total}
	for _, e := range v.Envelopes {
		page.Envelopes = append(page.Envelopes, e.envelope())
	}
	if err := firstItemError(v.Errors); err != nil {
		return page, err
	}
	return page, nil
}

// Read fetches one message with its headers and decoded view.
func (h *Himalaya) Read(ctx context.Context, account, mailbox, id string) (Message, error) {
	args := []string{"message", "read"}
	if mailbox != "" {
		args = append(args, "-m", mailbox)
	}
	args = append(args, id)
	out, err := h.run(ctx, account, nil, args...)
	if err != nil {
		return Message{}, err
	}
	var v struct {
		envelopeJSON
		Headers headersJSON `json:"headers"`
		Text    *string     `json:"text"`
		HTML    *string     `json:"html"`
		Parts   []partJSON  `json:"parts"`
	}
	if err := json.Unmarshal(out, &v); err != nil {
		return Message{}, badJSON(err)
	}
	msg := Message{
		Envelope: v.envelope(),
		Headers:  v.Headers.headers(),
		Text:     str(v.Text),
		HTML:     str(v.HTML),
	}
	for _, p := range v.Parts {
		msg.Parts = append(msg.Parts, p.part())
	}
	return msg, nil
}

// SetFlag adds or removes one flag on the given messages.
func (h *Himalaya) SetFlag(ctx context.Context, account, mailbox string, ids []string, flag string, on bool) (FlagResult, error) {
	verb := "remove"
	if on {
		verb = "add"
	}
	args := []string{"flag", verb}
	if mailbox != "" {
		args = append(args, "-m", mailbox)
	}
	args = append(args, "-f", flag)
	args = append(args, ids...)
	out, err := h.run(ctx, account, nil, args...)
	var v struct {
		Count  int             `json:"count"`
		Flags  []flagJSON      `json:"flags"`
		Queued bool            `json:"queued"`
		Errors []itemErrorJSON `json:"errors"`
	}
	if len(out) > 0 && json.Unmarshal(out, &v) == nil {
		res := FlagResult{Count: v.Count, Queued: v.Queued}
		for _, f := range v.Flags {
			res.Flags = append(res.Flags, f.name())
		}
		if err := firstItemError(v.Errors); err != nil {
			return res, err
		}
		if err != nil {
			return res, err
		}
		return res, nil
	}
	if err != nil {
		return FlagResult{}, err
	}
	return FlagResult{}, badJSON(errors.New("empty flag response"))
}

// Move copies messages into another mailbox and removes them from the source
// mailbox; it returns how many messages it moved.
func (h *Himalaya) Move(ctx context.Context, account, mailbox string, ids []string, to string) (int, error) {
	args := []string{"message", "move"}
	if mailbox != "" {
		args = append(args, "-f", mailbox)
	}
	args = append(args, "-t", to)
	args = append(args, ids...)
	out, err := h.run(ctx, account, nil, args...)
	var v struct {
		Count  int             `json:"count"`
		Queued bool            `json:"queued"`
		Errors []itemErrorJSON `json:"errors"`
	}
	if len(out) > 0 && json.Unmarshal(out, &v) == nil {
		if err := firstItemError(v.Errors); err != nil {
			return v.Count, err
		}
		if err != nil {
			return v.Count, err
		}
		return v.Count, nil
	}
	if err != nil {
		return 0, err
	}
	return 0, badJSON(errors.New("empty move response"))
}

// Delete deletes messages, moving them to the trash first when the account has
// one.
func (h *Himalaya) Delete(ctx context.Context, account, mailbox string, ids []string) (DeleteResult, error) {
	args := []string{"message", "delete"}
	if mailbox != "" {
		args = append(args, "-m", mailbox)
	}
	args = append(args, ids...)
	out, err := h.run(ctx, account, nil, args...)
	var v struct {
		Action string          `json:"action"`
		Count  int             `json:"count"`
		IDs    []string        `json:"ids"`
		Queued bool            `json:"queued"`
		Errors []itemErrorJSON `json:"errors"`
	}
	if len(out) > 0 && json.Unmarshal(out, &v) == nil {
		res := DeleteResult{Action: v.Action, Count: v.Count, IDs: v.IDs, Queued: v.Queued}
		if err := firstItemError(v.Errors); err != nil {
			return res, err
		}
		if err != nil {
			return res, err
		}
		return res, nil
	}
	if err != nil {
		return DeleteResult{}, err
	}
	return DeleteResult{}, badJSON(errors.New("empty delete response"))
}

// Send hands a raw RFC 5322 message to himalaya on standard input.
func (h *Himalaya) Send(ctx context.Context, account string, raw []byte) (Receipt, error) {
	out, err := h.run(ctx, account, raw, "message", "send")
	if err != nil {
		var me *Error
		if !errors.As(err, &me) {
			return Receipt{}, err
		}
	}
	var v struct {
		ID     *string         `json:"id"`
		Saved  bool            `json:"saved"`
		Sent   bool            `json:"sent"`
		Queued bool            `json:"queued"`
		Errors []itemErrorJSON `json:"errors"`
	}
	if len(out) == 0 {
		if err != nil {
			return Receipt{}, err
		}
		return Receipt{}, badJSON(errors.New("empty send response"))
	}
	if jerr := json.Unmarshal(out, &v); jerr != nil {
		if err != nil {
			return Receipt{}, err
		}
		return Receipt{}, badJSON(jerr)
	}
	res := Receipt{ID: str(v.ID), Saved: v.Saved, Sent: v.Sent, Queued: v.Queued}
	if ierr := firstItemError(v.Errors); ierr != nil {
		return res, ierr
	}
	if err != nil {
		return res, err
	}
	return res, nil
}

// Sender asks the composer for the account's From address: `account list` does
// not carry it, `message compose` fills it from the account's email and
// display-name. Nothing is sent, the dummy recipient never leaves the machine.
func (h *Himalaya) Sender(ctx context.Context, account string) (Address, error) {
	out, err := h.run(ctx, account, nil,
		"message", "compose",
		"--to", "nobody@example.invalid",
		"--subject", "probe",
		"--body", "probe")
	if err != nil {
		return Address{}, err
	}
	var v struct {
		From addressJSON `json:"from"`
	}
	if err := json.Unmarshal(out, &v); err != nil {
		return Address{}, badJSON(err)
	}
	if v.From.Email == "" {
		return Address{}, &Error{Message: "no sender address in the account configuration"}
	}
	return Address{Name: str(v.From.Name), Email: v.From.Email}, nil
}

// Attachments lists the MIME parts himalaya reports for one message.
func (h *Himalaya) Attachments(ctx context.Context, account, mailbox, id string) ([]Part, error) {
	args := []string{"attachment", "list"}
	if mailbox != "" {
		args = append(args, "-m", mailbox)
	}
	args = append(args, id)
	out, err := h.run(ctx, account, nil, args...)
	if err != nil {
		return nil, err
	}
	var v struct {
		Attachments []partJSON `json:"attachments"`
	}
	if err := json.Unmarshal(out, &v); err != nil {
		return nil, badJSON(err)
	}
	parts := make([]Part, 0, len(v.Attachments))
	for _, p := range v.Attachments {
		parts = append(parts, p.part())
	}
	return parts, nil
}

// Download writes the decoded bytes of one part to w.
func (h *Himalaya) Download(ctx context.Context, account, mailbox, id, partID string, w io.Writer) (int64, error) {
	args := []string{"attachment", "download"}
	if mailbox != "" {
		args = append(args, "-m", mailbox)
	}
	args = append(args, "--stdout", id)
	if partID != "" {
		args = append(args, partID)
	}
	cmd := h.command(ctx, account, args, nil)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return 0, h.failure(stdout.Bytes(), stderr.Bytes(), err)
	}
	n, err := w.Write(stdout.Bytes())
	return int64(n), err
}

// run invokes himalaya with --json and returns standard output. Standard output
// is returned even when the command failed, so a write command can still read
// its receipt or item errors from the response.
func (h *Himalaya) run(ctx context.Context, account string, stdin []byte, args ...string) ([]byte, error) {
	full := append(append([]string{}, args...), "--json")
	cmd := h.command(ctx, account, full, stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return stdout.Bytes(), h.failure(stdout.Bytes(), stderr.Bytes(), err)
	}
	return stdout.Bytes(), nil
}

func (h *Himalaya) command(ctx context.Context, account string, args []string, stdin []byte) *exec.Cmd {
	bin := h.Binary
	if bin == "" {
		bin = os.Getenv("ST_HIMALAYA")
	}
	if bin == "" {
		bin = "himalaya"
	}
	all := make([]string, 0, len(args)+4)
	if h.Config != "" {
		all = append(all, "-c", h.Config)
	}
	if account != "" {
		all = append(all, "-a", account)
	}
	all = append(all, args...)
	cmd := exec.CommandContext(ctx, bin, all...)
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	return cmd
}

// failure turns a failed run into *Error: the JSON error object's code and
// message when himalaya sent one, otherwise standard error, otherwise the
// process error.
func (h *Himalaya) failure(stdout, stderr []byte, runErr error) error {
	var e struct {
		Error string  `json:"error"`
		Code  *string `json:"code"`
	}
	if json.Unmarshal(bytes.TrimSpace(stdout), &e) == nil && e.Error != "" {
		return &Error{Code: str(e.Code), Message: e.Error}
	}
	if msg := strings.TrimSpace(string(stderr)); msg != "" {
		return &Error{Message: msg}
	}
	return &Error{Message: runErr.Error()}
}

func badJSON(err error) error {
	return fmt.Errorf("mail: decode himalaya output: %w", err)
}

func firstItemError(items []itemErrorJSON) error {
	for _, it := range items {
		return &Error{Code: it.Code, Message: it.Error}
	}
	return nil
}

// JSON shapes of himalaya 3.0.0 (camelCase, null when absent).

type envelopeJSON struct {
	ID            string        `json:"id"`
	MessageID     *string       `json:"messageId"`
	InReplyTo     []string      `json:"inReplyTo"`
	Flags         []flagJSON    `json:"flags"`
	Subject       *string       `json:"subject"`
	From          []addressJSON `json:"from"`
	To            []addressJSON `json:"to"`
	Date          *string       `json:"date"`
	Size          *int          `json:"size"`
	HasAttachment *bool         `json:"hasAttachment"`
}

func (e envelopeJSON) envelope() Envelope {
	env := Envelope{
		ID:            e.ID,
		MessageID:     str(e.MessageID),
		InReplyTo:     e.InReplyTo,
		Subject:       str(e.Subject),
		From:          addresses(e.From),
		To:            addresses(e.To),
		Date:          date(e.Date),
		Size:          num(e.Size),
		HasAttachment: e.HasAttachment != nil && *e.HasAttachment,
	}
	for _, f := range e.Flags {
		env.Flags = append(env.Flags, f.name())
	}
	return env
}

type flagJSON struct {
	Raw  string  `json:"raw"`
	IANA *string `json:"iana"`
}

func (f flagJSON) name() string {
	if f.IANA != nil && *f.IANA != "" {
		return *f.IANA
	}
	return strings.TrimPrefix(f.Raw, "\\")
}

type addressJSON struct {
	Name  *string `json:"name"`
	Email string  `json:"email"`
}

func addresses(in []addressJSON) []Address {
	out := make([]Address, 0, len(in))
	for _, a := range in {
		out = append(out, Address{Name: str(a.Name), Email: a.Email})
	}
	return out
}

type headersJSON struct {
	From       []addressJSON `json:"from"`
	To         []addressJSON `json:"to"`
	Cc         []addressJSON `json:"cc"`
	Bcc        []addressJSON `json:"bcc"`
	ReplyTo    []addressJSON `json:"replyTo"`
	Sender     []addressJSON `json:"sender"`
	Subject    *string       `json:"subject"`
	Date       *string       `json:"date"`
	MessageID  *string       `json:"messageId"`
	InReplyTo  []string      `json:"inReplyTo"`
	References []string      `json:"references"`
}

func (h headersJSON) headers() Headers {
	return Headers{
		From:       addresses(h.From),
		To:         addresses(h.To),
		Cc:         addresses(h.Cc),
		Bcc:        addresses(h.Bcc),
		ReplyTo:    addresses(h.ReplyTo),
		Sender:     addresses(h.Sender),
		Subject:    str(h.Subject),
		Date:       date(h.Date),
		MessageID:  str(h.MessageID),
		InReplyTo:  h.InReplyTo,
		References: h.References,
	}
}

type partJSON struct {
	ID        string  `json:"id"`
	Role      string  `json:"role"`
	MIME      *string `json:"mime"`
	Filename  *string `json:"filename"`
	Size      int     `json:"size"`
	ContentID *string `json:"contentId"`
	Charset   *string `json:"charset"`
}

func (p partJSON) part() Part {
	return Part{
		ID:        p.ID,
		Role:      p.Role,
		MIME:      str(p.MIME),
		Filename:  str(p.Filename),
		Size:      p.Size,
		ContentID: str(p.ContentID),
		Charset:   str(p.Charset),
	}
}

type itemErrorJSON struct {
	ID    *string `json:"id"`
	Code  string  `json:"code"`
	Error string  `json:"error"`
}

func str(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func num(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

func date(p *string) time.Time {
	if p == nil || *p == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339, *p)
	if err != nil {
		return time.Time{}
	}
	return t
}
