package main

// The mail view: accounts, mailboxes and the envelope list of a mailbox, as
// pages of a buffer. The engine is behind internal/mail (himalaya); this file
// only lays the answers out as lines and maps a row to what Enter does
// (docs/design/mail-ansicht.md, suntoad-eb6).

import (
	"context"
	"errors"
	"fmt"
	"mime"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gurucoyote/suntoad/internal/browser"
	"github.com/gurucoyote/suntoad/internal/htmlmd"
	"github.com/gurucoyote/suntoad/internal/mail"
	"github.com/gurucoyote/suntoad/keymap"
)

type mailLevel int

const (
	mailAccounts mailLevel = iota
	mailMailboxes
	mailEnvelopes
	mailMessage
)

// mailRow is what Enter (or s on an attachment) does on the line under the
// cursor: the account, the mailbox, the message id and, for an attachment
// line, the MIME part id.
type mailRow struct {
	account string
	mailbox string
	id      string
	part    string
	// subject is only for the confirmation text of move and delete.
	subject string
}

// mailView is the state of the mail page in front: which account and mailbox
// the rows belong to and which level is shown (suntoad-eb6).
type mailView struct {
	src     mail.Source
	account string
	mailbox string
	level   mailLevel
	rows    map[int]mailRow
	// msg is the message shown on the message level (suntoad-eb6.5).
	msg *mail.Message
	// pageTokens and pageSizes describe the pages loaded so far: the token
	// that fetched each page and how many envelopes it holds (suntoad next
	// page). pageNum is the page in front, pageToken its token; nextPage is
	// the token himalaya gave for the next, not yet loaded page (empty on the
	// last page). Loaded pages stay in allRows/allTargets.
	pageTokens []string
	pageSizes  []int
	pageToken  string
	pageNum    int
	nextPage   string
	// listRow remembers the envelope line the cursor was on before a message
	// opened, so going back lands there instead of on the first row.
	listRow int
	// query is the envelope search in front when non-empty (suntoad-0f8);
	// r, paging and B keep it, :mbox clears it.
	query string
	// dArmedAt is the first d of dd: a second d within two seconds deletes
	// the message under the cursor, like dd deletes a line in the history.
	dArmedAt time.Time
	// Envelope filter from / and ? on the list (suntoad mail filter): the
	// loaded page stays in allRows/allTargets, the view shows the hits.
	allRows    []string
	allTargets []mailRow
	allCount   int
	allTotal   string
	filterTerm string
	filterMode searchMode
	// page is the page this view built; it ties the view to the buffer page.
	page *browser.Page
	// pickAccount makes the account list a chooser for :new without an
	// account: Enter starts a compose from the row instead of opening INBOX.
	pickAccount bool
}

// accountState is the outcome of checking one account for the list: inactive
// accounts are marked and sorted to the end.
type accountState struct {
	active bool
	reason string
}

// accountStates checks all accounts in parallel through the source.
func accountStates(ctx context.Context, src mail.Source, accs []mail.Account) map[string]accountState {
	states := make(map[string]accountState, len(accs))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, acc := range accs {
		wg.Add(1)
		go func(name string) {
			defer wg.Done()
			st, err := src.Check(ctx, name)
			state := accountState{active: true}
			if err != nil {
				state = accountState{active: false, reason: oneLine(err.Error(), 80)}
			} else {
				for _, b := range st.Backends {
					if b.OK {
						continue
					}
					why := strings.TrimSpace(b.Code)
					if why == "" {
						why = strings.TrimSpace(b.Error)
					}
					if why == "" {
						why = "check failed"
					}
					state = accountState{active: false, reason: oneLine(b.Backend+" "+why, 80)}
					break
				}
			}
			mu.Lock()
			states[name] = state
			mu.Unlock()
		}(acc.Name)
	}
	wg.Wait()
	return states
}

// oneLine shortens a reason for the account row.
func oneLine(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) > max {
		return string(r[:max-1]) + "…"
	}
	return s
}

// pageSize is how many envelopes one list asks for.
const mailPageSize = 50

// mailHere returns the mail view of the page in front, or nil when the page is
// not a mail page.
func (a *app) mailHere() *mailView {
	if len(a.bufs) == 0 || a.cur >= len(a.bufs) || a.bufs[a.cur] == nil {
		return nil
	}
	mv := a.bufs[a.cur].mail
	if mv == nil || mv.page != a.page {
		return nil
	}
	return mv
}

func newMailView() *mailView {
	return &mailView{src: newMailSource()}
}

// newMailSource is the engine a fresh mail view talks to; tests replace it.
var newMailSource = func() mail.Source { return &mail.Himalaya{} }

// mailCommand runs ":mail [account]": without an account the list of
// configured accounts, with one the mailboxes of that account.
func (a *app) mailCommand(ctx context.Context, rest string) error {
	mv := a.mailHere()
	if mv == nil {
		mv = newMailView()
	}
	if fields := strings.Fields(rest); len(fields) == 0 {
		return a.mailAccounts(ctx, mv)
	} else if len(fields) == 1 {
		return a.mailMailboxes(ctx, mv, fields[0])
	} else {
		return a.mailEnvelopes(ctx, mv, fields[0], fields[1])
	}
}

// mboxCommand runs ":mbox <mailbox>" in the account the mail view carries;
// ":mbox <account> <mailbox>" names both.
func (a *app) mboxCommand(ctx context.Context, rest string) error {
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		a.msg = ":mbox needs a mailbox - :mbox INBOX"
		return nil
	}
	mv := a.mailHere()
	if mv == nil {
		mv = newMailView()
		// Without a mail view in front, look up which account is default.
		accs, err := mv.src.Accounts(ctx)
		if err != nil {
			return err
		}
		for _, acc := range accs {
			if acc.Default {
				mv.account = acc.Name
				break
			}
		}
		if mv.account == "" && len(accs) > 0 {
			mv.account = accs[0].Name
		}
	}
	account, mailbox := mv.account, fields[0]
	if len(fields) >= 2 {
		account, mailbox = fields[0], fields[1]
	}
	if account == "" {
		a.msg = "no mail account - :mail lists them"
		return nil
	}
	return a.mailEnvelopes(ctx, mv, account, mailbox)
}

