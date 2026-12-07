package main

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v2"

	"github.com/gurucoyote/suntoad/internal/render/cdp"
	"github.com/gurucoyote/suntoad/internal/ui/input"
	"github.com/gurucoyote/suntoad/internal/ui/prompt"
	"github.com/gurucoyote/suntoad/internal/viewer"
)

// cdpReader shows a page read through CDP on screen. It is the reading screen:
// scroll, search, quit. Following a link, forms, history and buffers need the
// renderer interface (suntoad-6ao.5) and are deliberately not here yet - the
// status line says so, so nobody looks for them.
type cdpReader struct {
	ctx     context.Context
	scr     tcell.Screen
	view    *viewer.Viewer
	events  chan tcell.Event
	ps      prompt.State
	hist    []string
	cmdHist []string
	quitNow bool
	// switchTo is set by :cdp: the reader leaves and our own browser takes the
	// same address.
	switchTo string
	// helpOnly says the screen shows our help page, not a page from the web.
	helpOnly bool
	// repaint asks for a full screen sync once: a page with wide or right to
	// left text leaves cells that the diff does not revisit (seen 2026-11-27).
	repaint bool
	// trail is the way that led here: what was read before, for :ls and back.
	trail []trailEntry
	// bufs are the pages held open, idx says which is on screen. A switch keeps
	// lines, place and way back (suntoad-6ao.5).
	bufs []*cdpBuffer
	idx  int
	// all is every page this screen has read, in order: the history, for v.
	all []trailEntry
	// pick is the list on screen that Enter opens from (v), nil otherwise.
	pick []trailEntry
	// newPage opens another page on the same browser, nil when the screen has
	// no session that could.
	newPage func(ctx context.Context, url string, cols int) (pageSource, error)
	msg     string
	source  pageSource
	cols    int
	title   string
	url     string
	host    string
	// lines is the page as the browser gave it, one entry per viewer row: the
	// viewer does not wrap, so a row is a line and the cursor column picks the
	// link.
	lines []cdp.Line
	// gen is the read the lines came from: a Ref from another read points at
	// nothing.
	gen int
	// prefix is how many runes each row got in front of the page's text (the
	// heading level, the list mark): the link columns count from the page's
	// text, not from the screen row.
	prefix []int
	// pending is a first key of a sequence: g waits for the second one.
	pending rune
}

// runCDPReader takes the terminal and reads until the visitor quits.
func runCDPReader(ctx context.Context, source pageSource, cols int) error {
	if err := checkTerminal(); err != nil {
		return err
	}
	scr, err := tcell.NewScreen()
	if err != nil {
		return err
	}
	if err := scr.Init(); err != nil {
		return err
	}
	defer scr.Fini()
	if w, _ := scr.Size(); w > 0 {
		cols = w
	}
	r := newCDPReader(ctx, scr, source, cols)
	if opener, ok := source.(interface {
		NewPage(context.Context, string, int) (*cdp.Page, error)
	}); ok {
		r.newPage = func(ctx context.Context, url string, cols int) (pageSource, error) {
			page, err := opener.NewPage(ctx, url, cols)
			if err != nil {
				return nil, err
			}
			return page, nil
		}
	}
	r.fill()
	go r.pump()
	return r.loop()
}

// newCDPReader builds the reader around a screen, so a test can hand in a
// simulated one.
func newCDPReader(ctx context.Context, scr tcell.Screen, source pageSource, cols int) *cdpReader {
	r := &cdpReader{
		ctx:    ctx,
		scr:    scr,
		view:   &viewer.Viewer{},
		events: make(chan tcell.Event),
		source: source,
		cols:   cols,
	}
	r.bufs = []*cdpBuffer{{src: source}}
	return r
}

// setLines puts plain lines on screen without a page behind them (:ls, :help).
func (r *cdpReader) setLines(texts []string) {
	// A listing is shorter than a page: without a scrub the tail of the page
	// stays on screen behind it (seen on 2026-11-27 with Arabic text).
	r.scr.Clear()
	r.repaint = true
	r.lines = nil
	r.view.Lines = nil
	r.prefix = r.prefix[:0]
	for _, t := range texts {
		r.view.Lines = append(r.view.Lines, []rune(t))
		r.prefix = append(r.prefix, 0)
	}
	r.view.MoveTop()
}

