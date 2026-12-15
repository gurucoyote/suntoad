package main

// Composing mail in st: n (new), R (reply), F (forward) open a template in the
// existing editor buffer; :send parses the headers, builds the RFC 5322
// message and asks once before handing it to the adapter (suntoad-eb6.6).

import (
	"context"
	"fmt"
	"mime"
	stdmail "net/mail"
	"strings"

	"github.com/gurucoyote/suntoad/internal/browser"
	"github.com/gurucoyote/suntoad/internal/htmlmd"
	"github.com/gurucoyote/suntoad/internal/mail"
	"github.com/gurucoyote/suntoad/internal/ui/prompt"
	"github.com/gurucoyote/suntoad/keymap"
)

type composeKind int

const (
	composeNew composeKind = iota
	composeReply
	composeForward
)

// mailCompose is what a compose buffer carries: the account it sends from and
// the engine behind it.
type mailCompose struct {
	account string
	src     mail.Source
}

func replySubject(s string) string {
	t := strings.TrimSpace(s)
	if strings.HasPrefix(strings.ToLower(t), "re:") {
		return t
	}
	if t == "" {
		return "Re:"
	}
	return "Re: " + t
}

func forwardSubject(s string) string {
	t := strings.TrimSpace(s)
	if strings.HasPrefix(strings.ToLower(t), "fwd:") || strings.HasPrefix(strings.ToLower(t), "fw:") {
		return t
	}
	if t == "" {
		return "Fwd:"
	}
	return "Fwd: " + t
}

// quoteText prefixes every line with "> " so the quoted original is told from
// the new text.
func quoteText(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.TrimRight(text, "\n")
	if text == "" {
		return ""
	}
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		if strings.TrimSpace(l) == "" {
			lines[i] = ">"
		} else {
			lines[i] = "> " + l
		}
	}
	return strings.Join(lines, "\n")
}

// messageBodyText is the readable body of a message: plain text, otherwise
// HTML through internal/htmlmd.
func messageBodyText(msg *mail.Message) string {
	if strings.TrimSpace(msg.Text) != "" {
		return msg.Text
	}
	if strings.TrimSpace(msg.HTML) != "" {
		return htmlmd.Convert(msg.HTML)
	}
	return ""
}

func messageSubject(msg *mail.Message) string {
	if msg == nil {
		return ""
	}
	if strings.TrimSpace(msg.Headers.Subject) != "" {
		return msg.Headers.Subject
	}
	return msg.Envelope.Subject
}

// composeTemplate is the editable text of a new message, a reply or a forward:
// From, To, Cc and Subject lines, a blank line, then the body (quoted for a
// reply, with the original header block for a forward).
func composeTemplate(kind composeKind, msg *mail.Message, from mail.Address) string {
	var b strings.Builder
	if from.Email != "" || from.Name != "" {
		fmt.Fprintf(&b, "From: %s\n", joinAddresses([]mail.Address{from}))
	} else {
		b.WriteString("From: \n")
	}
	switch kind {
	case composeNew:
		// One blank line separates the headers, one empty line waits for the
		// body so the cursor can type there.
		b.WriteString("To: \nCc: \nSubject: \n\n\n")
	case composeReply:
		to := ""
		if msg != nil {
			to = joinAddresses(msg.Headers.ReplyTo)
			if to == "" {
				to = joinAddresses(msg.Headers.From)
			}
			if to == "" {
				to = joinAddresses(msg.Envelope.From)
			}
		}
		fmt.Fprintf(&b, "To: %s\nCc: \nSubject: %s\n\n", to, replySubject(messageSubject(msg)))
		if msg != nil {
			if quoted := quoteText(messageBodyText(msg)); quoted != "" {
				b.WriteString(quoted)
				b.WriteString("\n")
			}
		}
	case composeForward:
		fmt.Fprintf(&b, "To: \nCc: \nSubject: %s\n\n", forwardSubject(messageSubject(msg)))
		b.WriteString("---------- Forwarded message ----------\n")
		if msg != nil {
			h := msg.Headers
			if len(h.From) == 0 {
				h.From = msg.Envelope.From
			}
			if len(h.To) == 0 {
				h.To = msg.Envelope.To
			}
			if s := joinAddresses(h.From); s != "" {
				fmt.Fprintf(&b, "From: %s\n", s)
			}
			if d := h.Date; !d.IsZero() {
				fmt.Fprintf(&b, "Date: %s\n", d.Local().Format("2006-01-02 15:04"))
			} else if !msg.Envelope.Date.IsZero() {
				fmt.Fprintf(&b, "Date: %s\n", msg.Envelope.Date.Local().Format("2006-01-02 15:04"))
			}
			if s := joinAddresses(h.To); s != "" {
				fmt.Fprintf(&b, "To: %s\n", s)
			}
			fmt.Fprintf(&b, "Subject: %s\n\n", messageSubject(msg))
			if body := messageBodyText(msg); strings.TrimSpace(body) != "" {
				b.WriteString(strings.TrimRight(body, "\n"))
				b.WriteString("\n")
			}
		}
	}
	return b.String()
}