// mailStart is the first page of "st mail [account [mailbox]]": no argument
// opens the account list, one argument that account's INBOX, two arguments
// the named mailbox of the named account.
func (a *app) mailStart(ctx context.Context, rest string) error {
	fields := strings.Fields(rest)
	switch len(fields) {
	case 0:
		mv := a.mailHere()
		if mv == nil {
			mv = newMailView()
		}
		return a.mailAccounts(ctx, mv)
	case 1:
		return a.mboxCommand(ctx, fields[0]+" INBOX")
	case 2:
		return a.mboxCommand(ctx, fields[0]+" "+fields[1])
	default:
		return fmt.Errorf("usage: st mail [ACCOUNT [MAILBOX]]")
	}
}

// mailAccounts lists the configured accounts as a page. Enter on a row opens
// its INBOX directly; :folders shows the mailbox list of the account.
func (a *app) mailAccounts(ctx context.Context, mv *mailView) error {
	accs, err := mv.src.Accounts(ctx)
	if err != nil {
		a.msg = err.Error()
		return err
	}
	states := accountStates(ctx, mv.src, accs)
	type accountEntry struct {
		text     string
		target   mailRow
		inactive bool
	}
	entries := make([]accountEntry, 0, len(accs))
	inactiveCount := 0
	for _, acc := range accs {
		text := fmt.Sprintf("%s  [%s]", acc.Name, strings.Join(acc.Backends, ", "))
		if len(acc.NotBuilt) > 0 {
			text += "  (not built: " + strings.Join(acc.NotBuilt, ", ") + ")"
		}
		inactive := false
		if st, ok := states[acc.Name]; ok && !st.active {
			inactive = true
			inactiveCount++
			reason := st.reason
			if reason == "" {
				reason = "check failed"
			}
			text += "  (inactive: " + reason + ")"
		}
		entries = append(entries, accountEntry{
			text:     text,
			target:   mailRow{account: acc.Name},
			inactive: inactive,
		})
	}
	sort.SliceStable(entries, func(i, j int) bool {
		return !entries[i].inactive && entries[j].inactive
	})
	rows := make([]string, 0, len(entries))
	targets := make([]mailRow, 0, len(entries))
	for _, e := range entries {
		rows = append(rows, e.text)
		targets = append(targets, e.target)
	}
	mv.level = mailAccounts
	mv.account = ""
	mv.mailbox = ""
	title := "Mail: accounts"
	status := fmt.Sprintf("%d accounts - Enter opens INBOX, :folders shows the folders, q closes", len(accs))
	if inactiveCount > 0 {
		status = fmt.Sprintf("%d accounts, %d inactive - Enter opens INBOX, :folders shows the folders, q closes", len(accs), inactiveCount)
	}
	if mv.pickAccount {
		title = "Mail: new mail - choose account"
		status = fmt.Sprintf("%d accounts - Enter starts a new mail from the account, q cancels", len(accs))
		if inactiveCount > 0 {
			status = fmt.Sprintf("%d accounts, %d inactive - Enter starts a new mail from the account, q cancels", len(accs), inactiveCount)
		}
	}
	a.showMail(mv, title, "mail:accounts", rows, targets, status)
	return nil
}

// mailChooseAccount turns the account list into the chooser for :new when no
// account is selected yet.
func (a *app) mailChooseAccount(ctx context.Context, mv *mailView) {
	mv.pickAccount = true
	if err := a.mailAccounts(ctx, mv); err != nil {
		mv.pickAccount = false
		a.msg = err.Error()
	}
}

// foldersCommand runs :folders: the mailbox list of the account in view, or
// of the account under the cursor on the account list, or of the account
// named as argument.
func (a *app) foldersCommand(ctx context.Context, rest string) error {
	mv := a.mailHere()
	if mv == nil {
		a.msg = ":folders works only in the mail view"
		return nil
	}
	account := strings.TrimSpace(rest)
	if account == "" {
		if mv.level == mailAccounts {
			if row, ok := mv.rows[a.view.CursorRow]; ok {
				account = row.account
			}
		} else {
			account = mv.account
		}
	}
	if account == "" {
		a.msg = ":folders needs an account"
		return nil
	}
	return a.mailMailboxes(ctx, mv, account)
}

// mailMailboxes lists the folders of one account.
func (a *app) mailMailboxes(ctx context.Context, mv *mailView, account string) error {
	boxes, err := mv.src.Mailboxes(ctx, account)
	if err != nil {
		a.msg = err.Error()
		return err
	}
	rows := make([]string, 0, len(boxes))
	targets := make([]mailRow, 0, len(boxes))
	for _, box := range boxes {
		text := box.Name
		if box.Role != "" && box.Role != box.Name {
			text += "  [" + box.Role + "]"
		}
		if box.Total > 0 || box.Unread > 0 {
			text += fmt.Sprintf("  %d unread, %d total", box.Unread, box.Total)
		}
		rows = append(rows, text)
		targets = append(targets, mailRow{account: account, mailbox: box.ID})
	}
	mv.level = mailMailboxes
	mv.pickAccount = false
	mv.account = account
	mv.mailbox = ""
	a.showMail(mv, "Mail: mailboxes of "+account, "mail:mailboxes:"+account, rows, targets,
		fmt.Sprintf("%d mailboxes - Enter lists the envelopes, q accounts", len(boxes)))
	return nil
}

// mailEnvelopes lists the first page of a mailbox and resets the paging
// history.
func (a *app) mailEnvelopes(ctx context.Context, mv *mailView, account, mailbox string) error {
	mv.pageTokens = nil
	mv.pageSizes = nil
	mv.pageNum = 1
	mv.pageToken = ""
	mv.query = ""
	mv.filterTerm = ""
	mv.filterMode = 0
	mv.listRow = 0
	return a.mailLoadPage(ctx, mv, account, mailbox, "", false)
}

