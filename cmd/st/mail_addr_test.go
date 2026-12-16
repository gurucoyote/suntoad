package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gurucoyote/suntoad/internal/mail"
	"github.com/gurucoyote/suntoad/keymap"
)

// TestAddressBookRememberSortPersist: addresses count and sort by frequency
// and recency, persist as JSON and load back.
func TestAddressBookRememberSortPersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mail-addresses.json")
	b := newAddressBook(path)
	alice := mail.Address{Name: "Alice", Email: "Alice@example.org"}
	alfred := mail.Address{Name: "Alfred", Email: "alfred@example.org"}
	b.remember("work", []mail.Address{alice, alfred})
	b.remember("work", []mail.Address{alice})
	b.remember("work", []mail.Address{{Name: "Alice", Email: "alice@example.org"}})
	got := b.candidates("work", "al")
	if len(got) != 2 || got[0].Email != "Alice@example.org" || got[0].Count != 3 || got[1].Email != "alfred@example.org" {
		t.Fatalf("candidates after remembers: %+v", got)
	}
	if got := b.candidates("work", "alfred@"); len(got) != 1 || got[0].Name != "Alfred" {
		t.Fatalf("email prefix: %+v", got)
	}
	if got := b.candidates("work", "zzz"); len(got) != 0 {
		t.Fatalf("unknown query gave %+v", got)
	}
	if got := b.candidates("other", "al"); len(got) != 0 {
		t.Fatalf("other account saw %+v", got)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("address file: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("address file mode %o, want 600", info.Mode().Perm())
	}
	again := newAddressBook(path)
	again.load()
	got = again.candidates("work", "alice")
	if len(got) != 1 || got[0].Name != "Alice" || got[0].Count != 3 {
		t.Fatalf("loaded candidates: %+v", got)
	}
}

// TestMailRemembersAddresses: loading an envelope page adds sender and
// recipient addresses to the account's list.
func TestMailRemembersAddresses(t *testing.T) {
	src := testSource()
	a := mailTestApp(t, src)
	if err := a.mailCommand(context.Background(), "work INBOX"); err != nil {
		t.Fatal(err)
	}
	got := a.addressBookFor().candidates("work", "alice")
	if len(got) != 1 || got[0].Email != "alice@example.org" {
		t.Fatalf("sender not remembered: %+v", got)
	}
	if got := a.addressBookFor().candidates("work", "bob@"); len(got) != 1 || got[0].Email != "bob@example.org" {
		t.Fatalf("second sender not remembered: %+v", got)
	}
}

// TestComposeRecipientCompletion: Tab on the To line completes by name or
// address; repeated Tab cycles the matches; no match reports and leaves the
// text alone.
func TestComposeRecipientCompletion(t *testing.T) {
	src := testSource()
	a := mailTestApp(t, src)
	a.addrBook = newAddressBook("")
	a.addrBook.remember("work", []mail.Address{
		{Name: "Alice", Email: "alice@example.org"},
		{Name: "Alfred", Email: "alfred@example.org"},
	})
	ctx := context.Background()
	a.startCompose(ctx, composeNew, "work", nil, nil)
	if a.edit == nil || len(a.bufs) == 0 || a.bufs[a.cur].compose == nil {
		t.Fatalf("compose editor not open: edit %v bufs %d", a.edit, len(a.bufs))
	}
	a.edit.ed.SetCursor(1, 4)
	a.edit.ed.InsertString("al")
	a.edit.ed.SetCursor(1, 6)
	if !a.insertKey(keymap.Key{Code: keymap.KeyTab}) {
		t.Fatal("Tab was not eaten by completion")
	}
	line := string(a.edit.ed.Lines()[1])
	if line != "To: Alfred <alfred@example.org>" {
		t.Fatalf("after first Tab: %q (msg %q)", line, a.msg)
	}
	if !strings.Contains(a.msg, "1/2") || !strings.Contains(a.msg, "Alfred") {
		t.Fatalf("status %q", a.msg)
	}
	// Repeated Tab cycles to the second match without typing again.
	if !a.insertKey(keymap.Key{Code: keymap.KeyTab}) {
		t.Fatal("second Tab was not eaten")
	}
	line = string(a.edit.ed.Lines()[1])
	if line != "To: Alice <alice@example.org>" {
		t.Fatalf("after second Tab: %q (msg %q)", line, a.msg)
	}
	if !strings.Contains(a.msg, "2/2") {
		t.Fatalf("status %q", a.msg)
	}
	// A third Tab returns to the first.
	a.insertKey(keymap.Key{Code: keymap.KeyTab})
	if line = string(a.edit.ed.Lines()[1]); line != "To: Alfred <alfred@example.org>" {
		t.Fatalf("after third Tab: %q", line)
	}

	// No match leaves the token and reports it.
	b := mailTestApp(t, testSource())
	b.addrBook = newAddressBook("")
	b.startCompose(ctx, composeNew, "work", nil, nil)
	b.edit.ed.SetCursor(1, 4)
	b.edit.ed.InsertString("zz")
	b.edit.ed.SetCursor(1, 6)
	if !b.insertKey(keymap.Key{Code: keymap.KeyTab}) {
		t.Fatal("Tab with no match was not eaten")
	}
	if got := string(b.edit.ed.Lines()[1]); got != "To: zz" {
		t.Fatalf("line changed on no match: %q", got)
	}
	if !strings.Contains(b.msg, "no address matches") {
		t.Fatalf("status on no match: %q", b.msg)
	}

	// On a non-recipient line Tab stays a tab.
	b.edit.ed.SetCursor(3, 9)
	b.insertKey(keymap.Key{Code: keymap.KeyTab})
	if got := string(b.edit.ed.Lines()[3]); !strings.Contains(got, "\t") {
		t.Fatalf("Tab on Subject line inserted no tab: %q", got)
	}
}