// parseCompose reads the editable template back into a Draft: lines up to the
// first blank line are header lines (From, To, Cc, Bcc, Subject), the rest is
// the body. Unknown header lines are ignored, so a signature block does not
// break a send.
func parseCompose(text string) (mail.Draft, error) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	head, body := text, ""
	if i := strings.Index(text, "\n\n"); i >= 0 {
		head, body = text[:i], text[i+2:]
	}
	var d mail.Draft
	for _, line := range strings.Split(head, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			return d, fmt.Errorf("header line without colon: %q", line)
		}
		key = strings.ToLower(strings.TrimSpace(key))
		val = strings.TrimSpace(val)
		switch key {
		case "from", "to", "cc", "bcc":
			addrs, err := parseAddressList(val)
			if err != nil {
				return d, fmt.Errorf("%s: %w", key, err)
			}
			switch key {
			case "from":
				if len(addrs) > 0 {
					d.From = addrs[0]
				}
			case "to":
				d.To = addrs
			case "cc":
				d.Cc = addrs
			case "bcc":
				d.Bcc = addrs
			}
		case "subject":
			if dec, err := new(mime.WordDecoder).DecodeHeader(val); err == nil {
				val = dec
			}
			d.Subject = val
		}
	}
	d.Body = strings.TrimRight(body, "\n")
	return d, nil
}

func parseAddressList(s string) ([]mail.Address, error) {
	if strings.TrimSpace(s) == "" {
		return nil, nil
	}
	list, err := stdmail.ParseAddressList(s)
	if err != nil {
		return nil, err
	}
	out := make([]mail.Address, 0, len(list))
	for _, a := range list {
		out = append(out, mail.Address{Name: a.Name, Email: a.Address})
	}
	return out, nil
}

// startCompose opens a new buffer with the template and turns the editor on.
func (a *app) startCompose(ctx context.Context, kind composeKind, account string, mv *mailView, msg *mail.Message) {
	var src mail.Source
	account = strings.TrimSpace(account)
	if mv != nil && mv.src != nil {
		src = mv.src
	}
	if src == nil {
		if a.mailHere() != nil && a.mailHere().src != nil {
			src = a.mailHere().src
		} else {
			src = newMailSource()
		}
	}
	if account == "" {
		accs, err := src.Accounts(ctx)
		if err != nil {
			a.msg = err.Error()
			return
		}
		for _, acc := range accs {
			if acc.Default {
				account = acc.Name
				break
			}
		}
		if account == "" && len(accs) > 0 {
			account = accs[0].Name
		}
		if account == "" {
			a.msg = "no account configured"
			return
		}
	}
	from, _ := src.Sender(ctx, account)
	text := composeTemplate(kind, msg, from)
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	ends := make([]string, len(lines))
	pageLines := make([]browser.Line, len(lines))
	for i, l := range lines {
		ends[i] = "\n"
		pageLines[i] = browser.Line{Text: l, Field: -1}
	}
	title := "mail: new"
	switch kind {
	case composeReply:
		title = "mail: reply"
	case composeForward:
		title = "mail: forward"
	}
	page := &browser.Page{Title: title, Lines: pageLines, Src: &browser.Source{Lines: lines, Ends: ends}, Built: true}
	page.URL = "mail:compose"
	a.saveBuffer()
	b := &buffer{page: page, name: title, compose: &mailCompose{account: account, src: src}}
	a.bufs = append(a.bufs, b)
	a.cur = len(a.bufs) - 1
	a.hist, a.fwd = nil, nil
	a.setPage(page)
	a.startEdit()
	a.msg = "compose: edit, :send sends, Esc ends insert"
}

// composeText is the buffer's current text: the editor's when it is open, the
// stored lines otherwise.
func composeText(b *buffer, ed *editSession) string {
	if ed != nil {
		return ed.ed.Text()
	}
	if b != nil && b.page != nil && b.page.Src != nil {
		return strings.Join(b.page.Src.Lines, "\n")
	}
	return ""
}

func addressEmails(addrs []mail.Address) []string {
	out := make([]string, 0, len(addrs))
	for _, a := range addrs {
		if a.Email != "" {
			out = append(out, a.Email)
		}
	}
	return out
}

