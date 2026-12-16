package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/gurucoyote/suntoad/fetch"
	"github.com/gurucoyote/suntoad/internal/browser"
	"github.com/gurucoyote/suntoad/internal/editor"
	"github.com/gurucoyote/suntoad/internal/mail"
	"github.com/gurucoyote/suntoad/internal/mailnotes"
	"github.com/gurucoyote/suntoad/internal/viewer"
)

type fakeNoteSource struct {
	mail.Source
	accounts []mail.Account
	boxes    map[string][]mail.Envelope
	messages map[uint32][]byte
	// order is the envelope order returned for work/Notes.
	order       []uint32
	nextUID     uint32
	validity    uint32
	listErr     error
	appendErr   error
	expungeErr  error
	appended    [][]byte
	expunged    []uint32
	appendedUID []uint32
}

func newFakeNoteSource() *fakeNoteSource {
	return &fakeNoteSource{
		accounts: []mail.Account{
			{Name: "work", Default: true, Backends: []string{"imap"}},
			{Name: "gmail", Backends: []string{"imap"}},
		},
		boxes:    map[string][]mail.Envelope{},
		messages: map[uint32][]byte{},
		nextUID:  9,
		validity: 1769361360,
	}
}

func (f *fakeNoteSource) Accounts(context.Context) ([]mail.Account, error) {
	return append([]mail.Account(nil), f.accounts...), nil
}

func (f *fakeNoteSource) Check(_ context.Context, account string) (mail.AccountStatus, error) {
	return mail.AccountStatus{Account: account, Backends: []mail.BackendCheck{{Backend: "imap", OK: true}}}, nil
}

func (f *fakeNoteSource) Envelopes(_ context.Context, account string, opts mail.ListOptions) (mail.Page, error) {
	if f.listErr != nil {
		return mail.Page{}, f.listErr
	}
	if opts.Mailbox != "Notes" {
		return mail.Page{}, &mail.Error{Code: "mailbox-not-found", Message: "mailbox does not exist"}
	}
	key := account + "/" + opts.Mailbox
	envs := f.boxes[key]
	if len(f.boxes) == 0 {
		// Tests that only fill messages still get an envelope list in order.
		for _, uid := range f.order {
			envs = append(envs, mail.Envelope{ID: fmt.Sprint(uid)})
		}
	}
	return mail.Page{Envelopes: envs}, nil
}

func (f *fakeNoteSource) Sender(context.Context, string) (mail.Address, error) {
	return mail.Address{Name: "Martin", Email: "martin@example.org"}, nil
}

func (f *fakeNoteSource) MailboxStatus(context.Context, string, string) (mail.MailboxStatus, error) {
	return mail.MailboxStatus{UIDValidity: f.validity, Messages: len(f.messages)}, nil
}

func (f *fakeNoteSource) RawMessage(_ context.Context, _, _ string, uid uint32) (mail.RawMessage, error) {
	raw, ok := f.messages[uid]
	if !ok {
		return mail.RawMessage{}, &mail.Error{Code: "message-not-found", Message: fmt.Sprintf("UID %d not found", uid)}
	}
	return mail.RawMessage{UID: uid, UIDValidity: f.validity, Raw: append([]byte(nil), raw...)}, nil
}

func (f *fakeNoteSource) AppendRaw(_ context.Context, _, _ string, raw []byte) (mail.AppendResult, error) {
	if f.appendErr != nil {
		return mail.AppendResult{}, f.appendErr
	}
	uid := f.nextUID
	f.nextUID++
	f.messages[uid] = append([]byte(nil), raw...)
	f.appended = append(f.appended, append([]byte(nil), raw...))
	f.appendedUID = append(f.appendedUID, uid)
	return mail.AppendResult{UID: uid, UIDValidity: f.validity, Exists: len(f.messages)}, nil
}

