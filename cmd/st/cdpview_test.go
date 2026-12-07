package main

import (
	"context"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/gurucoyote/suntoad/internal/render/cdp"
)

// typedField is one SetText call.
type typedField struct {
	ref  int
	text string
}

// fakeSource is a page as the reading screen sees it, without a browser.
type fakeSource struct {
	lines     []cdp.Line
	title     string
	url       string
	browser   string
	layout    int
	went      []string
	clicks    []int
	typed     []typedField
	submitted []int
	gen       int
	pages     map[string]*fakeSource
	// html is what :saveHtml and :savePdf get as the page's source.
	html string
	// choices and files record what the reader handed to a multi select or a
	// file input (suntoad-p39).
	choices [][]string
	files   [][]string
}

func (f *fakeSource) Lines() []cdp.Line { return f.lines }
func (f *fakeSource) Title() string     { return f.title }
func (f *fakeSource) URL() string       { return f.url }
func (f *fakeSource) Browser() string   { return f.browser }
func (f *fakeSource) Relayout(_ context.Context, cols int) error {
	f.layout = cols
	return nil
}

func (f *fakeSource) SetChoices(_ context.Context, _ int, texts []string) error {
	f.choices = append(f.choices, texts)
	return nil
}
func (f *fakeSource) SetFiles(_ context.Context, _ int, paths []string) error {
	f.files = append(f.files, paths)
	return nil
}

// Click records the refs the reader pressed.
func (f *fakeSource) Click(_ context.Context, ref int) error {
	f.clicks = append(f.clicks, ref)
	return nil
}

// SetText records what was typed into which field.
func (f *fakeSource) SetText(_ context.Context, ref int, text string) error {
	f.typed = append(f.typed, typedField{ref: ref, text: text})
	return nil
}

// SubmitField records which field's form was sent.
func (f *fakeSource) SubmitField(_ context.Context, ref int) error {
	f.submitted = append(f.submitted, ref)
	return nil
}

// RefGen is the read the fake's lines belong to.
func (f *fakeSource) HTML(ctx context.Context) (string, error) {
	if f.html == "" {
		return "<html><body><p>fake</p></body></html>", nil
	}
	return f.html, nil
}

func (f *fakeSource) RefGen() int { return f.gen }

// Navigate records where the reader went and returns to that page's lines.
func (f *fakeSource) Navigate(_ context.Context, url string) error {
	f.went = append(f.went, url)
	if page, ok := f.pages[url]; ok {
		f.url = url
		f.lines = page.lines
		f.title = page.title
	}
	return nil
}

// TestAddPrefix: a heading says its level, a list item says "Punkt", plain text
// stays plain. This is what a screenreader user hears structure from.
func TestAddPrefix(t *testing.T) {
	if got := addPrefix(cdp.Line{Text: "Kapitel", Level: 2}); got != "Überschrift 2: Kapitel" {
		t.Fatalf("heading gave %q", got)
	}
	if got := addPrefix(cdp.Line{Text: "Punkt", List: true}); got != "* Punkt" {
		t.Fatalf("list item gave %q", got)
	}
	if got := addPrefix(cdp.Line{Text: "Absatz"}); got != "Absatz" {
		t.Fatalf("plain line gave %q", got)
	}
}

// TestCDPReaderScrollsAndQuits: the reading screen moves the cursor and ends on
// q. The screen is simulated, so no terminal is needed.
func TestCDPReaderScrollsAndQuits(t *testing.T) {
	lines := make([]cdp.Line, 50)
	for i := range lines {
		lines[i] = cdp.Line{Text: "Zeile"}
	}
	src := &fakeSource{lines: lines, title: "Titel", url: "https://example.test/", browser: "Fake/1.0"}
	scr := tcell.NewSimulationScreen("UTF-8")
	if err := scr.Init(); err != nil {
		t.Fatal(err)
	}
	scr.SetSize(80, 24)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := newCDPReader(ctx, scr, src, 80)
	r.fill()
	if len(r.view.Lines) != 50 {
		t.Fatalf("the reader took %d lines", len(r.view.Lines))
	}
	done := make(chan error, 1)
	go func() { done <- r.loop() }()
	// Three lines down, then quit.
	for i := 0; i < 3; i++ {
		r.events <- tcell.NewEventKey(tcell.KeyRune, 'j', tcell.ModNone)
	}
	r.events <- tcell.NewEventKey(tcell.KeyRune, 'q', tcell.ModNone)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the reader did not end on q")
	}
	if r.view.CursorRow != 3 {
		t.Fatalf("after three j the cursor is on %d", r.view.CursorRow)
	}
	if r.view.Status == "" {
		t.Fatal("no status line was drawn")
	}
}

