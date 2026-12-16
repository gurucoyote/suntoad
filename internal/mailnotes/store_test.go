package mailnotes

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/gurucoyote/suntoad/internal/mail"
)

type fakeRawStore struct {
	calls          []string
	status         mail.MailboxStatus
	statusErr      error
	messages       map[uint32][]byte
	fetchErr       map[uint32]error
	appendErr      error
	appendUID      uint32
	appendValidity uint32
	appended       [][]byte
	afterAppend    func()
	expungeErr     error
	search         []uint32
	searchErr      error
}

func newFakeRawStore() *fakeRawStore {
	return &fakeRawStore{
		status:         mail.MailboxStatus{UIDValidity: 1769361360, Messages: 1},
		messages:       map[uint32][]byte{},
		appendUID:      8,
		appendValidity: 1769361360,
	}
}

func (f *fakeRawStore) MailboxStatus(context.Context, string, string) (mail.MailboxStatus, error) {
	f.calls = append(f.calls, "status")
	if f.statusErr != nil {
		return mail.MailboxStatus{}, f.statusErr
	}
	return f.status, nil
}

func (f *fakeRawStore) RawMessage(_ context.Context, _, _ string, uid uint32) (mail.RawMessage, error) {
	f.calls = append(f.calls, fmt.Sprintf("fetch:%d", uid))
	if err := f.fetchErr[uid]; err != nil {
		return mail.RawMessage{}, err
	}
	raw, ok := f.messages[uid]
	if !ok {
		return mail.RawMessage{}, &mail.Error{Code: "message-not-found", Message: fmt.Sprintf("UID %d not found", uid)}
	}
	return mail.RawMessage{
		UID:         uid,
		UIDValidity: f.status.UIDValidity,
		Raw:         append([]byte(nil), raw...),
	}, nil
}

func (f *fakeRawStore) AppendRaw(_ context.Context, _, _ string, raw []byte) (mail.AppendResult, error) {
	f.calls = append(f.calls, "append")
	if f.appendErr != nil {
		return mail.AppendResult{}, f.appendErr
	}
	f.appended = append(f.appended, append([]byte(nil), raw...))
	uid := f.appendUID
	validity := f.appendValidity
	if uid == 0 {
		uid = 100
	}
	if validity == 0 {
		validity = f.status.UIDValidity
	}
	f.messages[uid] = append([]byte(nil), raw...)
	if f.afterAppend != nil {
		f.afterAppend()
	}
	return mail.AppendResult{UID: uid, UIDValidity: validity, Exists: len(f.messages)}, nil
}

func (f *fakeRawStore) ExpungeUID(_ context.Context, _, _ string, uid uint32) error {
	f.calls = append(f.calls, fmt.Sprintf("expunge:%d", uid))
	if f.expungeErr != nil {
		return f.expungeErr
	}
	delete(f.messages, uid)
	return nil
}

func (f *fakeRawStore) SearchHeader(_ context.Context, _, _, header, value string) ([]uint32, error) {
	f.calls = append(f.calls, "search:"+header+":"+value)
	if f.searchErr != nil {
		return nil, f.searchErr
	}
	return append([]uint32(nil), f.search...), nil
}

func (f *fakeRawStore) Capabilities(context.Context, string) (mail.Capabilities, error) {
	return mail.Capabilities{UIDPLUS: true, AppendUID: true}, nil
}

func openFixture(t *testing.T, store *fakeRawStore) *OpenedNote {
	t.Helper()
	opened, err := Open(context.Background(), store, "work", "Notes", 7)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	store.calls = nil
	return opened
}

func checkCalls(t *testing.T, got, want []string) {
	t.Helper()
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("calls = %v, want %v", got, want)
	}
}

func TestOpenCapturesBaseline(t *testing.T) {
	raw := fixtureMessage()
	store := newFakeRawStore()
	store.messages[7] = raw
	opened, err := Open(context.Background(), store, "work", "Notes", 7)
	if err != nil {
		t.Fatal(err)
	}
	if opened.Account != "work" || opened.Mailbox != "Notes" || opened.UID != 7 {
		t.Errorf("location = %+v", opened)
	}
	if opened.UIDValidity != 1769361360 || opened.RawSHA256 != Digest(raw) {
		t.Errorf("version = %+v", opened)
	}
	if opened.Note == nil || opened.Note.UUID != "11111111-2222-4333-8444-555555555555" || opened.Note.Title != "Einkauf Grüße" {
		t.Errorf("note = %+v", opened.Note)
	}
}