// mailSearch starts a himalaya envelope search on the mailbox in front; the
// result is an ordinary envelope list that knows its query for reload, paging
// and coming back from a message (suntoad-0f8). The local buffer filter is
// dropped because the engine search brings its own hits.
func (a *app) mailSearch(ctx context.Context, mv *mailView, query string) error {
	mv.pageTokens = nil
	mv.pageSizes = nil
	mv.pageNum = 1
	mv.pageToken = ""
	mv.query = query
	mv.filterTerm = ""
	mv.filterMode = 0
	mv.listRow = 0
	return a.mailLoadPage(ctx, mv, mv.account, mv.mailbox, "", false)
}

// mailLoadPage fetches one page of a mailbox and appends it to the envelopes
// already loaded when appendPage is true; a fresh list starts with no rows.
func (a *app) mailLoadPage(ctx context.Context, mv *mailView, account, mailbox, token string, appendPage bool) error {
	page, err := mv.src.Envelopes(ctx, account, mail.ListOptions{
		Mailbox:   mailbox,
		Query:     mv.query,
		PageSize:  mailPageSize,
		PageToken: token,
	})
	if err != nil {
		a.msg = err.Error()
		return err
	}
	if !appendPage {
		mv.allRows = nil
		mv.allTargets = nil
		mv.allTotal = ""
	}
	for _, env := range page.Envelopes {
		mv.allRows = append(mv.allRows, envelopeRow(env, len(mv.allRows)+1))
		addrs := append(append([]mail.Address{}, env.From...), env.To...)
		a.rememberMailAddresses(account, addrs)
		subject := env.Subject
		if strings.TrimSpace(subject) == "" {
			subject = "(no subject)"
		}
		mv.allTargets = append(mv.allTargets, mailRow{account: account, mailbox: mailbox, id: env.ID, subject: subject})
	}
	mv.pageTokens = append(mv.pageTokens, token)
	mv.pageSizes = append(mv.pageSizes, len(page.Envelopes))
	mv.pageNum = len(mv.pageTokens)
	mv.pageToken = token
	mv.nextPage = page.NextPage
	mv.level = mailEnvelopes
	mv.pickAccount = false
	mv.account = account
	mv.mailbox = mailbox
	mv.allCount = len(mv.allRows)
	if page.Total != nil {
		mv.allTotal = fmt.Sprintf(" of %d", *page.Total)
	}
	a.renderEnvelopes(mv)
	return nil
}

// renderEnvelopes draws the envelope list, with the local filter from / and ?
// applied to the loaded page when one is set. It never asks the engine.
func (a *app) renderEnvelopes(mv *mailView) {
	rows := mv.allRows
	targets := mv.allTargets
	shown := mv.allCount
	var filterErr error
	if mv.filterTerm != "" {
		rows = nil
		targets = nil
		var match func(string) bool
		if mv.filterMode == searchRegex {
			re, err := regexp.Compile("(?i)" + mv.filterTerm)
			if err != nil {
				filterErr = err
				rows, targets = mv.allRows, mv.allTargets
			} else {
				match = re.MatchString
			}
		} else {
			needle := strings.ToLower(mv.filterTerm)
			match = func(s string) bool { return strings.Contains(strings.ToLower(s), needle) }
		}
		if filterErr == nil {
			for i, text := range mv.allRows {
				if i < len(mv.allTargets) && match(text) {
					rows = append(rows, text)
					targets = append(targets, mv.allTargets[i])
				}
			}
			shown = len(rows)
		}
	}
	msg := fmt.Sprintf("%d envelopes%s - Enter opens, :reload, q accounts", mv.allCount, mv.allTotal)
	if mv.query != "" {
		msg = fmt.Sprintf("%d matches for %q - Enter opens, :reload", mv.allCount, mv.query)
	}
	if mv.filterTerm != "" {
		if filterErr != nil {
			msg = "Regex: " + filterErr.Error()
		} else if shown == 0 {
			msg = fmt.Sprintf("no match for %q in these %d envelopes - empty / clears", mv.filterTerm, mv.allCount)
		} else {
			msg = fmt.Sprintf("%d of %d envelopes (filter %q) - Enter opens, :reload", shown, mv.allCount, mv.filterTerm)
		}
	}
	msg += ", :search, :move, dd delete"
	if mv.pageNum > 1 {
		msg += fmt.Sprintf(", page %d", mv.pageNum)
	}
	if mv.pageNum < len(mv.pageSizes) || mv.nextPage != "" {
		msg += ", :page next"
	}
	if mv.pageNum > 1 {
		msg += ", :page prev"
	}
	title := "Mail: " + mv.mailbox + " (" + mv.account + ")"
	if mv.query != "" {
		title = fmt.Sprintf("Mail: search %q in %s (%s)", mv.query, mv.mailbox, mv.account)
	}
	if mv.filterTerm != "" {
		title += fmt.Sprintf(", filter %q", mv.filterTerm)
	}
	if mv.pageNum > 1 {
		title += fmt.Sprintf(", page %d", mv.pageNum)
	}
	a.showMail(mv, title, "mail:envelopes:"+mv.account+":"+mv.mailbox, rows, targets, msg)
}

// mailFilterSet applies the / and ? search as a filter on the envelope list in
// front: only matching rows stay, an empty term clears it. The direction (?
// vs /) does not change which rows match; both keep the buffer search habit.
func (a *app) mailFilterSet(mv *mailView, term string, mode searchMode) {
	if mv == nil || mv.level != mailEnvelopes {
		return
	}
	term = strings.TrimSpace(term)
	if term == "" {
		had := mv.filterTerm != ""
		mv.filterTerm = ""
		mv.filterMode = 0
		a.renderEnvelopes(mv)
		if had {
			a.msg = "filter cleared"
		}
		return
	}
	if mode == searchRegex {
		if _, err := regexp.Compile("(?i)" + term); err != nil {
			// Keep the old filter; only report the bad pattern.
			a.msg = "Regex: " + err.Error()
			return
		}
	}
	mv.filterTerm = term
	mv.filterMode = mode
	a.renderEnvelopes(mv)
}