// mailSend is :send: parse the buffer, fill From when empty, build the raw
// message and ask once. Only y sends.
func (a *app) mailSend(ctx context.Context) error {
	if len(a.bufs) == 0 || a.cur >= len(a.bufs) {
		return nil
	}
	b := a.bufs[a.cur]
	if b.compose == nil {
		a.msg = ":send works in a mail compose buffer"
		return nil
	}
	draft, err := parseCompose(composeText(b, a.edit))
	if err != nil {
		a.msg = err.Error()
		return err
	}
	if draft.From.Email == "" {
		from, err := b.compose.src.Sender(ctx, b.compose.account)
		if err != nil {
			a.msg = err.Error()
			return err
		}
		draft.From = from
	}
	if len(draft.To)+len(draft.Cc)+len(draft.Bcc) == 0 {
		a.msg = "no recipient - fill the To line"
		return nil
	}
	raw := mail.BuildMessage(draft)
	who := strings.Join(addressEmails(draft.To), ", ")
	if who == "" {
		who = strings.Join(addressEmails(draft.Cc), ", ")
	}
	if who == "" {
		who = strings.Join(addressEmails(draft.Bcc), ", ")
	}
	a.msg = "send to " + who + "? y sends, any other key cancels"
	a.confirm = func(k keymap.Key) {
		if k.Code == keymap.KeyRune && (k.Rune == 'y' || k.Rune == 'Y') {
			// The context of the key that typed :send is already cancelled;
			// the answer key carries its own.
			a.mailSendNow(a.curCtx, b, raw)
			return
		}
		a.msg = "send cancelled"
	}
	return nil
}

// mailSendNow hands the raw message to the adapter, shows the receipt and
// closes the compose buffer.
func (a *app) mailSendNow(ctx context.Context, b *buffer, raw []byte) {
	receipt, err := b.compose.src.Send(ctx, b.compose.account, raw)
	if err != nil {
		a.msg = err.Error()
		return
	}
	msg := fmt.Sprintf("sent id=%s sent=%t saved=%t queued=%t errors=%d",
		receipt.ID, receipt.Sent, receipt.Saved, receipt.Queued, len(receipt.Errors))
	a.endEditSilently()
	if len(a.bufs) > 1 {
		i := a.cur
		a.bufs = append(a.bufs[:i], a.bufs[i+1:]...)
		if i >= len(a.bufs) {
			i = len(a.bufs) - 1
		}
		a.restoreBuffer(i)
	}
	a.msg = msg
}

// mailKey handles the mail keys before the key table: u, ! and s on a message,
// R reply, F forward, n new. They are mail-only because R (source), F (forward
// history) and ! (heading level) mean other things elsewhere.
func (a *app) mailKey(k keymap.Key) bool {
	mv := a.mailHere()
	if mv == nil {
		return false
	}
	if k.Code != keymap.KeyRune || k.Mod != keymap.ModNone {
		return false
	}
	switch k.Rune {
	case 'u':
		if mv.level != mailMessage {
			return false
		}
		if err := a.mailToggleFlag(a.curCtx, mv, "seen"); err != nil {
			a.msg = err.Error()
		}
		return true
	case '!':
		if mv.level != mailMessage {
			return false
		}
		if err := a.mailToggleFlag(a.curCtx, mv, "flagged"); err != nil {
			a.msg = err.Error()
		}
		return true
	case 's':
		if mv.level != mailMessage {
			return false
		}
		a.mailSaveAttachment(a.curCtx, mv)
		return true
	case 'R':
		if mv.level != mailMessage || mv.msg == nil {
			return false
		}
		a.startCompose(a.curCtx, composeReply, mv.account, mv, mv.msg)
		return true
	case 'F':
		if mv.level != mailMessage || mv.msg == nil {
			return false
		}
		a.startCompose(a.curCtx, composeForward, mv.account, mv, mv.msg)
		return true
	case 'n':
		a.startCompose(a.curCtx, composeNew, mv.account, mv, nil)
		return true
	case ']':
		if mv.level != mailEnvelopes {
			return false
		}
		if err := a.mailNextPage(a.curCtx, mv); err != nil {
			a.msg = err.Error()
		}
		return true
	case '[':
		if mv.level != mailEnvelopes {
			return false
		}
		if err := a.mailPrevPage(a.curCtx, mv); err != nil {
			a.msg = err.Error()
		}
		return true
	case '/':
		if mv.level != mailEnvelopes {
			return false
		}
		query, ok := a.ask(prompt.PromptShell, "search: ", nil)
		if !ok {
			return true
		}
		query = strings.TrimSpace(query)
		if query == "" {
			if err := a.mailEnvelopes(a.curCtx, mv, mv.account, mv.mailbox); err != nil {
				a.msg = err.Error()
			}
			a.msg = "search cleared"
			return true
		}
		if err := a.mailSearch(a.curCtx, mv, query); err != nil {
			a.msg = err.Error()
		}
		return true
	case 'm':
		row, ok := a.mailSelectedRow(mv)
		if !ok {
			a.msg = "no message selected"
			return true
		}
		to, ok := a.ask(prompt.PromptShell, "move to mailbox: ", nil)
		if !ok {
			return true
		}
		to = strings.TrimSpace(to)
		if to == "" {
			a.msg = "move cancelled"
			return true
		}
		a.confirm = a.mailMoveConfirm(mv, row, to)
		a.msg = fmt.Sprintf("move %q to %s? y confirms", row.subject, to)
		return true
	case 'd':
		row, ok := a.mailSelectedRow(mv)
		if !ok {
			a.msg = "no message selected"
			return true
		}
		a.confirm = a.mailDeleteConfirm(mv, row)
		a.msg = fmt.Sprintf("delete %q? y confirms", row.subject)
		return true
	}
	return false
}
