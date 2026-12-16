package mailnotes

import (
	"context"
	"errors"
	"fmt"

	"github.com/gurucoyote/suntoad/internal/mail"
)

var (
	// ErrConflict means the note or mailbox no longer matches the version
	// that was opened. Nothing is overwritten; the caller must reload.
	ErrConflict = errors.New("mailnotes: conflict")
	// ErrOldStillPresent means the replacement was appended but the old UID
	// could not be removed. The new version remains.
	ErrOldStillPresent = errors.New("mailnotes: message is still present")
)

// OpenedNote is the in-memory baseline for one note: where it lives, which
// version was read, and the parsed note needed to build the next version.
type OpenedNote struct {
	Account     string
	Mailbox     string
	UID         uint32
	UIDValidity uint32
	RawSHA256   string
	Note        *Note
}

// CreateResult identifies a freshly appended note.
type CreateResult struct {
	Note        *Note
	UID         uint32
	UIDValidity uint32
}

// ReplaceResult identifies the new version and reports what remains when an
// operation did not complete cleanly.
type ReplaceResult struct {
	NewUID          uint32
	NewUIDValidity  uint32
	OldUID          uint32
	OldStillPresent bool
	NewStillPresent bool
}

// Open fetches and parses a note and records everything the write protocol
// needs later: account, mailbox, UID, UIDVALIDITY, raw digest and the note.
func Open(ctx context.Context, store mail.RawMailbox, account, mailbox string, uid uint32) (*OpenedNote, error) {
	if store == nil {
		return nil, errors.New("mailnotes: no store")
	}
	if uid == 0 {
		return nil, errors.New("mailnotes: UID must be greater than zero")
	}
	raw, err := store.RawMessage(ctx, account, mailbox, uid)
	if err != nil {
		return nil, err
	}
	note, err := Parse(raw.Raw)
	if err != nil {
		return nil, err
	}
	return &OpenedNote{
		Account:     account,
		Mailbox:     mailbox,
		UID:         uid,
		UIDValidity: raw.UIDValidity,
		RawSHA256:   Digest(raw.Raw),
		Note:        note,
	}, nil
}

// Create builds a new note, appends it with the store's \Seen flag and returns
// the new UID and UIDVALIDITY. The store never guesses a missing APPENDUID.
func Create(ctx context.Context, store mail.RawMailbox, account, mailbox, title, from, htmlBody string) (CreateResult, error) {
	if store == nil {
		return CreateResult{}, errors.New("mailnotes: no store")
	}
	note, err := New(title, from, htmlBody)
	if err != nil {
		return CreateResult{}, err
	}
	raw, err := note.Build()
	if err != nil {
		return CreateResult{}, err
	}
	res, err := store.AppendRaw(ctx, account, mailbox, raw)
	if err != nil {
		return CreateResult{}, err
	}
	return CreateResult{
		Note:        note,
		UID:         res.UID,
		UIDValidity: res.UIDValidity,
	}, nil
}

// Replace writes a new version of an opened note under the same UUID and
// created date, then removes the old UID. Before appending it checks
// UIDVALIDITY, the old raw digest, the UUID and duplicate UUIDs. After
// appending it checks the old version again; if it changed, the new UID is
// withdrawn and ErrConflict is returned. If removing the old UID fails, the
// new version stays and ErrOldStillPresent names the old UID as still there.
func Replace(ctx context.Context, store mail.RawMailbox, opened *OpenedNote, title, markdown string) (ReplaceResult, error) {
	if store == nil || opened == nil || opened.Note == nil {
		return ReplaceResult{}, errors.New("mailnotes: no opened note")
	}
	if err := opened.verifyBeforeWrite(ctx, store); err != nil {
		return ReplaceResult{}, err
	}
	newRaw, err := opened.Note.Edited(title, markdown)
	if err != nil {
		return ReplaceResult{}, err
	}
	app, err := store.AppendRaw(ctx, opened.Account, opened.Mailbox, newRaw)
	if err != nil {
		return ReplaceResult{}, err
	}
	res := ReplaceResult{
		NewUID:         app.UID,
		NewUIDValidity: app.UIDValidity,
		OldUID:         opened.UID,
	}
	if app.UIDValidity != opened.UIDValidity {
		rollbackErr := store.ExpungeUID(ctx, opened.Account, opened.Mailbox, app.UID)
		res.NewStillPresent = rollbackErr != nil
		msg := fmt.Sprintf("UIDVALIDITY changed after append: opened %d, now %d", opened.UIDValidity, app.UIDValidity)
		if rollbackErr != nil {
			msg += fmt.Sprintf("; could not remove new UID %d: %v", app.UID, rollbackErr)
		}
		return res, fmt.Errorf("%w: %s", ErrConflict, msg)
	}
	if _, err := opened.verifiedOld(ctx, store); err != nil {
		rollbackErr := store.ExpungeUID(ctx, opened.Account, opened.Mailbox, app.UID)
		res.NewStillPresent = rollbackErr != nil
		if rollbackErr != nil {
			return res, fmt.Errorf("%w; could not remove new UID %d: %v", err, app.UID, rollbackErr)
		}
		return res, err
	}
	if err := store.ExpungeUID(ctx, opened.Account, opened.Mailbox, opened.UID); err != nil {
		res.OldStillPresent = true
		return res, fmt.Errorf("%w: old UID %d is still present; new UID %d was appended: %v",
			ErrOldStillPresent, opened.UID, app.UID, err)
	}
	return res, nil
}