// mailFilterPrompt is / and ? (and \ and |) on the envelope list: the usual
// search prompt with its history, applied as a filter to the loaded page.
func (a *app) mailFilterPrompt(dir int, mode searchMode) {
	mv := a.mailHere()
	if mv == nil || mv.level != mailEnvelopes {
		return
	}
	kind, prefix := promptKindFor(dir, mode)
	term, ok := a.ask(kind, prefix, a.searchHist)
	if !ok {
		return
	}
	term = strings.TrimSpace(term)
	if term != "" {
		a.searchHist = append(a.searchHist, term)
	}
	a.mailFilterSet(mv, term, mode)
}

// mailNextPage is :page next on the envelope list: it jumps to the next page
// already loaded, or loads himalaya's nextPage token at the end. Loaded pages
// stay in the list, so coming back never asks the engine again.
func (a *app) mailNextPage(ctx context.Context, mv *mailView) error {
	if mv.level != mailEnvelopes {
		return nil
	}
	if mv.pageNum < len(mv.pageSizes) {
		mv.pageNum++
		mv.pageToken = mv.pageTokens[mv.pageNum-1]
		a.renderEnvelopes(mv)
		a.mailSelectPageStart(mv, mv.pageNum)
		return nil
	}
	if mv.nextPage == "" {
		a.msg = "no more pages"
		return nil
	}
	token := mv.nextPage
	if err := a.mailLoadPage(ctx, mv, mv.account, mv.mailbox, token, true); err != nil {
		return err
	}
	a.mailSelectPageStart(mv, mv.pageNum)
	return nil
}

// mailPrevPage is :page prev on the envelope list: the page before, already
// in the list. Nothing is unloaded and the engine is not asked.
func (a *app) mailPrevPage(ctx context.Context, mv *mailView) error {
	if mv.level != mailEnvelopes {
		return nil
	}
	if mv.pageNum <= 1 {
		a.msg = "first page"
		return nil
	}
	mv.pageNum--
	mv.pageToken = mv.pageTokens[mv.pageNum-1]
	a.renderEnvelopes(mv)
	a.mailSelectPageStart(mv, mv.pageNum)
	return nil
}

// mailSelectPageStart puts the cursor on the first envelope of a loaded page.
// With a filter active the row may be hidden; then the render stays at the top.
func (a *app) mailPageStart(mv *mailView, page int) int {
	start := 0
	for i := 0; i < page-1 && i < len(mv.pageSizes); i++ {
		start += mv.pageSizes[i]
	}
	return start
}

func (a *app) mailSelectPageStart(mv *mailView, page int) {
	if page < 1 || page > len(mv.pageSizes) {
		return
	}
	a.mailSelectEnvelopeIndex(mv, a.mailPageStart(mv, page))
}

// mailSelectEnvelopeIndex puts the cursor on the loaded envelope at idx, or
// on the next visible one when a filter hides it.
func (a *app) mailSelectEnvelopeIndex(mv *mailView, idx int) {
	if idx < 0 {
		return
	}
	for ; idx < len(mv.allTargets); idx++ {
		target := mv.allTargets[idx]
		for line, row := range mv.rows {
			if row.account == target.account && row.mailbox == target.mailbox && row.id == target.id {
				a.view.CursorRow = line
				a.view.EnsureBounds()
				return
			}
		}
	}
}

// mailLoadAtBottom loads the next page when the cursor is on the last line of
// the envelope list and himalaya has a nextPage token. It reports whether it
// ran (the caller then moves down one row into the new page).
func (a *app) mailLoadAtBottom() bool {
	mv := a.mailHere()
	if mv == nil || mv.level != mailEnvelopes || mv.nextPage == "" {
		return false
	}
	if len(a.view.Lines) == 0 || a.view.CursorRow < len(a.view.Lines)-1 {
		return false
	}
	ctx := a.curCtx
	if ctx == nil {
		ctx = context.Background()
	}
	row := a.view.CursorRow
	if err := a.mailLoadPage(ctx, mv, mv.account, mv.mailbox, mv.nextPage, true); err != nil {
		a.msg = err.Error()
		return true
	}
	a.view.CursorRow = row
	a.view.EnsureBounds()
	a.msg = fmt.Sprintf("loaded page %d - %d envelopes%s", mv.pageNum, len(mv.allRows), mv.allTotal)
	return true
}

// moveDown is j, Down and Ctrl-N: at the end of the envelope list it loads
// the next page first, then moves onto its first row.
func (a *app) moveDown() {
	a.mailLoadAtBottom()
	a.view.MoveDown()
}

// pageDown is Space and PgDn: it loads the next page at the list end too.
func (a *app) pageDown() {
	a.mailLoadAtBottom()
	a.view.CursorRow += a.height()
	a.view.EnsureBounds()
}

// mailSelectedRow is the message m and d act on: the line under the cursor in
// the envelope list, or the message in front on the message level.
func (a *app) mailSelectedRow(mv *mailView) (mailRow, bool) {
	switch mv.level {
	case mailEnvelopes:
		row, ok := mv.rows[a.view.CursorRow]
		if ok && row.id != "" {
			return row, true
		}
	case mailMessage:
		if mv.msg != nil {
			subject := mv.msg.Envelope.Subject
			if strings.TrimSpace(subject) == "" {
				subject = "(no subject)"
			}
			return mailRow{account: mv.account, mailbox: mv.mailbox, id: mv.msg.Envelope.ID, subject: subject}, true
		}
	}
	return mailRow{}, false
}

