// Package mail is the seam between the reading screen and a mail engine: the
// shapes a mail view needs, and the interface that produces them.
//
// Why: suntoad does not carry an IMAP/SMTP stack. The command `himalaya` is the
// engine and answers in JSON; this package names what cmd/st asks for, so a
// second engine could sit behind the same types without touching the screen
// (docs/design/mail-ansicht.md). Nothing here knows the terminal, the keys or
// the layout.
package mail

import (
	"context"
	"io"
	"time"
)

// Address is one mail address with an optional display name.
type Address struct {
	Name  string
	Email string
}

// Account is one configured mailbox account, as `himalaya account list`
// reports it: a name from the configuration, whether it is the default, and the
// backends the build serves for it.
type Account struct {
	Name     string
	Default  bool
	Backends []string
	NotBuilt []string
}

// BackendCheck is one backend's answer to a connection check: OK is false
// with the stable code and the human reason when it did not answer.
type BackendCheck struct {
	Backend string
	OK      bool
	Code    string
	Error   string
}

// AccountStatus is the result of checking one account's backends.
type AccountStatus struct {
	Account  string
	Backends []BackendCheck
}

// Mailbox is one folder of an account. Total and Unread are zero when the
// backend does not report them.
type Mailbox struct {
	ID     string
	Name   string
	Role   string
	Total  int
	Unread int
}

// Envelope is a message summary, enough for a list without fetching a body.
// Date, Size and HasAttachment are zero when himalaya sends null.
type Envelope struct {
	ID            string
	MessageID     string
	InReplyTo     []string
	Flags         []string // IANA names, raw when no IANA name exists
	Subject       string
	From          []Address
	To            []Address
	Date          time.Time
	Size          int
	HasAttachment bool
}

// Part is one MIME part of a message: the text or HTML body, an inline part or
// an attachment. Role is "body", "inline" or "attachment".
type Part struct {
	ID        string
	Role      string
	MIME      string
	Filename  string
	Size      int
	ContentID string
	Charset   string
}

// Headers are the header fields of one message, decoded by himalaya.
type Headers struct {
	From       []Address
	To         []Address
	Cc         []Address
	Bcc        []Address
	ReplyTo    []Address
	Sender     []Address
	Subject    string
	Date       time.Time
	MessageID  string
	InReplyTo  []string
	References []string
}

// Message is one message read: its envelope row, its decoded headers and the
// view (plain text, HTML, parts). Text and HTML are empty when the message
// carries only the other form.
type Message struct {
	Envelope
	Headers Headers
	Text    string
	HTML    string
	Parts   []Part
}

// ListOptions names what a list asks for. Query switches from a plain list to
// himalaya's envelope search; the query language belongs to himalaya.
type ListOptions struct {
	Mailbox       string
	Query         string
	Page          int
	PageSize      int
	PageToken     string
	HasAttachment bool
}

// Page is one page of envelopes. NextPage is empty on the last page; Total is
// nil when the backend cannot say how many messages the mailbox holds.
type Page struct {
	Envelopes []Envelope
	NextPage  string
	Total     *int
	Errors    []ItemError
}

// Receipt is what a send reports: the id of the sent message and whether a
// copy was saved or queued for a later sync.
type Receipt struct {
	ID     string
	Saved  bool
	Sent   bool
	Queued bool
	Errors []ItemError
}

// DeleteResult is what a delete reports: whether the messages were moved to
// trash, deleted or flagged, how many, and their ids.
type DeleteResult struct {
	Action string
	Count  int
	IDs    []string
	Queued bool
	Errors []ItemError
}

// FlagResult is what a flag change reports.
type FlagResult struct {
	Count  int
	Flags  []string
	Queued bool
	Errors []ItemError
}

// ItemError is one item a command could not act on. Code is himalaya's stable
// error code, empty when the backend gave none.
type ItemError struct {
	ID    string
	Code  string
	Error string
}

// Error is a himalaya failure carrying the stable code from its JSON error
// object. Code is empty when himalaya failed without one (a crash, a closed
// connection, a message on stderr).
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string {
	switch {
	case e.Code != "" && e.Message != "":
		return "himalaya: " + e.Code + ": " + e.Message
	case e.Code != "":
		return "himalaya: " + e.Code
	default:
		return "himalaya: " + e.Message
	}
}

// Source is what the mail view needs from a mail engine. Flags are IANA names
// ("seen", "flagged", "important", ...). Download writes the decoded bytes of
// one part and returns how many bytes it wrote.
type Source interface {
	Accounts(ctx context.Context) ([]Account, error)
	Mailboxes(ctx context.Context, account string) ([]Mailbox, error)
	Envelopes(ctx context.Context, account string, opts ListOptions) (Page, error)
	Read(ctx context.Context, account, mailbox, id string) (Message, error)
	SetFlag(ctx context.Context, account, mailbox string, ids []string, flag string, on bool) (FlagResult, error)
	Move(ctx context.Context, account, mailbox string, ids []string, to string) (int, error)
	Delete(ctx context.Context, account, mailbox string, ids []string) (DeleteResult, error)
	Send(ctx context.Context, account string, raw []byte) (Receipt, error)
	// Sender is the address the account sends from, the From of a new message.
	Sender(ctx context.Context, account string) (Address, error)
	Attachments(ctx context.Context, account, mailbox, id string) ([]Part, error)
	Download(ctx context.Context, account, mailbox, id, partID string, w io.Writer) (int64, error)
	// Check validates one account's connections and authentication.
	Check(ctx context.Context, account string) (AccountStatus, error)
}
