package main

// Recipient completion for mailing: no external address book, only what the
// mail view has seen. Addresses from loaded envelopes, opened messages and
// sent mail are kept per account in the profile directory (name, address,
// count, last seen) and offered on To/Cc/Bcc with Tab. Nothing here talks to
// the network.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gurucoyote/suntoad/internal/mail"
)

const maxAddressesPerAccount = 1000

// addressEntry is one remembered recipient.
type addressEntry struct {
	Name  string    `json:"name,omitempty"`
	Email string    `json:"email"`
	Count int       `json:"count"`
	Last  time.Time `json:"last"`
}

// addressFile is the JSON layout of mail-addresses.json.
type addressFile struct {
	Accounts map[string][]addressEntry `json:"accounts"`
}

// addressBook is the in-memory list plus its optional file.
type addressBook struct {
	mu       sync.Mutex
	path     string
	Accounts map[string][]addressEntry
}

func newAddressBook(path string) *addressBook {
	return &addressBook{path: path, Accounts: map[string][]addressEntry{}}
}

// load reads the file; a missing or broken file starts empty, because a
// completion helper must never block mail.
func (b *addressBook) load() {
	if b.path == "" {
		return
	}
	raw, err := os.ReadFile(b.path)
	if err != nil {
		return
	}
	var f addressFile
	if json.Unmarshal(raw, &f) != nil || f.Accounts == nil {
		return
	}
	for acc, list := range f.Accounts {
		b.sort(list)
		f.Accounts[acc] = list
	}
	b.Accounts = f.Accounts
}

func (b *addressBook) sort(list []addressEntry) {
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].Count != list[j].Count {
			return list[i].Count > list[j].Count
		}
		if !list[i].Last.Equal(list[j].Last) {
			return list[i].Last.After(list[j].Last)
		}
		return strings.ToLower(list[i].Email) < strings.ToLower(list[j].Email)
	})
}