// mailAfterChange takes a moved or deleted message out of the loaded list
// without fetching anything: the loaded pages stay, the row disappears and the
// cursor lands on the next envelope after the removed one (loading the next
// page when the removed row was the last loaded one and himalaya has more).
func (a *app) mailAfterChange(ctx context.Context, mv *mailView, row mailRow) error {
	mv.msg = nil
	mv.level = mailEnvelopes
	idx := -1
	for i, target := range mv.allTargets {
		if target.account == row.account && target.mailbox == row.mailbox && target.id == row.id {
			idx = i
			break
		}
	}
	if idx < 0 {
		a.renderEnvelopes(mv)
		return nil
	}
	// Which loaded page held the envelope? Its size shrinks by one.
	page, start := 1, 0
	for page <= len(mv.pageSizes) {
		end := start + mv.pageSizes[page-1]
		if idx < end {
			break
		}
		start = end
		page++
	}
	if page <= len(mv.pageSizes) && mv.pageSizes[page-1] > 0 {
		mv.pageSizes[page-1]--
	}
	mv.allRows = append(mv.allRows[:idx], mv.allRows[idx+1:]...)
	mv.allTargets = append(mv.allTargets[:idx], mv.allTargets[idx+1:]...)
	mv.allCount = len(mv.allRows)
	a.renderEnvelopes(mv)
	if idx < len(mv.allTargets) {
		a.mailSelectEnvelopeIndex(mv, idx)
		return nil
	}
	if mv.nextPage != "" {
		if err := a.mailLoadPage(ctx, mv, mv.account, mv.mailbox, mv.nextPage, true); err != nil {
			return err
		}
		a.mailSelectEnvelopeIndex(mv, idx)
		return nil
	}
	if len(mv.allTargets) > 0 {
		a.mailSelectEnvelopeIndex(mv, len(mv.allTargets)-1)
	}
	return nil
}

// mailReloadEnvelopes fetches the envelope list from its first page again,
// keeping the search query and account; loaded later pages are dropped.
func (a *app) mailReloadEnvelopes(ctx context.Context, mv *mailView) error {
	if mv.query != "" {
		return a.mailSearch(ctx, mv, mv.query)
	}
	return a.mailEnvelopes(ctx, mv, mv.account, mv.mailbox)
}

// mailMoveConfirm is the y/n question after m: only y moves the message.
func (a *app) mailMoveConfirm(mv *mailView, row mailRow, to string) func(keymap.Key) {
	return func(k keymap.Key) {
		if k.Code == keymap.KeyRune && (k.Rune == 'y' || k.Rune == 'Y') {
			if err := a.mailMoveNow(a.curCtx, mv, row, to); err != nil {
				a.msg = err.Error()
			}
			return
		}
		a.msg = "move cancelled"
	}
}

// mailMoveNow hands the message to the engine and shows the list again.
func (a *app) mailMoveNow(ctx context.Context, mv *mailView, row mailRow, to string) error {
	n, err := mv.src.Move(ctx, row.account, row.mailbox, []string{row.id}, to)
	if err != nil {
		return err
	}
	if err := a.mailAfterChange(ctx, mv, row); err != nil {
		return err
	}
	a.msg = fmt.Sprintf("moved %d message(s) to %s", n, to)
	return nil
}

// mailDeleteConfirm is gone: dd deletes the message under the cursor.
// mailDeleteKey handles the d of dd on the envelope list and on an open
// message: the first d asks for the second, the second within two seconds
// hands the message to Delete and reloads the list.
func (a *app) mailDeleteKey(ctx context.Context, mv *mailView) bool {
	row, ok := a.mailSelectedRow(mv)
	if !ok {
		a.msg = "no message selected"
		return true
	}
	if mv.dArmedAt.IsZero() || time.Since(mv.dArmedAt) > 2*time.Second {
		mv.dArmedAt = time.Now()
		a.msg = fmt.Sprintf("press d again to delete %q", row.subject)
		return true
	}
	mv.dArmedAt = time.Time{}
	if err := a.mailDeleteNow(ctx, mv, row); err != nil {
		a.msg = err.Error()
	}
	return true
}

// mailDeleteNow hands the message to the engine and shows the list again.
func (a *app) mailDeleteNow(ctx context.Context, mv *mailView, row mailRow) error {
	res, err := mv.src.Delete(ctx, row.account, row.mailbox, []string{row.id})
	if err != nil {
		return err
	}
	if err := a.mailAfterChange(ctx, mv, row); err != nil {
		return err
	}
	if res.Action != "" {
		a.msg = fmt.Sprintf("deleted %d message(s) (%s)", res.Count, res.Action)
	} else {
		a.msg = fmt.Sprintf("deleted %d message(s)", res.Count)
	}
	return nil
}

// envelopeRow is one list line: number on the page, sender, subject, then
// date and the marks a reader wants to hear.
func envelopeRow(env mail.Envelope, n int) string {
	when := "????-??-??"
	if !env.Date.IsZero() {
		when = env.Date.Local().Format("2006-01-02 15:04")
	}
	from := envelopeFrom(env.From)
	subject := env.Subject
	if strings.TrimSpace(subject) == "" {
		subject = "(no subject)"
	}
	text := fmt.Sprintf("%2d  %s  %s  %s", n, from, subject, when)
	if !mailSeen(env.Flags) {
		text += "  [unread]"
	}
	if env.HasAttachment {
		text += "  [attachment]"
	}
	return text
}

func envelopeFrom(addrs []mail.Address) string {
	if len(addrs) == 0 {
		return "(no sender)"
	}
	a := addrs[0]
	if a.Name != "" {
		return a.Name
	}
	if a.Email != "" {
		return a.Email
	}
	return "(no sender)"
}

func mailSeen(flags []string) bool {
	for _, f := range flags {
		if strings.EqualFold(strings.TrimPrefix(f, "\\"), "seen") {
			return true
		}
	}
	return false
}