// Delete checks the same baseline as Replace and then removes exactly the
// opened UID. A conflict leaves the message untouched.
func Delete(ctx context.Context, store mail.RawMailbox, opened *OpenedNote) error {
	if store == nil || opened == nil || opened.Note == nil {
		return errors.New("mailnotes: no opened note")
	}
	if err := opened.verifyBeforeWrite(ctx, store); err != nil {
		return err
	}
	if err := store.ExpungeUID(ctx, opened.Account, opened.Mailbox, opened.UID); err != nil {
		return fmt.Errorf("%w: note UID %d is still present: %v", ErrOldStillPresent, opened.UID, err)
	}
	return nil
}

func (o *OpenedNote) verifyBeforeWrite(ctx context.Context, store mail.RawMailbox) error {
	if o.Note == nil {
		return errors.New("mailnotes: no opened note")
	}
	if o.Note.UUID == "" {
		return conflict("missing UUID")
	}
	if !isUUID(o.Note.UUID) {
		return conflict("invalid UUID")
	}
	if _, err := o.verifiedOld(ctx, store); err != nil {
		return err
	}
	uids, err := store.SearchHeader(ctx, o.Account, o.Mailbox, "X-Universally-Unique-Identifier", o.Note.UUID)
	if err != nil {
		return err
	}
	for _, uid := range uids {
		if uid != o.UID {
			return conflict(fmt.Sprintf("another note with the same UUID exists at UID %d", uid))
		}
	}
	return nil
}

func (o *OpenedNote) verifiedOld(ctx context.Context, store mail.RawMailbox) (*mail.RawMessage, error) {
	st, err := store.MailboxStatus(ctx, o.Account, o.Mailbox)
	if err != nil {
		return nil, err
	}
	if st.UIDValidity != o.UIDValidity {
		return nil, conflict(fmt.Sprintf("UIDVALIDITY changed: opened %d, now %d", o.UIDValidity, st.UIDValidity))
	}
	raw, err := store.RawMessage(ctx, o.Account, o.Mailbox, o.UID)
	if err != nil {
		var me *mail.Error
		if errors.As(err, &me) && me.Code == "message-not-found" {
			return nil, conflict(fmt.Sprintf("old UID %d is gone", o.UID))
		}
		return nil, err
	}
	if raw.UIDValidity != o.UIDValidity {
		return nil, conflict(fmt.Sprintf("UIDVALIDITY changed while reading: opened %d, now %d", o.UIDValidity, raw.UIDValidity))
	}
	if raw.UID != o.UID {
		return nil, conflict(fmt.Sprintf("store returned UID %d for opened UID %d", raw.UID, o.UID))
	}
	if Digest(raw.Raw) != o.RawSHA256 {
		return nil, conflict("raw message changed")
	}
	note, err := Parse(raw.Raw)
	if err != nil {
		if errors.Is(err, ErrNotNote) {
			return nil, conflict("message is no longer an Apple note")
		}
		return nil, conflict("stored note cannot be parsed: " + err.Error())
	}
	if note.UUID != o.Note.UUID {
		return nil, conflict(fmt.Sprintf("note UUID changed: opened %q, now %q", o.Note.UUID, note.UUID))
	}
	return &raw, nil
}

func conflict(reason string) error {
	return fmt.Errorf("%w: %s", ErrConflict, reason)
}