// save writes the file atomically with 0600; the list is local state, not
// repository data.
func (b *addressBook) save() error {
	if b.path == "" {
		return nil
	}
	raw, err := json.MarshalIndent(addressFile{Accounts: b.Accounts}, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(b.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "mail-addresses-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Chmod(name, 0o600); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, b.path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

// remember adds addresses to one account: same address in one call counts
// once, a repeated occurrence raises Count and refreshes Last. Empty
// addresses, as in a From line without an address, are skipped.
func (b *addressBook) remember(account string, addrs []mail.Address) {
	account = strings.TrimSpace(account)
	if account == "" || len(addrs) == 0 {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	list := b.Accounts[account]
	now := time.Now()
	seen := map[string]bool{}
	for _, a := range addrs {
		email := strings.TrimSpace(a.Email)
		if email == "" {
			continue
		}
		key := strings.ToLower(email)
		if seen[key] {
			continue
		}
		seen[key] = true
		found := false
		for i := range list {
			if strings.EqualFold(list[i].Email, email) {
				if strings.TrimSpace(a.Name) != "" {
					list[i].Name = strings.TrimSpace(a.Name)
				}
				list[i].Count++
				list[i].Last = now
				found = true
				break
			}
		}
		if !found {
			list = append(list, addressEntry{
				Name:  strings.TrimSpace(a.Name),
				Email: email,
				Count: 1,
				Last:  now,
			})
		}
	}
	b.sort(list)
	if len(list) > maxAddressesPerAccount {
		list = list[:maxAddressesPerAccount]
	}
	b.Accounts[account] = list
	_ = b.save()
}

// candidates returns the addresses of account that match query at the start
// of the name or the email address, best first (count, then recency). An
// empty query offers the whole list.
func (b *addressBook) candidates(account, query string) []addressEntry {
	b.mu.Lock()
	defer b.mu.Unlock()
	list := b.Accounts[account]
	q := strings.ToLower(strings.TrimSpace(query))
	out := make([]addressEntry, 0, len(list))
	for _, e := range list {
		if q == "" ||
			strings.HasPrefix(strings.ToLower(e.Email), q) ||
			strings.HasPrefix(strings.ToLower(e.Name), q) {
			out = append(out, e)
			if len(out) >= 50 {
				break
			}
		}
	}
	b.sort(out)
	return out
}

// addrLabel is what Tab inserts and the status line shows.
func addrLabel(e addressEntry) string {
	if strings.TrimSpace(e.Name) != "" {
		return e.Name + " <" + e.Email + ">"
	}
	return e.Email
}

// addressBookFor is the app's book, loaded from the profile on first use.
func (a *app) addressBookFor() *addressBook {
	if a.addrBook == nil {
		path := ""
		if a.prof != nil {
			path = filepath.Join(a.prof.Dir(), "mail-addresses.json")
		}
		b := newAddressBook(path)
		b.load()
		a.addrBook = b
	}
	return a.addrBook
}

// rememberMailAddresses adds addresses to the account's list.
func (a *app) rememberMailAddresses(account string, addrs []mail.Address) {
	if len(addrs) == 0 {
		return
	}
	a.addressBookFor().remember(account, addrs)
}

// addrCompletion is the state of one Tab cycle, so repeated Tab steps through
// the matches instead of searching again.
type addrCompletion struct {
	row      int
	start    int
	end      int
	inserted string
	matches  []addressEntry
	idx      int
}

// tryCompleteRecipient is Tab in a compose buffer on a To, Cc or Bcc header
// line: the token under the cursor completes by name or address, repeated Tab
// cycles the matches. It returns false when Tab should stay a tab (body or
// another line).
func (a *app) tryCompleteRecipient() bool {
	s := a.edit
	if s == nil || len(a.bufs) == 0 || a.cur >= len(a.bufs) || a.bufs[a.cur].compose == nil {
		return false
	}
	account := a.bufs[a.cur].compose.account
	row, col := s.ed.Cursor()
	lines := s.ed.Lines()
	if row < 0 || row >= len(lines) {
		return false
	}
	line := lines[row]
	raw := string(line)
	colon := strings.IndexByte(raw, ':')
	if colon < 0 {
		return false
	}
	hdr := strings.ToLower(strings.TrimSpace(raw[:colon]))
	if hdr != "to" && hdr != "cc" && hdr != "bcc" {
		return false
	}
	for i := 0; i < row; i++ {
		if strings.TrimSpace(string(lines[i])) == "" {
			return false
		}
	}
	if col > len(line) {
		col = len(line)
	}
	start := colon + 1
	for i := col - 1; i >= colon+1; i-- {
		if line[i] == ',' || line[i] == ';' {
			start = i + 1
			break
		}
	}
	for start < col && (line[start] == ' ' || line[start] == '\t') {
		start++
	}
	token := string(line[start:col])

	var c *addrCompletion
	if old := s.comp; old != nil && old.row == row && old.start == start && old.end == col && token == old.inserted {
		c = old
		c.idx = (c.idx + 1) % len(c.matches)
	} else {
		matches := a.addressBookFor().candidates(account, token)
		if len(matches) == 0 {
			if strings.TrimSpace(token) == "" {
				a.msg = "no known addresses yet - they come from loaded mails"
			} else {
				a.msg = fmt.Sprintf("no address matches %q", token)
			}
			return true
		}
		c = &addrCompletion{row: row, start: start, matches: matches}
		c.end = col
		for c.end < len(line) && line[c.end] != ',' && line[c.end] != ';' {
			c.end++
		}
		for c.end > start && (line[c.end-1] == ' ' || line[c.end-1] == '\t') {
			c.end--
		}
	}
	label := addrLabel(c.matches[c.idx])
	a.editChange(func() {
		s.ed.DeleteRange(row, c.start, row, c.end)
		s.ed.SetCursor(row, c.start)
		s.ed.InsertString(label)
	})
	c.inserted = label
	c.end = c.start + len([]rune(label))
	s.comp = c
	if len(c.matches) > 1 {
		a.msg = fmt.Sprintf("recipient %d/%d: %s (Tab next)", c.idx+1, len(c.matches), label)
	} else {
		a.msg = fmt.Sprintf("recipient: %s", label)
	}
	return true
}