// showMail lays the mail rows out as the page of the buffer: one heading, then
// the rows, each wrapped to the width; every line of a row points at the same
// target.
func (a *app) showMail(mv *mailView, heading, url string, rows []string, targets []mailRow, msg string) {
	cols := a.pageWidth()
	lines := []browser.Line{{Text: heading, Heading: 1}}
	mapping := make(map[int]mailRow, len(targets))
	if len(rows) == 0 {
		lines = append(lines, browser.Line{Text: "(empty)", Field: -1})
	}
	for i, text := range rows {
		for _, w := range wrap(text, cols) {
			if i < len(targets) {
				mapping[len(lines)] = targets[i]
			}
			lines = append(lines, browser.Line{Text: w, Field: -1})
		}
	}
	p := browser.BuiltPage(heading, lines)
	p.URL = url
	mv.rows = mapping
	mv.page = p
	if len(a.bufs) > 0 && a.cur < len(a.bufs) {
		a.bufs[a.cur].mail = mv
	}
	a.setPage(p)
	a.msg = msg
	// Skip the heading: the cursor starts on the first row.
	if len(lines) > 1 {
		a.view.CursorRow = 1
		a.view.EnsureBounds()
	}
}

// mailEnter is Enter on a mail page: a row goes one level deeper.
func (a *app) mailEnter(ctx context.Context, mv *mailView) error {
	// On an open message a link under the cursor opens like on any page:
	// HTML mail carries its links from the layout, plain text URLs are found
	// by plainLinks. Attachment rows still resolve through mv.rows below.
	if mv.level == mailMessage {
		if l := a.currentLink(); l != nil {
			if err := a.open(ctx, l.Href); err != nil {
				a.msg = err.Error()
			}
			return nil
		}
	}
	row, ok := mv.rows[a.view.CursorRow]
	if !ok {
		a.msg = "no entry on this line"
		return nil
	}
	switch mv.level {
	case mailAccounts:
		if mv.pickAccount {
			mv.pickAccount = false
			a.startCompose(ctx, composeNew, row.account, mv, nil)
			return nil
		}
		return a.mailEnvelopes(ctx, mv, row.account, "INBOX")
	case mailMailboxes:
		return a.mailEnvelopes(ctx, mv, row.account, row.mailbox)
	case mailEnvelopes:
		mv.listRow = a.view.CursorRow
		return a.mailRead(ctx, mv, row)
	case mailMessage:
		if row.part != "" {
			return a.mailReadAttachment(ctx, mv, row)
		}
	}
	return nil
}

// mailRead fetches one message and shows it with its headers, body and
// attachments.
func (a *app) mailRead(ctx context.Context, mv *mailView, row mailRow) error {
	msg, err := mv.src.Read(ctx, row.account, row.mailbox, row.id)
	if err != nil {
		a.msg = err.Error()
		return err
	}
	mv.account, mv.mailbox = row.account, row.mailbox
	mv.msg = &msg
	addrs := make([]mail.Address, 0, 16)
	addrs = append(addrs, msg.Headers.From...)
	addrs = append(addrs, msg.Headers.To...)
	addrs = append(addrs, msg.Headers.Cc...)
	addrs = append(addrs, msg.Headers.Bcc...)
	addrs = append(addrs, msg.Envelope.From...)
	addrs = append(addrs, msg.Envelope.To...)
	a.rememberMailAddresses(row.account, addrs)
	a.renderMessage(ctx, mv)
	return nil
}

// renderMessage lays one message out: a heading with the subject, the header
// block, attachment lines, then the body. HTML is preferred and laid out by
// the engine (HTML view, not Markdown, scripts off, no network); plain text is
// the fallback. Runs of empty lines collapse to one. Every attachment line
// points at its MIME part so :save saves what the cursor is on.
func (a *app) renderMessage(ctx context.Context, mv *mailView) {
	msg := mv.msg
	headers := msg.Headers
	if len(headers.From) == 0 {
		headers.From = msg.Envelope.From
	}
	if len(headers.To) == 0 {
		headers.To = msg.Envelope.To
	}
	subject := headers.Subject
	if strings.TrimSpace(subject) == "" {
		subject = msg.Envelope.Subject
	}
	if strings.TrimSpace(subject) == "" {
		subject = "(no subject)"
	}
	cols := a.pageWidth()
	lines := []browser.Line{{Text: subject, Heading: 1}}
	mapping := make(map[int]mailRow)
	addLine := func(text string) {
		for _, w := range wrap(text, cols) {
			lines = append(lines, browser.Line{Text: w, Field: -1})
		}
	}
	if s := joinAddresses(headers.From); s != "" {
		addLine("From: " + s)
	}
	if s := joinAddresses(headers.To); s != "" {
		addLine("To: " + s)
	}
	if s := joinAddresses(headers.Cc); s != "" {
		addLine("Cc: " + s)
	}
	if !headers.Date.IsZero() || !msg.Envelope.Date.IsZero() {
		d := headers.Date
		if d.IsZero() {
			d = msg.Envelope.Date
		}
		addLine("Date: " + d.Local().Format("2006-01-02 15:04"))
	}
	attachments := messageAttachments(msg)
	addLine(fmt.Sprintf("Attachments: %d", len(attachments)))
	for _, part := range attachments {
		name := part.Filename
		if strings.TrimSpace(name) == "" {
			name = "(unnamed)"
		}
		first := len(lines)
		mime := part.MIME
		if mime == "" {
			mime = "unknown"
		}
		addLine(fmt.Sprintf("  %s (%s, %s)", name, mime, humanSize(part.Size)))
		// Every wrapped line of this attachment resolves to the same part, so
		// Enter works wherever the cursor sits on the name.
		for i := first; i < len(lines); i++ {
			mapping[i] = mailRow{account: mv.account, mailbox: mv.mailbox, id: msg.Envelope.ID, part: part.ID}
		}
	}
	// The HTML part wins over text/plain: the rendered page is what the
	// message looks like. If the layout fails, the plain text or a plain
	// conversion stands in.
	bodyLines := a.mailBodyLines(ctx, subject, msg.HTML, msg.Text, cols)
	lines = append(lines, browser.Line{Text: "", Field: -1})
	if len(bodyLines) == 0 {
		addLine("(no text body)")
	} else {
		lines = append(lines, bodyLines...)
	}
	heading := "Mail: " + subject
	p := browser.BuiltPage(heading, lines)
	p.URL = "mail:message:" + mv.account + ":" + mv.mailbox + ":" + msg.Envelope.ID
	mv.level = mailMessage
	mv.rows = mapping
	mv.page = p
	if len(a.bufs) > 0 && a.cur < len(a.bufs) {
		a.bufs[a.cur].mail = mv
	}
	a.setPage(p)
	if len(lines) > 1 {
		a.view.CursorRow = 1
		a.view.EnsureBounds()
	}
	hint := ":seen :mark :save :reply :forward, q back"
	if mailHasFlag(msg.Envelope.Flags, "seen") {
		hint = "read - " + hint
	} else {
		hint = "unread - " + hint
	}
	a.msg = hint
}