// fill takes the page's lines into the viewer.
func (r *cdpReader) fill() {
	lines := r.source.Lines()
	r.lines = lines
	out := make([][]rune, 0, len(lines))
	r.prefix = r.prefix[:0]
	for _, l := range lines {
		shown := addPrefix(l)
		out = append(out, []rune(shown))
		r.prefix = append(r.prefix, len([]rune(shown))-len([]rune(l.Text)))
	}
	r.view.Lines = out
	r.view.CursorRow = 0
	r.view.CursorCol = 0
	r.helpOnly = false
	r.gen = r.source.RefGen()
	r.title = r.source.Title()
	r.url = r.source.URL()
	r.host = r.source.Browser()
	// Every read is a page of the session history, with the first one: the first
	// page never passes afterLoad (seen 2026-11-27: v listed only the second).
	if len(r.all) == 0 || r.all[len(r.all)-1].url != r.url {
		r.all = append(r.all, trailEntry{url: r.url, title: r.title})
	}
}

// addPrefix marks a line by what it is, the way a screenreader user hears
// structure: a heading says its level, a list item says "Punkt".
func addPrefix(l cdp.Line) string {
	switch {
	case l.Level > 0:
		return fmt.Sprintf("Überschrift %d: %s", l.Level, l.Text)
	case l.List:
		return "* " + l.Text
	}
	return l.Text
}

// pump is the one reader of the terminal, as in the browser itself.
func (r *cdpReader) pump() {
	defer close(r.events)
	for {
		ev := r.scr.PollEvent()
		if ev == nil {
			return
		}
		r.events <- ev
	}
}

// loop handles one key after the other until q, Ctrl-C or the end of the
// context.
func (r *cdpReader) loop() error {
	for {
		r.draw()
		select {
		case <-r.ctx.Done():
			return nil
		case ev, ok := <-r.events:
			if !ok {
				return nil
			}
			switch t := ev.(type) {
			case *tcell.EventResize:
				r.scr.Sync()
				if w, _ := r.scr.Size(); w > 0 && w != r.cols {
					r.cols = w
					if err := r.source.Relayout(r.ctx, w); err == nil {
						r.fill()
					}
				}
			case *tcell.EventKey:
				if quit := r.key(t); quit || r.quitNow {
					if r.switchTo != "" {
						return &switchRequest{way: r.switchTo, url: r.url}
					}
					return nil
				}
			}
		}
	}
}

// key handles one keystroke; it reports whether the reader ends.
func (r *cdpReader) key(ev *tcell.EventKey) bool {
	if r.ps.Active {
		res := r.ps.HandleEvent(input.FromTcell(ev))
		if res.Canceled {
			r.ps.Reset()
			return false
		}
		if res.Accepted {
			kind := r.ps.Kind
			r.ps.Reset()
			if kind == prompt.PromptCommand {
				r.command(res.Value)
			} else {
				r.search(res.Value)
			}
		}
		return false
	}
	r.msg = ""
	switch ev.Key() {
	case tcell.KeyCtrlC:
		return true
	case tcell.KeyEscape:
		r.pending = 0
		return false
	case tcell.KeyUp:
		r.view.MoveUp()
	case tcell.KeyDown:
		r.view.MoveDown()
	case tcell.KeyLeft:
		r.view.MoveLeft()
	case tcell.KeyRight:
		r.view.MoveRight()
	case tcell.KeyPgUp:
		r.view.MoveUp()
	case tcell.KeyPgDn:
		r.view.MoveDown()
	case tcell.KeyEnter:
		if r.pick != nil {
			r.pickHere()
		} else {
			r.follow()
		}
	case tcell.KeyHome:
		r.view.MoveTop()
	case tcell.KeyEnd:
		r.view.MoveBottom()
	case tcell.KeyRune:
		switch ev.Rune() {
		case 'q':
			return true
		case 'v':
			r.listAll()
		case 'j':
			r.view.MoveDown()
		case 'k':
			r.view.MoveUp()
		case 'h':
			r.view.MoveLeft()
		case 'l':
			r.view.MoveRight()
		case ' ':
			r.view.MoveDown()
		case 'b':
			r.view.MoveUp()
		case '0':
			r.view.MoveLineStart()
		case '$':
			r.view.MoveLineEnd()
		case 'G':
			r.view.MoveBottom()
		case 'u':
			r.goBack()
		case 'S':
			r.submitField()
		case 'g':
			if r.pending == 'g' {
				r.view.MoveTop()
				r.pending = 0
			} else {
				r.pending = 'g'
			}
		case '/':
			r.ps.Start(prompt.PromptSearchForward, "", r.hist)
		case ':':
			r.ps.Start(prompt.PromptCommand, ":", r.cmdHist)
		case 'n':
			r.view.RepeatSearch(1)
		case 'N':
			r.view.RepeatSearch(-1)
		}
	}
	return false
}