func TestReplaceChecksInOrderAndReplacesOnlyOldUID(t *testing.T) {
	raw := fixtureMessage()
	store := newFakeRawStore()
	store.messages[7] = raw
	store.messages[9] = []byte("other message")
	store.search = []uint32{7}
	opened := openFixture(t, store)

	res, err := Replace(context.Background(), store, opened, "Neuer Titel", "Neuer Text\n")
	if err != nil {
		t.Fatalf("Replace: %v", err)
	}
	if res.NewUID != 8 || res.OldUID != 7 || res.NewUIDValidity != 1769361360 || res.OldStillPresent || res.NewStillPresent {
		t.Errorf("result = %+v", res)
	}
	checkCalls(t, store.calls, []string{
		"status",
		"fetch:7",
		"search:X-Universally-Unique-Identifier:11111111-2222-4333-8444-555555555555",
		"append",
		"status",
		"fetch:7",
		"expunge:7",
	})
	if _, ok := store.messages[7]; ok {
		t.Error("old UID 7 was not expunged")
	}
	if string(store.messages[9]) != "other message" {
		t.Error("another message was changed or deleted")
	}
	next, err := Parse(store.messages[8])
	if err != nil {
		t.Fatalf("Parse appended: %v", err)
	}
	if next.UUID != opened.Note.UUID || next.Title != "Neuer Titel" || !strings.Contains(next.HTML, "Neuer Text") {
		t.Errorf("appended note = UUID %q title %q html %q", next.UUID, next.Title, next.HTML)
	}
}

func TestReplaceAppendFailureLeavesOldUntouched(t *testing.T) {
	raw := fixtureMessage()
	store := newFakeRawStore()
	store.messages[7] = raw
	store.search = []uint32{7}
	store.appendErr = errors.New("append failed")
	opened := openFixture(t, store)

	_, err := Replace(context.Background(), store, opened, "Titel", "Text")
	if err == nil || !strings.Contains(err.Error(), "append failed") {
		t.Fatalf("error = %v", err)
	}
	checkCalls(t, store.calls, []string{
		"status",
		"fetch:7",
		"search:X-Universally-Unique-Identifier:11111111-2222-4333-8444-555555555555",
		"append",
	})
	if _, ok := store.messages[7]; !ok {
		t.Error("old message disappeared after append failure")
	}
	if len(store.messages) != 1 {
		t.Errorf("messages = %d, want 1", len(store.messages))
	}
}

func TestReplaceConflictsBeforeAppend(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*fakeRawStore, []byte)
		raw    []byte
		want   []string
	}{
		{
			name: "UIDVALIDITY changed",
			mutate: func(s *fakeRawStore, _ []byte) {
				s.status.UIDValidity = 1769361361
			},
			want: []string{"status"},
		},
		{
			name: "raw message changed",
			mutate: func(s *fakeRawStore, raw []byte) {
				s.messages[7] = append([]byte(nil), raw...)
				s.messages[7] = append(s.messages[7], []byte("changed")...)
			},
			want: []string{"status", "fetch:7"},
		},
		{
			name: "duplicate UUID",
			mutate: func(s *fakeRawStore, _ []byte) {
				s.search = []uint32{7, 9}
			},
			want: []string{
				"status",
				"fetch:7",
				"search:X-Universally-Unique-Identifier:11111111-2222-4333-8444-555555555555",
			},
		},
		{
			name: "missing UUID",
			raw:  noteWith(noteHeaders{"X-Universally-Unique-Identifier": ""}, `<html><body><p>Text</p></body></html>`),
			mutate: func(_ *fakeRawStore, _ []byte) {
			},
			want: nil,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			raw := c.raw
			if raw == nil {
				raw = fixtureMessage()
			}
			store := newFakeRawStore()
			store.messages[7] = raw
			store.search = []uint32{7}
			opened := openFixture(t, store)
			c.mutate(store, raw)
			store.calls = nil

			_, err := Replace(context.Background(), store, opened, "Titel", "Text")
			if !errors.Is(err, ErrConflict) {
				t.Fatalf("error = %v, want ErrConflict", err)
			}
			checkCalls(t, store.calls, c.want)
			if len(store.appended) != 0 {
				t.Errorf("append was called on a conflict")
			}
		})
	}
}

func TestReplaceConflictAfterAppendWithdrawsNewUID(t *testing.T) {
	raw := fixtureMessage()
	store := newFakeRawStore()
	store.messages[7] = raw
	store.search = []uint32{7}
	opened := openFixture(t, store)
	store.afterAppend = func() {
		store.messages[7] = append(append([]byte(nil), raw...), []byte("changed")...)
	}

	res, err := Replace(context.Background(), store, opened, "Titel", "Text")
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("error = %v, want ErrConflict", err)
	}
	if res.NewUID != 8 || res.NewStillPresent {
		t.Errorf("result = %+v", res)
	}
	checkCalls(t, store.calls, []string{
		"status",
		"fetch:7",
		"search:X-Universally-Unique-Identifier:11111111-2222-4333-8444-555555555555",
		"append",
		"status",
		"fetch:7",
		"expunge:8",
	})
	if _, ok := store.messages[8]; ok {
		t.Error("new UID 8 was not withdrawn")
	}
	if _, ok := store.messages[7]; !ok {
		t.Error("changed old message disappeared")
	}
}