func (f *fakeNoteSource) ExpungeUID(_ context.Context, _, _ string, uid uint32) error {
	if f.expungeErr != nil {
		return f.expungeErr
	}
	f.expunged = append(f.expunged, uid)
	delete(f.messages, uid)
	return nil
}

func (f *fakeNoteSource) SearchHeader(context.Context, string, string, string, string) ([]uint32, error) {
	return nil, nil
}

func (f *fakeNoteSource) Capabilities(context.Context, string) (mail.Capabilities, error) {
	return mail.Capabilities{UIDPLUS: true, AppendUID: true}, nil
}

func noteRaw(t *testing.T, title, body string) []byte {
	t.Helper()
	full := `<!DOCTYPE html><html><head><meta charset="utf-8"></head><body>` + body + `</body></html>`
	n, err := mailnotes.New(title, "Example Author <author@example.org>", full)
	if err != nil {
		t.Fatalf("mailnotes.New: %v", err)
	}
	raw, err := n.Build()
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	return raw
}

func noteTestApp(t *testing.T, src noteSource) *app {
	t.Helper()
	a := newTestApp(t, textLines(1))
	a.bufs = []*buffer{{page: a.page, name: "start"}}
	a.cur = 0
	a.page = a.bufs[0].page
	old := newNoteSourceFunc
	newNoteSourceFunc = func() noteSource { return src }
	t.Cleanup(func() { newNoteSourceFunc = old })
	return a
}

func addNote(t *testing.T, src *fakeNoteSource, uid uint32, title, body string) {
	t.Helper()
	src.messages[uid] = noteRaw(t, title, body)
	src.order = append(src.order, uid)
	src.boxes["work/Notes"] = append(src.boxes["work/Notes"], mail.Envelope{
		ID:      fmt.Sprint(uid),
		Subject: title,
		Date:    time.Date(2026, 12, 16, 10, 0, 0, 0, time.Local),
	})
}

func setComposeText(a *app, text string) {
	lines := strings.Split(text, "\n")
	rows := make([][]rune, len(lines))
	for i, line := range lines {
		rows[i] = []rune(line)
	}
	if a.edit != nil {
		a.edit.ed = editor.New(rows)
		a.edit.dirty = true
		return
	}
	b := a.bufs[a.cur]
	if b.page.Src == nil {
		b.page.Src = &browser.Source{}
	}
	b.page.Src.Lines = lines
	ends := make([]string, len(lines))
	for i := range ends {
		ends[i] = "\n"
	}
	b.page.Src.Ends = ends
}

func composeHas(t *testing.T, a *app, want ...string) {
	t.Helper()
	b := a.bufs[a.cur]
	if b.noteCompose == nil {
		t.Fatalf("current buffer is not a note compose buffer")
	}
	text := composeText(b, a.edit)
	for _, w := range want {
		if !strings.Contains(text, w) {
			t.Errorf("compose text lacks %q:\n%s", w, text)
		}
	}
}