// linkHere is the link under the cursor. If the cursor stands anywhere else on a
// line that has links, the first link of that line counts: on a screenreader the
// line is the unit one is reading.
func (r *cdpReader) linkHere() *cdp.LinkSpan {
	if r.view.CursorRow < 0 || r.view.CursorRow >= len(r.lines) {
		return nil
	}
	line := r.lines[r.view.CursorRow]
	col := r.view.CursorCol
	if r.view.CursorRow < len(r.prefix) {
		col -= r.prefix[r.view.CursorRow]
	}
	if sp := line.LinkAt(col); sp != nil {
		return sp
	}
	// Not on a link: the nearest one to the right, else the last. A line is the
	// unit one reads on a screenreader, so a line with links should answer, and
	// moving right should walk through them in order.
	for i := range line.Links {
		if line.Links[i].End > col {
			return &line.Links[i]
		}
	}
	if len(line.Links) > 0 {
		return &line.Links[len(line.Links)-1]
	}
	return nil
}

// follow acts on the line under the cursor: a field opens for typing, a
// checkbox is switched, a link is followed, a button is pressed.
func (r *cdpReader) follow() {
	if r.fieldHere() {
		return
	}
	sp := r.linkHere()
	if sp == nil {
		if r.actHere() {
			return
		}
		r.msg = "no link here"
		return
	}
	r.trail = append(r.trail, trailEntry{url: r.source.URL(), title: r.title})
	r.busy("loading " + sp.Href)
	if err := r.source.Navigate(r.ctx, sp.Href); err != nil {
		r.msg = err.Error()
		return
	}
	r.afterLoad(sp.Href)
}

// fieldHere handles a form control on the line under the cursor and reports
// whether the line was one.
func (r *cdpReader) fieldHere() bool {
	if r.view.CursorRow < 0 || r.view.CursorRow >= len(r.lines) {
		return false
	}
	line := r.lines[r.view.CursorRow]
	if line.Field == nil {
		return false
	}
	if r.gen != r.source.RefGen() {
		r.msg = "the page has changed - read it again"
		return true
	}
	switch line.Field.Kind {
	case cdp.FieldCheck, cdp.FieldRadio:
		if err := r.source.Click(r.ctx, line.Ref); err != nil {
			r.msg = err.Error()
			return true
		}
		r.afterLoad(line.Field.Label)
		return true
	}
	if line.Field.Kind == cdp.FieldMulti {
		return r.chooseMultiple(line)
	}
	if line.Field.Kind == cdp.FieldFile {
		return r.chooseFile(line)
	}
	prefix := line.Field.Label + ": "
	if len(line.Field.Options) > 1 {
		// A select list says what it offers: on a screenreader there is no
		// arrow to reveal the choices.
		prefix = fmt.Sprintf("%s (%s): ", line.Field.Label, shorten(strings.Join(line.Field.Options, ", "), 60))
	}
	start := line.Field.Value
	if line.Field.Kind == cdp.FieldSelect {
		// A select list is chosen, not edited: an empty line so the typing does
		// not have to be rubbed out first.
		start = ""
	}
	value, ok := r.ask(prefix, start)
	if !ok {
		return true
	}
	r.busy("schreibe in " + line.Field.Label)
	if err := r.source.SetText(r.ctx, line.Ref, value); err != nil {
		r.msg = err.Error()
		return true
	}
	r.afterLoad(line.Field.Label)
	return true
}