// mailBodyLines lays out a message body (HTML preferred, plain text fallback)
// and returns the lines with blank runs collapsed and trimmed. Shared by the
// mail message view and the Apple-notes view.
func (a *app) mailBodyLines(ctx context.Context, subject, htmlBody, textBody string, cols int) []browser.Line {
	var bodyLines []browser.Line
	rendered := false
	if strings.TrimSpace(htmlBody) != "" {
		if p, err := browser.LoadHTML(ctx, mailHTMLSession(), "about:blank", htmlBody, subject, cols, nil); err == nil {
			bodyLines = append(bodyLines, p.Lines...)
			rendered = true
		}
	}
	if !rendered {
		body := textBody
		if strings.TrimSpace(body) == "" && strings.TrimSpace(htmlBody) != "" {
			body = htmlmd.Convert(htmlBody)
		}
		if strings.TrimSpace(body) != "" {
			for _, src := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
				if strings.TrimSpace(src) == "" {
					bodyLines = append(bodyLines, browser.Line{Text: "", Field: -1})
					continue
				}
				for _, w := range wrap(src, cols) {
					l := browser.Line{Text: w, Field: -1}
					l.Links = plainLinks(w)
					bodyLines = append(bodyLines, l)
				}
			}
		}
	}
	return trimBlankEnds(collapseBlankLines(bodyLines))
}

func messageAttachments(msg *mail.Message) []mail.Part {
	out := make([]mail.Part, 0)
	for _, p := range msg.Parts {
		if p.Role == "attachment" {
			out = append(out, p)
		}
	}
	return out
}

func joinAddresses(addrs []mail.Address) string {
	parts := make([]string, 0, len(addrs))
	for _, a := range addrs {
		switch {
		case a.Name != "" && a.Email != "":
			parts = append(parts, a.Name+" <"+a.Email+">")
		case a.Email != "":
			parts = append(parts, a.Email)
		case a.Name != "":
			parts = append(parts, a.Name)
		}
	}
	return strings.Join(parts, ", ")
}

// humanSize formats a byte count for a reader: decimal, with a comma.
func humanSize(n int) string {
	if n < 1000 {
		return fmt.Sprintf("%d B", n)
	}
	units := []string{"KB", "MB", "GB"}
	v := float64(n) / 1000
	unit := 0
	for v >= 1000 && unit < len(units)-1 {
		v /= 1000
		unit++
	}
	s := fmt.Sprintf("%.1f %s", v, units[unit])
	return strings.Replace(s, ".", ",", 1)
}

// mailHasFlag reports whether the flag list carries the IANA name (or its
// backslash form).
func mailHasFlag(flags []string, flag string) bool {
	for _, f := range flags {
		if strings.EqualFold(strings.TrimPrefix(f, "\\"), flag) {
			return true
		}
	}
	return false
}

// mailToggleFlag is u (!) on a message: the flag flips on the server, the
// answer is shown and the page is drawn again with the new mark.
func (a *app) mailToggleFlag(ctx context.Context, mv *mailView, flag string) error {
	if mv.level != mailMessage || mv.msg == nil {
		return nil
	}
	on := !mailHasFlag(mv.msg.Envelope.Flags, flag)
	res, err := mv.src.SetFlag(ctx, mv.account, mv.mailbox, []string{mv.msg.Envelope.ID}, flag, on)
	if err != nil {
		a.msg = err.Error()
		return err
	}
	if on {
		mv.msg.Envelope.Flags = append(mv.msg.Envelope.Flags, flag)
	} else {
		kept := mv.msg.Envelope.Flags[:0]
		for _, f := range mv.msg.Envelope.Flags {
			if !strings.EqualFold(strings.TrimPrefix(f, "\\"), flag) {
				kept = append(kept, f)
			}
		}
		mv.msg.Envelope.Flags = kept
	}
	// Keep the loaded list row in step so :back shows the new unread mark
	// without fetching the page again.
	for i, row := range mv.allTargets {
		if row.account == mv.account && row.mailbox == mv.mailbox && row.id == mv.msg.Envelope.ID && i < len(mv.allRows) {
			mv.allRows[i] = envelopeRow(mv.msg.Envelope, i+1)
			break
		}
	}
	a.renderMessage(ctx, mv)
	done := flag + " added"
	if !on {
		done = flag + " removed"
	}
	if res.Queued {
		done += " (queued)"
	}
	a.msg = fmt.Sprintf("%s - %d changed", done, res.Count)
	return nil
}