// TestSaveNoteFromDocument: :saveNote converts heading and table, opens the
// note buffer, :w saves at once and the status names account, mailbox, title
// and the table summary.
func TestSaveNoteFromDocument(t *testing.T) {
	src := newFakeNoteSource()
	a := noteTestApp(t, src)
	page, err := browser.LoadHTML(context.Background(), fetch.New(), "https://example.org/page.html",
		`<html><head><title>Seitentitel</title></head><body><h1>Überschrift</h1>`+
			`<table><thead><tr><th>Name</th><th>Ort</th></tr></thead>`+
			`<tbody><tr><td>Ada</td><td>Berlin</td></tr></tbody></table></body></html>`,
		"Seitentitel", 80, nil)
	if err != nil {
		t.Fatal(err)
	}
	a.bufs[0].page = page
	a.page = page
	a.view.Lines = page.Runes()
	ctx := context.Background()
	if _, err := a.command(ctx, "saveNote work Notes"); err != nil {
		t.Fatal(err)
	}
	if a.bufs[a.cur].noteCompose == nil {
		t.Fatal("no note compose buffer opened")
	}
	composeHas(t, a, "Title: Seitentitel", "Überschrift", "Name: Ada", "Ort: Berlin")
	if _, err := a.command(ctx, "w"); err != nil {
		t.Fatal(err)
	}
	if a.confirm != nil {
		t.Fatal(":w asked for confirmation")
	}
	if len(src.appended) != 1 {
		t.Fatalf("appended = %d", len(src.appended))
	}
	parsed, err := mailnotes.Parse(src.appended[0])
	if err != nil {
		t.Fatalf("Parse appended: %v", err)
	}
	if parsed.Title != "Seitentitel" {
		t.Errorf("title = %q", parsed.Title)
	}
	for _, want := range []string{"<h1>Überschrift</h1>", "Name: Ada", "Ort: Berlin"} {
		if !strings.Contains(parsed.HTML, want) {
			t.Errorf("saved HTML lacks %q:\n%s", want, parsed.HTML)
		}
	}
	if strings.Contains(strings.ToLower(parsed.HTML), "<table") {
		t.Errorf("saved HTML still has a table:\n%s", parsed.HTML)
	}
	if !strings.Contains(a.msg, "note saved: UID 9") || !strings.Contains(a.msg, "work/Notes") || !strings.Contains(a.msg, "Seitentitel") {
		t.Errorf("status = %q", a.msg)
	}
	if !strings.Contains(a.msg, "table(s) flattened") {
		t.Errorf("table summary missing in status: %q", a.msg)
	}
	if a.bufs[a.cur].noteCompose != nil {
		t.Fatal("compose buffer still open after saving")
	}
}