// chooseMultiple asks which options a multi select sends, in the same words as
// the engine path: numbered choices, the answer a list of numbers.
func (r *cdpReader) chooseMultiple(line cdp.Line) bool {
	var b strings.Builder
	b.WriteString(line.Field.Label + " (several, numbers with commas): ")
	for i, o := range line.Field.Options {
		b.WriteString(itoa(i+1) + " " + strings.TrimSpace(o) + "; ")
	}
	start := ""
	if v := strings.TrimSpace(line.Field.Value); v != "" {
		start = v
	}
	answer, ok := r.ask(b.String(), start)
	if !ok {
		return true
	}
	var texts []string
	for _, fld := range strings.Split(answer, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(fld))
		if err != nil || n < 1 || n > len(line.Field.Options) {
			continue
		}
		texts = append(texts, strings.TrimSpace(line.Field.Options[n-1]))
	}
	r.busy("wähle in " + line.Field.Label)
	if err := r.source.SetChoices(r.ctx, line.Ref, texts); err != nil {
		r.msg = err.Error()
		return true
	}
	r.afterLoad(line.Field.Label)
	return true
}

// chooseFile asks for the path of a file on this machine and hands it to the
// input. Only the CDP way can do this: a script on the page cannot name a file.
func (r *cdpReader) chooseFile(line cdp.Line) bool {
	path, ok := r.ask(line.Field.Label+" (Datei): ", line.Field.Value)
	if !ok {
		return true
	}
	if _, err := os.Stat(path); err != nil {
		r.msg = path + ": " + err.Error()
		return true
	}
	r.busy("append the file")
	if err := r.source.SetFiles(r.ctx, line.Ref, []string{path}); err != nil {
		r.msg = err.Error()
		return true
	}
	r.afterLoad(line.Field.Label)
	return true
}

// submitField sends the form of the field under the cursor - the same S as in
// the engine path, so the keys do not fork between the two ways of reading.
func (r *cdpReader) submitField() {
	if r.view.CursorRow < 0 || r.view.CursorRow >= len(r.lines) {
		return
	}
	line := r.lines[r.view.CursorRow]
	if line.Field == nil {
		r.msg = "no field here"
		return
	}
	if r.gen != r.source.RefGen() {
		r.msg = "the page has changed - read it again"
		return
	}
	r.busy("sende " + line.Field.Label + " ab")
	if err := r.source.SubmitField(r.ctx, line.Ref); err != nil {
		r.msg = err.Error()
		return
	}
	r.afterLoad(line.Field.Label)
}

// ask opens the input line with a starting value and returns what was typed;
// ok is false when the visitor cancelled.
func (r *cdpReader) ask(prefix, value string) (string, bool) {
	r.ps.Start(prompt.PromptCommand, prefix, nil)
	if value != "" {
		r.ps.SetValue(value)
	}
	defer r.ps.Reset()
	for {
		r.draw()
		ev := <-r.events
		key, ok := ev.(*tcell.EventKey)
		if !ok {
			if _, resize := ev.(*tcell.EventResize); resize {
				r.scr.Sync()
			}
			continue
		}
		if key.Key() == tcell.KeyCtrlC {
			return "", false
		}
		res := r.ps.HandleEvent(input.FromTcell(key))
		if res.Canceled {
			return "", false
		}
		if res.Accepted {
			return res.Value, true
		}
	}
}

// actHere clicks the element of the line under the cursor, if it can be
// clicked, and reports whether it did.
func (r *cdpReader) actHere() bool {
	if r.view.CursorRow < 0 || r.view.CursorRow >= len(r.lines) {
		return false
	}
	line := r.lines[r.view.CursorRow]
	if !line.Click || line.Ref == 0 {
		return false
	}
	if r.gen != r.source.RefGen() {
		r.msg = "the page has changed - read it again"
		return true
	}
	r.busy("drücke " + shorten(line.Text, 30))
	if err := r.source.Click(r.ctx, line.Ref); err != nil {
		r.msg = err.Error()
		return true
	}
	r.afterLoad(line.Text)
	return true
}