// TestCDPReaderSearch: / opens the line, a term jumps to it, a miss says so.
func TestCDPReaderSearch(t *testing.T) {
	src := &fakeSource{lines: []cdp.Line{
		{Text: "eins"}, {Text: "zwei"}, {Text: "drei mit Nadel"}, {Text: "vier"},
	}, url: "https://example.test/", browser: "Fake/1.0"}
	scr := tcell.NewSimulationScreen("UTF-8")
	if err := scr.Init(); err != nil {
		t.Fatal(err)
	}
	scr.SetSize(80, 24)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := newCDPReader(ctx, scr, src, 80)
	r.fill()
	if quit := r.key(tcell.NewEventKey(tcell.KeyRune, '/', tcell.ModNone)); quit {
		t.Fatal("/ ended the reader")
	}
	if !r.ps.Active {
		t.Fatal("/ did not open the search line")
	}
	r.search("Nadel")
	if r.view.CursorRow != 2 {
		t.Fatalf("the search left the cursor on %d, want 2", r.view.CursorRow)
	}
	r.view.MoveTop()
	r.search("nichtda")
	if r.msg == "" {
		t.Fatal("a missed search said nothing")
	}
}

// TestCDPReaderFollowsAndGoesBack: Enter follows the link under the cursor, u
// returns to where it came from.
func TestCDPReaderFollowsAndGoesBack(t *testing.T) {
	start := &fakeSource{
		lines: []cdp.Line{{
			Text:  "Erst hier, dann dort.",
			Links: []cdp.LinkSpan{{Start: 0, End: 4, Href: "https://a.test/"}},
		}},
		title: "Start", url: "https://start.test/", browser: "Fake/1.0",
	}
	ziel := &fakeSource{
		lines: []cdp.Line{{Text: "Zielseite mit Text"}},
		title: "Ziel", url: "https://a.test/", browser: "Fake/1.0",
	}
	home := &fakeSource{lines: []cdp.Line{{Text: "Startseite"}}, title: "Start", url: "https://start.test/"}
	start.pages = map[string]*fakeSource{"https://a.test/": ziel, "https://start.test/": home}
	ziel.pages = map[string]*fakeSource{"https://start.test/": home}

	scr := tcell.NewSimulationScreen("UTF-8")
	if err := scr.Init(); err != nil {
		t.Fatal(err)
	}
	scr.SetSize(80, 24)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := newCDPReader(ctx, scr, start, 80)
	r.fill()
	if sp := r.linkHere(); sp == nil || sp.Href != "https://a.test/" {
		t.Fatalf("the link under the cursor is %+v", sp)
	}
	r.follow()
	if len(start.went) != 1 || start.went[0] != "https://a.test/" {
		t.Fatalf("the reader went %v", start.went)
	}
	if r.view.Lines[0] == nil || string(r.view.Lines[0]) != "Zielseite mit Text" {
		t.Fatalf("the new page is %q", string(r.view.Lines[0]))
	}
	r.goBack()
	want := []string{"https://a.test/", "https://start.test/"}
	if len(start.went) != 2 || start.went[0] != want[0] || start.went[1] != want[1] {
		t.Fatalf("the reader went %v, want %v", start.went, want)
	}
	if r.msg != "Start" {
		t.Fatalf("the message is %q", r.msg)
	}
}

// TestCDPReaderFollowWithoutLink says so instead of navigating nowhere.
func TestCDPReaderFollowWithoutLink(t *testing.T) {
	src := &fakeSource{lines: []cdp.Line{{Text: "nur Text"}}, url: "https://x.test/"}
	scr := tcell.NewSimulationScreen("UTF-8")
	if err := scr.Init(); err != nil {
		t.Fatal(err)
	}
	scr.SetSize(80, 24)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := newCDPReader(ctx, scr, src, 80)
	r.fill()
	r.follow()
	if r.msg != "no link here" {
		t.Fatalf("the message is %q", r.msg)
	}
	if len(src.went) != 0 {
		t.Fatalf("it navigated to %v", src.went)
	}
}

// TestCDPReaderLinkColumns: the prefix a row gets ("* ", "Überschrift 2: ") is
// not part of the page's text, so the cursor column is corrected before the link
// is looked up; and moving right walks through several links in order.
func TestCDPReaderLinkColumns(t *testing.T) {
	src := &fakeSource{lines: []cdp.Line{
		{Text: "hier klicken", List: true, Links: []cdp.LinkSpan{{Start: 0, End: 4, Href: "https://eins.test/"}}},
		{Text: "erst hier, dann dort", Links: []cdp.LinkSpan{
			{Start: 5, End: 9, Href: "https://eins.test/"},
			{Start: 16, End: 20, Href: "https://zwei.test/"},
		}},
	}, url: "https://x.test/"}
	scr := tcell.NewSimulationScreen("UTF-8")
	if err := scr.Init(); err != nil {
		t.Fatal(err)
	}
	scr.SetSize(80, 24)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := newCDPReader(ctx, scr, src, 80)
	r.fill()
	if got := r.prefix[0]; got != 2 {
		t.Fatalf("the list row got a prefix of %d runes", got)
	}
	// Row 0 is a list item: column 2 on screen is column 0 of the text.
	r.view.CursorRow, r.view.CursorCol = 0, 2
	if sp := r.linkHere(); sp == nil || sp.Href != "https://eins.test/" {
		t.Fatalf("on the list row the link is %+v", sp)
	}
	// Row 1: at column 0 the next link to the right is the first one.
	r.view.CursorRow, r.view.CursorCol = 1, 0
	if sp := r.linkHere(); sp == nil || sp.Start != 5 {
		t.Fatalf("at column 0 the link is %+v", sp)
	}
	// Further right it is the second one.
	r.view.CursorCol = 17
	if sp := r.linkHere(); sp == nil || sp.Href != "https://zwei.test/" {
		t.Fatalf("at column 17 the link is %+v", sp)
	}
}