// mailReadAttachment downloads one attachment into the profile's cache and
// opens it like a local file, so PDFs and text files are read by the same
// document readers as everywhere else. The cached file stays there for the
// session; :save still writes a chosen copy with O_EXCL.
func (a *app) mailReadAttachment(ctx context.Context, mv *mailView, row mailRow) error {
	if mv.msg == nil {
		return fmt.Errorf("no open message")
	}
	var part *mail.Part
	for i := range mv.msg.Parts {
		if mv.msg.Parts[i].ID == row.part {
			part = &mv.msg.Parts[i]
			break
		}
	}
	if part == nil {
		err := fmt.Errorf("attachment %s not found", row.part)
		a.msg = err.Error()
		return err
	}
	name := strings.TrimSpace(part.Filename)
	if name == "" {
		name = "attachment"
	}
	ext := filepath.Ext(name)
	if ext == "" && part.MIME != "" {
		if exts, err := mime.ExtensionsByType(part.MIME); err == nil && len(exts) > 0 {
			ext = exts[0]
		}
	}
	if ext == "" {
		ext = ".bin"
	}
	dir := ""
	if a.prof != nil {
		dir = filepath.Join(a.prof.Dir(), "mail-attachments")
	} else {
		dir = filepath.Join(os.TempDir(), "suntoad-mail-attachments")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		a.msg = err.Error()
		return err
	}
	base := sanitizeAttachmentName(name)
	if filepath.Ext(base) == "" {
		base += ext
	}
	path := filepath.Join(dir, sanitizeAttachmentName(row.id)+"-"+sanitizeAttachmentName(row.part)+"-"+base)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		a.msg = err.Error()
		return err
	}
	n, err := mv.src.Download(ctx, row.account, row.mailbox, row.id, row.part, f)
	closeErr := f.Close()
	if err != nil {
		os.Remove(path)
		a.msg = err.Error()
		return err
	}
	if closeErr != nil {
		a.msg = closeErr.Error()
		return closeErr
	}
	if err := a.open(ctx, path); err != nil {
		a.msg = err.Error()
		return err
	}
	a.msg = fmt.Sprintf("attachment %s (%s) - B back", name, humanSize(int(n)))
	return nil
}

// sanitizeAttachmentName keeps a cache file name inside its directory: no
// separators, no control characters, no empty name.
func sanitizeAttachmentName(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = filepath.Base(name)
	if name == "." || name == "/" || name == "" {
		return "attachment"
	}
	return strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r < 32 || r == 127 {
			return '_'
		}
		return r
	}, name)
}

// mailSaveAttachmentTo is :save <path>: the attachment under the cursor (or
// the only one) goes into path, never overwriting an existing file.
func (a *app) mailSaveAttachmentTo(ctx context.Context, mv *mailView, path string) error {
	if mv.level != mailMessage || mv.msg == nil {
		return fmt.Errorf(":save needs an open message")
	}
	row, has := mv.rows[a.view.CursorRow]
	if !has || row.part == "" {
		atts := messageAttachments(mv.msg)
		if len(atts) != 1 {
			return fmt.Errorf("put the cursor on an attachment line - :save <path> saves it")
		}
		row = mailRow{account: mv.account, mailbox: mv.mailbox, id: mv.msg.Envelope.ID, part: atts[0].ID}
	}
	n, err := a.saveAttachmentFile(ctx, mv, row.part, path)
	if err != nil {
		return err
	}
	a.msg = fmt.Sprintf("saved %s (%s)", path, humanSize(int(n)))
	return nil
}

// saveAttachmentFile writes one part into path: O_EXCL is the promise that an
func (a *app) saveAttachmentFile(ctx context.Context, mv *mailView, partID, path string) (int64, error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return 0, fmt.Errorf("file exists, not overwritten: %s", path)
		}
		return 0, err
	}
	n, derr := mv.src.Download(ctx, mv.account, mv.mailbox, mv.msg.Envelope.ID, partID, f)
	cerr := f.Close()
	if derr != nil {
		os.Remove(path)
		return 0, derr
	}
	if cerr != nil {
		os.Remove(path)
		return 0, cerr
	}
	return n, nil
}

// mailBackToEnvelopes leaves the message and draws the loaded envelope list
// again, without asking the engine; the cursor returns to the envelope it
// came from.
func (a *app) mailBackToEnvelopes(ctx context.Context, mv *mailView) error {
	mv.msg = nil
	mv.level = mailEnvelopes
	a.renderEnvelopes(mv)
	if mv.listRow > 0 && mv.listRow < len(a.view.Lines) {
		a.view.CursorRow = mv.listRow
		a.view.EnsureBounds()
	}
	return nil
}

// mailReload is r on a mail page: the same level again from the engine.
func (a *app) mailReload(ctx context.Context, mv *mailView) error {
	switch mv.level {
	case mailAccounts:
		return a.mailAccounts(ctx, mv)
	case mailMailboxes:
		return a.mailMailboxes(ctx, mv, mv.account)
	case mailEnvelopes:
		return a.mailReloadEnvelopes(ctx, mv)
	case mailMessage:
		if mv.msg != nil {
			return a.mailRead(ctx, mv, mailRow{account: mv.account, mailbox: mv.mailbox, id: mv.msg.Envelope.ID})
		}
	}
	return nil
}

// mailNextAccount is a on a mail page: the next account's mailboxes.
func (a *app) mailNextAccount(ctx context.Context, mv *mailView) error {
	accs, err := mv.src.Accounts(ctx)
	if err != nil {
		a.msg = err.Error()
		return err
	}
	if len(accs) == 0 {
		a.msg = "no accounts configured"
		return nil
	}
	next := 0
	for i, acc := range accs {
		if acc.Name == mv.account {
			next = (i + 1) % len(accs)
			break
		}
	}
	return a.mailMailboxes(ctx, mv, accs[next].Name)
}

// mailClose is q on a mail page: the buffer goes, the one behind comes back.
func (a *app) mailClose() {
	if len(a.bufs) <= 1 {
		a.msg = "last buffer - :q quits st"
		return
	}
	i := a.cur
	a.bufs = append(a.bufs[:i], a.bufs[i+1:]...)
	if i >= len(a.bufs) {
		i = len(a.bufs) - 1
	}
	a.restoreBuffer(i)
	a.msg = "mail closed - " + a.msg
}