// TestNotesListReadAndEdit: :notes opens the list, Enter reads, :note-edit
// opens Title/Markdown, :w replaces with the same UUID and a new UID, the
// opened note stays current and q/:back walk back to the list.
func TestNotesListReadAndEdit(t *testing.T) {
	src := newFakeNoteSource()
	addNote(t, src, 7, "Einkauf", "<p>Milch und Brot</p>")
	addNote(t, src, 8, "Termin", "<p>Morgen um acht</p>")
	a := noteTestApp(t, src)
	ctx := context.Background()
	if _, err := a.command(ctx, "notes work Notes"); err != nil {
		t.Fatal(err)
	}
	nv := a.noteHere()
	if nv == nil || nv.level != noteList || len(nv.notes) != 2 {
		t.Fatalf("notes view = %+v", nv)
	}
	// Cursor starts on the first row.
	if err := a.follow(ctx); err != nil {
		t.Fatal(err)
	}
	if nv.level != noteMessage || nv.opened == nil || nv.opened.UID != 7 {
		t.Fatalf("open note = %+v", nv.opened)
	}
	body := pageVisibleText(a.page)
	for _, want := range []string{"Einkauf", "Date:", "Milch und Brot"} {
		if !strings.Contains(body, want) {
			t.Errorf("note view lacks %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "To:") || strings.Contains(body, "Attachments:") {
		t.Errorf("note view shows mail fields:\n%s", body)
	}
	if !strings.Contains(a.msg, "note") {
		t.Errorf("status = %q", a.msg)
	}
	if _, err := a.command(ctx, "note-edit"); err != nil {
		t.Fatal(err)
	}
	if a.bufs[a.cur].noteCompose == nil {
		t.Fatal(":note-edit opened no compose buffer")
	}
	composeHas(t, a, "Title: Einkauf", "Milch und Brot")
	oldUUID := nv.opened.Note.UUID
	setComposeText(a, "Title: Einkauf neu\n\nMilch, Brot und Käse")
	if _, err := a.command(ctx, "w"); err != nil {
		t.Fatal(err)
	}
	if a.confirm != nil {
		t.Fatal(":w asked for confirmation")
	}
	if !strings.Contains(a.msg, "note replaced") || !strings.Contains(a.msg, "work/Notes") {
		t.Fatalf("replace status = %q", a.msg)
	}
	if len(src.appended) != 1 || len(src.expunged) != 1 || src.expunged[0] != 7 {
		t.Fatalf("append %d expunge %v", len(src.appended), src.expunged)
	}
	parsed, err := mailnotes.Parse(src.appended[0])
	if err != nil {
		t.Fatal(err)
	}
	if parsed.UUID != oldUUID || parsed.Title != "Einkauf neu" || !strings.Contains(parsed.HTML, "Käse") {
		t.Errorf("replaced note = UUID %q title %q html %q", parsed.UUID, parsed.Title, parsed.HTML)
	}
	if nv.level != noteMessage || nv.opened == nil || nv.opened.UID != 9 {
		t.Fatalf("after replace the note view is %+v opened %+v", nv.level, nv.opened)
	}
	if _, err := a.command(ctx, "back"); err != nil {
		t.Fatal(err)
	}
	if nv.level != noteList || len(nv.notes) != 2 {
		t.Fatalf("after back: level %v notes %d", nv.level, len(nv.notes))
	}
	foundNew := false
	for _, r := range nv.notes {
		if r.uid == 9 && r.title == "Einkauf neu" {
			foundNew = true
		}
	}
	if !foundNew {
		t.Fatalf("list row did not carry the new UID: %+v", nv.notes)
	}
}

// TestNoteConflictKeepsBuffer: a conflict before append leaves the editor
// buffer open, writes nothing and shows the error.
func TestNoteConflictKeepsBuffer(t *testing.T) {
	src := newFakeNoteSource()
	addNote(t, src, 7, "Einkauf", "<p>alt</p>")
	a := noteTestApp(t, src)
	ctx := context.Background()
	if _, err := a.command(ctx, "notes work Notes"); err != nil {
		t.Fatal(err)
	}
	if err := a.follow(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := a.command(ctx, "note-edit"); err != nil {
		t.Fatal(err)
	}
	composeBuf := a.bufs[a.cur]
	setComposeText(a, "Title: Neu\n\nneu")
	// The server version changes between open and write.
	src.messages[7] = noteRaw(t, "Einkauf", "<p>inzwischen geändert</p>")
	if _, err := a.command(ctx, "w"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(a.msg, "conflict") {
		t.Fatalf("status = %q", a.msg)
	}
	if len(src.appended) != 0 || len(src.expunged) != 0 {
		t.Fatalf("conflict wrote: appended %d expunged %v", len(src.appended), src.expunged)
	}
	if a.bufs[a.cur] != composeBuf || composeBuf.noteCompose == nil {
		t.Fatal("compose buffer does not stay open on conflict")
	}
}

// TestNoteReadOnlyOpensNoEditor: a note that is not editable shows the reason
// and opens no editor buffer.
func TestNoteReadOnlyOpensNoEditor(t *testing.T) {
	src := newFakeNoteSource()
	src.messages[7] = noteRaw(t, "Tabelle", `<table><tr><td>a</td><td>b</td></tr></table>`)
	src.order = append(src.order, 7)
	src.boxes["work/Notes"] = append(src.boxes["work/Notes"], mail.Envelope{ID: "7", Subject: "Tabelle"})
	a := noteTestApp(t, src)
	ctx := context.Background()
	if _, err := a.command(ctx, "notes work Notes"); err != nil {
		t.Fatal(err)
	}
	if err := a.follow(ctx); err != nil {
		t.Fatal(err)
	}
	before := len(a.bufs)
	if _, err := a.command(ctx, "note-edit"); err != nil {
		t.Fatal(err)
	}
	if len(a.bufs) != before || a.bufs[a.cur].noteCompose != nil {
		t.Fatal("read-only note opened an editor")
	}
	if !strings.Contains(a.msg, "read-only") || !strings.Contains(a.msg, "table") {
		t.Fatalf("status = %q", a.msg)
	}
}

// TestNoteDeleteOnlySelectedUID: dd asks once and deletes only the selected
// note by its UID; the other row stays.
func TestNoteDeleteOnlySelectedUID(t *testing.T) {
	src := newFakeNoteSource()
	addNote(t, src, 7, "Eins", "<p>eins</p>")
	addNote(t, src, 8, "Zwei", "<p>zwei</p>")
	a := noteTestApp(t, src)
	ctx := context.Background()
	if _, err := a.command(ctx, "notes work Notes"); err != nil {
		t.Fatal(err)
	}
	nv := a.noteHere()
	// Move to the row with UID 7 explicitly.
	if !a.selectNoteUID(nv, 7) {
		t.Fatal("UID 7 row not found")
	}
	press(a, 'd')
	if len(src.expunged) != 0 || !strings.Contains(a.msg, "press d again") {
		t.Fatalf("first d: expunged %v status %q", src.expunged, a.msg)
	}
	press(a, 'd')
	if len(src.expunged) != 1 || src.expunged[0] != 7 {
		t.Fatalf("expunged = %v, want [7]", src.expunged)
	}
	if _, ok := src.messages[8]; !ok {
		t.Fatal("other note was deleted")
	}
	if len(nv.notes) != 1 || nv.notes[0].uid != 8 {
		t.Fatalf("remaining notes = %+v", nv.notes)
	}
}

// TestNoteNewCommand: :new in the list opens an empty Title buffer, :w saves a
// new note and the list carries the new UID at the cursor row.
func TestNoteNewCommand(t *testing.T) {
	src := newFakeNoteSource()
	addNote(t, src, 7, "Eins", "<p>eins</p>")
	a := noteTestApp(t, src)
	ctx := context.Background()
	if _, err := a.command(ctx, "notes work Notes"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.command(ctx, "new"); err != nil {
		t.Fatal(err)
	}
	if a.bufs[a.cur].noteCompose == nil {
		t.Fatal(":new opened no note buffer")
	}
	composeHas(t, a, "Title: ")
	if got := composeText(a.bufs[a.cur], a.edit); !strings.Contains(got, "Title: \n\n") {
		t.Fatalf("new note template lacks blank line: %q", got)
	}
	setComposeText(a, "Title: Frisch\n\nNeuer Inhalt")
	if _, err := a.command(ctx, "w"); err != nil {
		t.Fatal(err)
	}
	if len(src.appended) != 1 {
		t.Fatalf("appended = %d", len(src.appended))
	}
	parsed, err := mailnotes.Parse(src.appended[0])
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Title != "Frisch" || !strings.Contains(parsed.HTML, "Neuer Inhalt") {
		t.Errorf("new note = %q %q", parsed.Title, parsed.HTML)
	}
	nv := a.noteHere()
	if nv == nil || nv.level != noteList {
		t.Fatalf("after save view = %+v", nv)
	}
	if r, ok := nv.rows[a.view.CursorRow]; !ok || r.uid != 9 {
		t.Fatalf("cursor row does not carry new UID: %+v ok=%v", r, ok)
	}
}

// TestNoteEditAliasAndLockedMailCommands: :edit reloads, :reply/:forward/:move
// refuse in notes, and a missing mailbox leaves the status with the error.
func TestNoteEditAliasAndLockedMailCommands(t *testing.T) {
	src := newFakeNoteSource()
	addNote(t, src, 7, "Eins", "<p>eins</p>")
	a := noteTestApp(t, src)
	ctx := context.Background()
	if _, err := a.command(ctx, "notes work Notes"); err != nil {
		t.Fatal(err)
	}
	if err := a.follow(ctx); err != nil {
		t.Fatal(err)
	}
	// :edit is still the reload alias, not an editor opener.
	before := len(a.bufs)
	if _, err := a.command(ctx, "edit"); err != nil {
		t.Fatal(err)
	}
	if len(a.bufs) != before || a.bufs[a.cur].noteCompose != nil {
		t.Fatal(":edit opened an editor in a note")
	}
	for _, cmd := range []string{"reply", "forward", "move Notes"} {
		if _, err := a.command(ctx, cmd); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(a.msg, "not available for notes") {
			t.Errorf("%s status = %q", cmd, a.msg)
		}
	}
	// A missing mailbox is named, not created.
	src2 := newFakeNoteSource()
	src2.accounts = []mail.Account{
		{Name: "work", Default: true, Backends: []string{"imap"}},
		{Name: "gmail", Backends: []string{"imap"}},
	}
	a2 := noteTestApp(t, src2)
	if _, err := a2.command(ctx, "notes work Fehlt"); err == nil {
		t.Fatal("missing mailbox returned no error")
	}
	if !strings.Contains(a2.msg, "mailbox") {
		t.Fatalf("missing mailbox status = %q", a2.msg)
	}
	if _, ok := src2.boxes["work/Fehlt"]; ok {
		t.Fatal("missing mailbox was created")
	}
	// A save error from the store leaves the note buffer open.
	src3 := newFakeNoteSource()
	addNote(t, src3, 7, "Eins", "<p>eins</p>")
	a3 := noteTestApp(t, src3)
	if _, err := a3.command(ctx, "notes work Notes"); err != nil {
		t.Fatal(err)
	}
	if _, err := a3.command(ctx, "new"); err != nil {
		t.Fatal(err)
	}
	setComposeText(a3, "Title: Fehler\n\nText")
	src3.appendErr = errors.New("append refused")
	if _, err := a3.command(ctx, "w"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(a3.msg, "append refused") || a3.bufs[a3.cur].noteCompose == nil {
		t.Fatalf("append error status %q, compose open %v", a3.msg, a3.bufs[a3.cur].noteCompose != nil)
	}
}

// TestNoteAccountChooser: without a current account and without a default
// account both :notes and :saveNote show the account list; Enter continues,
// and :saveNote keeps the document buffer behind the chooser.
func TestNoteAccountChooser(t *testing.T) {
	src := newFakeNoteSource()
	src.accounts = []mail.Account{
		{Name: "work", Default: true, Backends: []string{"imap"}},
		{Name: "gmail", Backends: []string{"imap"}},
	}
	addNote(t, src, 7, "Eins", "<p>eins</p>")
	a := noteTestApp(t, src)
	ctx := context.Background()
	if _, err := a.command(ctx, "notes"); err != nil {
		t.Fatal(err)
	}
	nv := a.noteHere()
	if nv == nil || nv.level != noteAccounts {
		t.Fatalf("notes chooser = %+v", nv)
	}
	if err := a.follow(ctx); err != nil {
		t.Fatal(err)
	}
	if nv.level != noteList || nv.account != "work" || nv.mailbox != "Notes" {
		t.Fatalf("after choosing account: %+v", nv)
	}

	// :saveNote without an account opens a chooser buffer and returns to the
	// document before opening the note buffer.
	src2 := newFakeNoteSource()
	src2.accounts = []mail.Account{
		{Name: "work", Backends: []string{"imap"}},
		{Name: "gmail", Backends: []string{"imap"}},
	}
	a2 := noteTestApp(t, src2)
	docPage, err := browser.LoadHTML(ctx, fetch.New(), "https://example.org/doc.html",
		`<html><head><title>Doku</title></head><body><h1>Überschrift</h1><p>Text</p></body></html>`,
		"Doku", 80, nil)
	if err != nil {
		t.Fatal(err)
	}
	a2.bufs[0].page = docPage
	a2.page = docPage
	a2.view.Lines = docPage.Runes()
	if _, err := a2.command(ctx, "saveNote"); err != nil {
		t.Fatal(err)
	}
	if len(a2.bufs) != 2 || a2.noteHere() == nil || a2.noteHere().level != noteAccounts {
		t.Fatalf("saveNote chooser buffers=%d note=%+v", len(a2.bufs), a2.noteHere())
	}
	if err := a2.follow(ctx); err != nil {
		t.Fatal(err)
	}
	if a2.bufs[a2.cur].noteCompose == nil {
		t.Fatal("saveNote chooser did not open the note buffer")
	}
	if a2.bufs[0].page != docPage {
		t.Fatal("document buffer was lost behind the chooser")
	}
	composeHas(t, a2, "Title: Doku", "Überschrift", "Text")
}

// TestSaveNoteFromSelection: V selects lines and :saveNote turns only those
// lines into paragraphs; the title comes from the page and the selection ends.
func TestSaveNoteFromSelection(t *testing.T) {
	src := newFakeNoteSource()
	a := noteTestApp(t, src)
	lines := []browser.Line{
		{Text: "eins", Field: -1},
		{Text: "zwei", Field: -1},
		{Text: "drei", Field: -1},
		{Text: "vier", Field: -1},
	}
	page := &browser.Page{Lines: lines, Title: "Liste"}
	a.page = page
	a.bufs[0].page = page
	a.view.Lines = page.Runes()
	a.view.CursorRow = 1
	press(a, 'V')
	a.view.CursorRow = 3
	ctx := context.Background()
	if _, err := a.command(ctx, "saveNote work Notes"); err != nil {
		t.Fatal(err)
	}
	if a.view.SelectMode != viewer.SelNone {
		t.Fatal("selection stayed active after :saveNote")
	}
	composeHas(t, a, "Title: Liste", "zwei", "drei", "vier")
	if got := composeText(a.bufs[a.cur], a.edit); strings.Contains(got, "eins") {
		t.Fatalf("unselected line leaked into note:\n%s", got)
	}
	if _, err := a.command(ctx, "w"); err != nil {
		t.Fatal(err)
	}
	if len(src.appended) != 1 {
		t.Fatalf("appended = %d", len(src.appended))
	}
	parsed, err := mailnotes.Parse(src.appended[0])
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Title != "Liste" {
		t.Errorf("title = %q", parsed.Title)
	}
	for _, want := range []string{"<p>zwei</p>", "<p>drei</p>", "<p>vier</p>"} {
		if !strings.Contains(parsed.HTML, want) {
			t.Errorf("saved HTML lacks %q:\n%s", want, parsed.HTML)
		}
	}
	if strings.Contains(parsed.HTML, "eins") {
		t.Errorf("saved HTML contains unselected text:\n%s", parsed.HTML)
	}
}

// TestSaveNoteFromMailMessage: an opened mail message has its subject, header
// block and HTML body available to :saveNote; an email from the gmail mailbox
// still saves into the default notes account instead of gmail.
func TestSaveNoteFromMailMessage(t *testing.T) {
	a, mailSrc := readApp(t)
	mailSrc.pages["gmail/INBOX"] = mail.Page{Envelopes: []mail.Envelope{
		{ID: "201", Subject: "Hello", From: []mail.Address{{Name: "Alice", Email: "alice@example.org"}}},
	}}
	msg := sampleMessage()
	msg.Envelope = mail.Envelope{ID: "201", Subject: "Hello"}
	msg.HTML = "<h1>Wichtig</h1><p>HTML Text</p>"
	msg.Text = ""
	mailSrc.messages["201"] = msg
	ctx := context.Background()
	if err := a.mailCommand(ctx, "gmail INBOX"); err != nil {
		t.Fatal(err)
	}
	a.view.CursorRow = 1
	if err := a.follow(ctx); err != nil {
		t.Fatal(err)
	}
	mv := a.mailHere()
	if mv == nil || mv.level != mailMessage || mv.account != "gmail" {
		t.Fatalf("not on a gmail mail message: %+v", mv)
	}
	noteSrc := newFakeNoteSource()
	old := newNoteSourceFunc
	newNoteSourceFunc = func() noteSource { return noteSrc }
	t.Cleanup(func() { newNoteSourceFunc = old })

	if _, err := a.command(ctx, "saveNote"); err != nil {
		t.Fatal(err)
	}
	nv := a.noteHere()
	if nv == nil || nv.level != noteAccounts {
		t.Fatalf("no account chooser for a mail from gmail: %+v", nv)
	}
	if err := a.follow(ctx); err != nil {
		t.Fatal(err)
	}
	nc := a.bufs[a.cur].noteCompose
	if nc == nil || nc.account != "work" {
		t.Fatalf("note compose account = %+v, want chosen account work", nc)
	}
	composeHas(t, a, "Title: Hello", "From: Alice", "Wichtig", "HTML Text")
	if _, err := a.command(ctx, "w"); err != nil {
		t.Fatal(err)
	}
	if a.confirm != nil {
		t.Fatal(":w asked for confirmation")
	}
	if len(noteSrc.appended) != 1 {
		t.Fatalf("appended = %d", len(noteSrc.appended))
	}
	parsed, err := mailnotes.Parse(noteSrc.appended[0])
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Title != "Hello" {
		t.Errorf("title = %q", parsed.Title)
	}
	for _, want := range []string{"<h1>Wichtig</h1>", "HTML Text", "From: Alice"} {
		if !strings.Contains(parsed.HTML, want) {
			t.Errorf("saved HTML lacks %q:\n%s", want, parsed.HTML)
		}
	}
}

// TestNoteComposeArrowKeys: after :saveNote the note buffer opens in insert
// mode with the cursor at the end of Title, and arrow keys move it; the former
// "Quelle: ." source title is gone.
func TestNoteComposeArrowKeys(t *testing.T) {
	src := newFakeNoteSource()
	a := noteTestApp(t, src)
	lines := []browser.Line{{Text: "eins", Field: -1}, {Text: "zwei", Field: -1}}
	page := &browser.Page{Lines: lines, Title: "Liste"}
	a.page = page
	a.bufs[0].page = page
	a.view.Lines = page.Runes()
	a.view.CursorRow = 0
	press(a, 'V')
	if _, err := a.command(context.Background(), "saveNote work Notes"); err != nil {
		t.Fatal(err)
	}
	if a.edit == nil || !a.edit.insert {
		t.Fatal("note compose did not open in insert mode")
	}
	row, col := a.edit.ed.Cursor()
	if row != 0 || col != len([]rune("Title: Liste")) {
		t.Fatalf("cursor = %d,%d, want end of Title line", row, col)
	}
	before := col
	a.dispatch(tcell.NewEventKey(tcell.KeyLeft, 0, tcell.ModNone))
	_, col = a.edit.ed.Cursor()
	if col != before-1 {
		t.Fatalf("Left moved col to %d, want %d", col, before-1)
	}
	a.dispatch(tcell.NewEventKey(tcell.KeyRight, 0, tcell.ModNone))
	_, col = a.edit.ed.Cursor()
	if col != before {
		t.Fatalf("Right moved col to %d, want %d", col, before)
	}
	a.dispatch(tcell.NewEventKey(tcell.KeyHome, 0, tcell.ModNone))
	_, col = a.edit.ed.Cursor()
	if col != 0 {
		t.Fatalf("Home moved col to %d", col)
	}
	if a.page.Title == "Quelle: ." || strings.Contains(a.page.Title, "Quelle:") {
		t.Fatalf("source title = %q", a.page.Title)
	}
	// Esc ends insert; q then closes the unchanged note buffer.
	a.dispatch(tcell.NewEventKey(tcell.KeyEscape, 0, tcell.ModNone))
	if a.edit == nil || a.edit.insert {
		t.Fatal("Esc did not end insert mode")
	}
	a.dispatch(tcell.NewEventKey(tcell.KeyRune, 'q', tcell.ModNone))
	if a.noteComposeHere() != nil || a.edit != nil {
		t.Fatal("q did not close the note compose buffer")
	}
	if len(a.bufs) != 1 {
		t.Fatalf("buffers after q = %d", len(a.bufs))
	}
}