// TestCDPReaderClicksAButton: a line without a link but with a clickable
// element is pressed over its Ref, and a Ref from an older read is refused.
func TestCDPReaderClicksAButton(t *testing.T) {
	src := &fakeSource{lines: []cdp.Line{{Text: "Senden", Click: true, Ref: 7}}, url: "https://x.test/", gen: 3}
	scr := tcell.NewSimulationScreen("UTF-8")
	if err := scr.Init(); err != nil {
		t.Fatal(err)
	}
	scr.SetSize(80, 24)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := newCDPReader(ctx, scr, src, 80)
	r.fill()
	if r.gen != 3 {
		t.Fatalf("the reader took generation %d", r.gen)
	}
	r.follow()
	if len(src.clicks) != 1 || src.clicks[0] != 7 {
		t.Fatalf("it pressed %v", src.clicks)
	}
	// A Ref from an older read must not be pressed.
	r.fill()
	src.gen = 4
	r.follow()
	if len(src.clicks) != 1 {
		t.Fatalf("a stale Ref was pressed: %v", src.clicks)
	}
	if r.msg != "the page has changed - read it again" {
		t.Fatalf("the message is %q", r.msg)
	}
}

// TestCDPReaderSubmitsAField: S on a field line sends its form, with the same
// key the engine path uses.
func TestCDPReaderSubmitsAField(t *testing.T) {
	src := &fakeSource{lines: []cdp.Line{{Text: "Eingabe: Suche: xyz", Ref: 3, Field: &cdp.Field{Kind: cdp.FieldText, Label: "Suche", Value: "xyz"}}}, url: "https://x.test/", gen: 1}
	scr := tcell.NewSimulationScreen("UTF-8")
	if err := scr.Init(); err != nil {
		t.Fatal(err)
	}
	scr.SetSize(80, 24)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := newCDPReader(ctx, scr, src, 80)
	r.fill()
	r.submitField()
	if len(src.submitted) != 1 || src.submitted[0] != 3 {
		t.Fatalf("submitted %v", src.submitted)
	}
	// On a line that is not a field, S says so instead of sending something.
	r.view.CursorRow = 0
	src.lines[0].Field = nil
	r.submitField()
	if r.msg != "no field here" {
		t.Fatalf("the message is %q", r.msg)
	}
}

// TestCDPReaderTypesIntoAField: Enter on a field line opens the line with the
// current value, and what is typed goes to the field.
func TestCDPReaderTypesIntoAField(t *testing.T) {
	src := &fakeSource{lines: []cdp.Line{{Text: "Eingabe: Suche", Ref: 8, Field: &cdp.Field{Kind: cdp.FieldText, Label: "Suche"}}}, url: "https://x.test/", gen: 1}
	scr := tcell.NewSimulationScreen("UTF-8")
	if err := scr.Init(); err != nil {
		t.Fatal(err)
	}
	scr.SetSize(80, 24)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := newCDPReader(ctx, scr, src, 80)
	r.fill()
	go func() {
		for _, ch := range "new" {
			r.events <- tcell.NewEventKey(tcell.KeyRune, ch, tcell.ModNone)
		}
		r.events <- tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone)
	}()
	r.follow()
	if len(src.typed) != 1 || src.typed[0].ref != 8 || src.typed[0].text != "new" {
		t.Fatalf("typed %+v", src.typed)
	}
}

// TestCDPReaderSwitchesACheckbox: a checkbox is pressed, not typed into.
func TestCDPReaderSwitchesACheckbox(t *testing.T) {
	src := &fakeSource{lines: []cdp.Line{{Text: "[ ] Kästchen: merken", Ref: 11, Field: &cdp.Field{Kind: cdp.FieldCheck, Label: "merken"}}}, url: "https://x.test/", gen: 2}
	scr := tcell.NewSimulationScreen("UTF-8")
	if err := scr.Init(); err != nil {
		t.Fatal(err)
	}
	scr.SetSize(80, 24)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := newCDPReader(ctx, scr, src, 80)
	r.fill()
	r.follow()
	if len(src.clicks) != 1 || src.clicks[0] != 11 {
		t.Fatalf("clicked %v", src.clicks)
	}
	if len(src.typed) != 0 {
		t.Fatalf("it typed into a checkbox: %+v", src.typed)
	}
}