// goBack returns to the address before the last step.
func (r *cdpReader) goBack() {
	if len(r.trail) == 0 {
		r.msg = "no history"
		return
	}
	r.goTo(len(r.trail) - 1)
}

// goTo goes to one place of the trail, oldest first, and drops what lies beyond
// it - the same way a back key works.
func (r *cdpReader) goTo(i int) {
	if i < 0 || i >= len(r.trail) {
		r.msg = "the history does not reach that far"
		return
	}
	e := r.trail[i]
	r.busy("back to " + e.url)
	if err := r.source.Navigate(r.ctx, e.url); err != nil {
		r.msg = err.Error()
		return
	}
	r.trail = r.trail[:i]
	r.afterLoad(e.url)
}

// busy says what is going on before a call that takes seconds: a screenreader
// user gets no other sign that the browser is working.
func (r *cdpReader) busy(what string) {
	r.msg = what
	r.draw()
}

// afterLoad puts the reader at the top of what was just read.
func (r *cdpReader) afterLoad(what string) {
	r.fill()
	r.pick = nil
	r.view.MoveTop()
	r.url = r.source.URL()
	r.msg = r.source.Title()
	if r.msg == "" {
		r.msg = what
	}
}

// search runs one literal search and says how it went.
func (r *cdpReader) search(term string) {
	if strings.TrimSpace(term) == "" {
		return
	}
	r.hist = append(r.hist, term)
	if !r.view.SearchLiteral(term, 1) {
		r.msg = fmt.Sprintf("%q not found", term)
	}
}

// draw paints the screen with the status line.
func (r *cdpReader) draw() {
	progress := ""
	if len(r.view.Lines) > 0 {
		progress = fmt.Sprintf(" | %d/%d", r.view.CursorRow+1, len(r.view.Lines))
	}
	// The position comes first: with a long address the end of the line is the
	// first thing a narrow terminal cuts off.
	where := "CDP " + shorten(r.url, 28)
	if r.helpOnly {
		where = "Hilfe"
	}
	status := fmt.Sprintf("%s | %s | q:Ende /:Suche ::Befehl", strings.TrimPrefix(progress, " | "), where)
	if sp := r.linkHere(); sp != nil {
		status = fmt.Sprintf("[%s] %s | %s | Enter:folgen", shorten(linkText(r.lines[r.view.CursorRow], sp), 24), shorten(sp.Href, 40), strings.TrimPrefix(progress, " | "))
	} else if row := r.view.CursorRow; row >= 0 && row < len(r.lines) && r.lines[row].Field != nil {
		f := r.lines[row].Field
		verb := "change S:submit"
		if f.Kind == cdp.FieldCheck || f.Kind == cdp.FieldRadio {
			verb = "schalten"
		}
		status = fmt.Sprintf("[%s] %s | %s | Enter:%s", shorten(f.Label, 24), shorten(f.Value, 30), strings.TrimPrefix(progress, " | "), verb)
	} else if row := r.view.CursorRow; row >= 0 && row < len(r.lines) && r.lines[row].Click && r.lines[row].Ref != 0 {
		status = fmt.Sprintf("[%s] | %s | Enter:drücken", shorten(r.lines[row].Text, 30), strings.TrimPrefix(progress, " | "))
	}
	if r.msg != "" {
		// The message and the position together: after following a link the
		// title matters, and so does where one stands in the new page.
		status = r.msg + strings.TrimPrefix(progress, "")
	}
	r.view.Status = status
	if err := r.view.RenderScreen(r.scr); err != nil {
		return
	}
	if r.ps.Active {
		w, h := r.scr.Size()
		r.ps.Render(r.scr, h-1, w)
	}
	r.scr.Show()
	if r.repaint {
		// A listed page can be narrower than the page before it, and a terminal
		// keeps what tcell's cell diff does not touch. One sync, then the diff
		// is fine again.
		r.scr.Sync()
		r.repaint = false
	}
}

// linkText is what the link says on the line, so the status line can name it.
func linkText(l cdp.Line, sp *cdp.LinkSpan) string {
	runes := []rune(l.Text)
	if sp.Start < 0 || sp.End > len(runes) || sp.Start >= sp.End {
		return l.Text
	}
	return string(runes[sp.Start:sp.End])
}