func TestReplaceExpungeFailureKeepsNewAndNamesOldUID(t *testing.T) {
	raw := fixtureMessage()
	store := newFakeRawStore()
	store.messages[7] = raw
	store.search = []uint32{7}
	store.expungeErr = errors.New("expunge refused")
	opened := openFixture(t, store)

	res, err := Replace(context.Background(), store, opened, "Titel", "Text")
	if !errors.Is(err, ErrOldStillPresent) {
		t.Fatalf("error = %v, want ErrOldStillPresent", err)
	}
	if !strings.Contains(err.Error(), "old UID 7 is still present") {
		t.Errorf("error does not name old UID: %v", err)
	}
	if res.NewUID != 8 || res.OldUID != 7 || !res.OldStillPresent || res.NewStillPresent {
		t.Errorf("result = %+v", res)
	}
	if _, ok := store.messages[7]; !ok {
		t.Error("old UID 7 disappeared despite expunge failure")
	}
	if _, ok := store.messages[8]; !ok {
		t.Error("new UID 8 was not kept")
	}
	want := []string{"expunge:7"}
	if got := store.calls[len(store.calls)-1:]; strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("last call = %v", got)
	}
}

func TestDeleteExpungesOnlyOpenedUID(t *testing.T) {
	raw := fixtureMessage()
	store := newFakeRawStore()
	store.messages[7] = raw
	store.messages[9] = []byte("other message")
	store.search = []uint32{7}
	opened := openFixture(t, store)

	if err := Delete(context.Background(), store, opened); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	checkCalls(t, store.calls, []string{
		"status",
		"fetch:7",
		"search:X-Universally-Unique-Identifier:11111111-2222-4333-8444-555555555555",
		"expunge:7",
	})
	if _, ok := store.messages[7]; ok {
		t.Error("UID 7 was not deleted")
	}
	if string(store.messages[9]) != "other message" {
		t.Error("another message was deleted")
	}
}

func TestDeleteRefusesConflictAndDuplicate(t *testing.T) {
	for _, c := range []struct {
		name   string
		mutate func(*fakeRawStore)
		want   []string
	}{
		{
			name: "duplicate UUID",
			mutate: func(s *fakeRawStore) {
				s.search = []uint32{7, 9}
			},
			want: []string{
				"status",
				"fetch:7",
				"search:X-Universally-Unique-Identifier:11111111-2222-4333-8444-555555555555",
			},
		},
		{
			name: "UIDVALIDITY changed",
			mutate: func(s *fakeRawStore) {
				s.status.UIDValidity = 1769361361
			},
			want: []string{"status"},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			store := newFakeRawStore()
			store.messages[7] = fixtureMessage()
			store.search = []uint32{7}
			opened := openFixture(t, store)
			c.mutate(store)
			store.calls = nil
			if err := Delete(context.Background(), store, opened); !errors.Is(err, ErrConflict) {
				t.Fatalf("error = %v, want ErrConflict", err)
			}
			checkCalls(t, store.calls, c.want)
			if _, ok := store.messages[7]; !ok {
				t.Error("conflicting delete removed the message")
			}
		})
	}
}

func TestCreateAppendsFreshNote(t *testing.T) {
	store := newFakeRawStore()
	res, err := Create(context.Background(), store, "work", "Notes",
		"Neue Notiz", "Example Author <author@example.org>",
		`<!DOCTYPE html><html><head><meta charset="utf-8"></head><body><p>Text</p></body></html>`)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if res.UID != 8 || res.UIDValidity != 1769361360 || res.Note == nil || res.Note.UUID == "" {
		t.Errorf("result = %+v", res)
	}
	checkCalls(t, store.calls, []string{"append"})
	if len(store.appended) != 1 {
		t.Fatalf("appended = %d, want 1", len(store.appended))
	}
	parsed, err := Parse(store.appended[0])
	if err != nil {
		t.Fatalf("Parse appended: %v", err)
	}
	if parsed.Title != "Neue Notiz" || parsed.UUID != res.Note.UUID || !strings.Contains(parsed.HTML, "Text") {
		t.Errorf("appended note = %+v", parsed)
	}
}

func TestCreateRejectsEmptyTitleWithoutAppend(t *testing.T) {
	store := newFakeRawStore()
	if _, err := Create(context.Background(), store, "work", "Notes", " ", "author@example.org", `<html><body>x</body></html>`); err == nil {
		t.Fatal("Create accepted an empty title")
	}
	if len(store.calls) != 0 {
		t.Errorf("calls = %v, want none", store.calls)
	}
}
