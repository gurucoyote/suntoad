package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"

	"suntoad/internal/render/cdp"
	"suntoad/internal/ui/input"
	"suntoad/internal/ui/prompt"
	"suntoad/internal/viewer"
)

// cdpReader shows a page read through CDP on screen. It is the reading screen:
// scroll, search, quit. Following a link, forms, history and buffers need the
// renderer interface (suntoad-6ao.5) and are deliberately not here yet - the
// status line says so, so nobody looks for them.
type cdpReader struct {
	ctx    context.Context
	scr    tcell.Screen
	view   *viewer.Viewer
	events chan tcell.Event
	ps     prompt.State
	hist   []string
	back   []string
	msg    string
	source pageSource
	cols   int
	title  string
	url    string
	host   string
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
	r.fill()
	go r.pump()
	return r.loop()
}

// newCDPReader builds the reader around a screen, so a test can hand in a
// simulated one.
func newCDPReader(ctx context.Context, scr tcell.Screen, source pageSource, cols int) *cdpReader {
	return &cdpReader{
		ctx:    ctx,
		scr:    scr,
		view:   &viewer.Viewer{},
		events: make(chan tcell.Event),
		source: source,
		cols:   cols,
	}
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
	r.gen = r.source.RefGen()
	r.title = r.source.Title()
	r.url = r.source.URL()
	r.host = r.source.Browser()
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
				if quit := r.key(t); quit {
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
			r.ps.Reset()
			r.search(res.Value)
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
		r.follow()
	case tcell.KeyHome:
		r.view.MoveTop()
	case tcell.KeyEnd:
		r.view.MoveBottom()
	case tcell.KeyRune:
		switch ev.Rune() {
		case 'q':
			return true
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
		case 'g':
			if r.pending == 'g' {
				r.view.MoveTop()
				r.pending = 0
			} else {
				r.pending = 'g'
			}
		case '/':
			r.ps.Start(prompt.PromptSearchForward, "", r.hist)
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

// follow goes to the link under the cursor. Where a line has no link but an
// element that can be clicked - a button, a summary, a link that only reacts in
// JavaScript - the click goes over its Ref instead.
func (r *cdpReader) follow() {
	sp := r.linkHere()
	if sp == nil {
		if r.actHere() {
			return
		}
		r.msg = "hier ist kein Link"
		return
	}
	r.back = append(r.back, r.source.URL())
	if err := r.source.Navigate(r.ctx, sp.Href); err != nil {
		r.msg = err.Error()
		return
	}
	r.afterLoad(sp.Href)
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
		r.msg = "die Seite hat sich geändert - neu lesen"
		return true
	}
	if err := r.source.Click(r.ctx, line.Ref); err != nil {
		r.msg = err.Error()
		return true
	}
	r.afterLoad(line.Text)
	return true
}

// goBack returns to the address before the last followed link.
func (r *cdpReader) goBack() {
	if len(r.back) == 0 {
		r.msg = "kein Verlauf"
		return
	}
	target := r.back[len(r.back)-1]
	if err := r.source.Navigate(r.ctx, target); err != nil {
		r.msg = err.Error()
		return
	}
	r.back = r.back[:len(r.back)-1]
	r.afterLoad(target)
}

// afterLoad puts the reader at the top of what was just read.
func (r *cdpReader) afterLoad(what string) {
	r.fill()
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
		r.msg = fmt.Sprintf("%q nicht gefunden", term)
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
	status := fmt.Sprintf("%s%s | CDP %s | q:Ende /:Suche", strings.TrimPrefix(progress, " | "), "", shorten(r.url, 30))
	if sp := r.linkHere(); sp != nil {
		status = fmt.Sprintf("[%s] %s | %s | Enter:folgen", shorten(linkText(r.lines[r.view.CursorRow], sp), 24), shorten(sp.Href, 40), strings.TrimPrefix(progress, " | "))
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
}

// linkText is what the link says on the line, so the status line can name it.
func linkText(l cdp.Line, sp *cdp.LinkSpan) string {
	runes := []rune(l.Text)
	if sp.Start < 0 || sp.End > len(runes) || sp.Start >= sp.End {
		return l.Text
	}
	return string(runes[sp.Start:sp.End])
}
