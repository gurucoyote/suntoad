// Command joshua is the terminal browser: it fetches a page, lays it out at
// the terminal's width and shows it as text, w3m-style. Text is the whole
// point - there is no picture, only what a screen reader can read.
//
// Left out on purpose, for now: forms, history beyond the current session,
// bookmarks. What is there: read, scroll, search, follow a link, go back.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/gdamore/tcell/v2"

	"joshua/fetch"
	"joshua/internal/browser"
	"joshua/internal/viewer"
)

func main() {
	cols := flag.Int("cols", 0, "width in columns (0 = terminal width)")
	plain := flag.Bool("plain", false, "print the text instead of the full screen")
	timeout := flag.Duration("timeout", 60*time.Second, "time limit for fetch and layout")
	flag.Parse()

	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: joshua [-cols N] [-plain] [-timeout 60s] URL|FILE")
		os.Exit(2)
	}
	target := flag.Arg(0)

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	sess := fetch.New()
	w := *cols
	if w == 0 {
		w = 80
	}
	page, err := browser.Load(ctx, sess, target, w)
	if err != nil {
		fmt.Fprintf(os.Stderr, "joshua: %v\n", err)
		os.Exit(1)
	}

	if *plain {
		for _, l := range page.Lines {
			fmt.Println(l.Text)
		}
		return
	}
	if err := run(ctx, sess, page); err != nil {
		fmt.Fprintf(os.Stderr, "joshua: %v\n", err)
		os.Exit(1)
	}
}

// entry is one place in the history: the page as it was shown, and how far
// down. The page itself is kept, not its address: going back must not fetch
// again. A search result only exists as the answer to a POST, so refetching
// it would request the form instead of the answer - and that request timed
// out in the measured run of 2026-11-19.
type entry struct {
	page *browser.Page
	row  int
}

// app is the running browser: one page, one screen, the history behind it.
type app struct {
	sess *fetch.Session
	scr  tcell.Screen
	view *viewer.Viewer
	page *browser.Page
	hist []entry // pages behind the visitor
	fwd  []entry // pages the visitor came back from
	msg  string
}

func run(ctx context.Context, sess *fetch.Session, page *browser.Page) error {
	scr, err := tcell.NewScreen()
	if err != nil {
		return err
	}
	if err := scr.Init(); err != nil {
		return err
	}
	defer scr.Fini()

	cols, _ := scr.Size()
	if err := page.Relayout(ctx, sess, cols); err != nil {
		return err
	}
	a := &app{sess: sess, scr: scr, view: &viewer.Viewer{}}
	a.setPage(page)

	for {
		a.draw()
		ev := scr.PollEvent()
		switch ev := ev.(type) {
		case *tcell.EventResize:
			scr.Sync()
			newCols, _ := scr.Size()
			a.reflow(ctx, newCols)
		case *tcell.EventKey:
			done, err := a.key(ctx, ev)
			if err != nil {
				a.msg = err.Error()
			}
			if done {
				return nil
			}
		}
	}
}

// setPage shows p from the top.
func (a *app) setPage(p *browser.Page) {
	a.page = p
	a.view.Lines = p.Runes()
	if len(a.view.Lines) == 0 {
		a.view.Lines = [][]rune{[]rune("")}
	}
	a.view.CursorRow, a.view.CursorCol = 0, 0
	a.view.TopRow, a.view.LeftCol = 0, 0
}

func (a *app) reflow(ctx context.Context, cols int) {
	err := a.page.Relayout(ctx, a.sess, cols)
	if err != nil {
		a.msg = err.Error()
		return
	}
	row := a.view.CursorRow
	a.setPage(a.page)
	if row < len(a.view.Lines) {
		a.view.CursorRow = row
	}
}

// height is how many lines the content area shows, the status line aside.
func (a *app) height() int {
	_, h := a.scr.Size()
	if h < 2 {
		return 1
	}
	return h - 1
}

func (a *app) draw() {
	url := a.page.URL
	if a.page.Title != "" {
		url = a.page.Title + " - " + url
	}
	status := fmt.Sprintf("%s | %d/%d | q:Ende Enter:Link Tab:Link /:Suche B:zurueck F:vor",
		shorten(url, 60), a.view.CursorRow+1, len(a.view.Lines))
	if f := a.fieldHere(); f != nil {
		status = fmt.Sprintf("[%s] %s | %d/%d | Enter:aendern S:absenden",
			shorten(f.Label, 24), shorten(f.Value, 24), a.view.CursorRow+1, len(a.view.Lines))
	} else if l := a.currentLink(); l != nil {
		status = fmt.Sprintf("[%s] %s | %d/%d", shorten(l.Text, 20), shorten(l.Href, 50),
			a.view.CursorRow+1, len(a.view.Lines))
	}
	if a.msg != "" {
		status = a.msg
	}
	a.view.Status = status
	if err := a.view.RenderScreen(a.scr); err != nil {
		return
	}
	a.scr.Show()
}

// key handles one keystroke. done means the visitor asked to leave.
func (a *app) key(ctx context.Context, ev *tcell.EventKey) (done bool, err error) {
	a.msg = ""
	switch {
	case ev.Key() == tcell.KeyCtrlC:
		return true, nil
	case ev.Rune() == 'q':
		return true, nil
	case ev.Rune() == 'j' || ev.Key() == tcell.KeyDown || ev.Key() == tcell.KeyCtrlN:
		a.view.MoveDown()
	case ev.Rune() == 'k' || ev.Key() == tcell.KeyUp || ev.Key() == tcell.KeyCtrlP:
		a.view.MoveUp()
	case ev.Rune() == ' ' || ev.Key() == tcell.KeyPgDn:
		a.view.CursorRow += a.height()
		a.view.EnsureBounds()
	case ev.Rune() == 'b' || ev.Key() == tcell.KeyPgUp:
		a.view.CursorRow -= a.height()
		a.view.EnsureBounds()
	case ev.Rune() == 'g':
		a.view.MoveTop()
	case ev.Rune() == 'G':
		a.view.MoveBottom()
	case ev.Key() == tcell.KeyTab:
		a.nextLink(1)
	case ev.Key() == tcell.KeyBacktab:
		a.nextLink(-1)
	case ev.Key() == tcell.KeyEnter:
		if f := a.page.FieldAt(a.view.CursorRow); f != nil {
			return false, a.activateField(ctx, f)
		}
		return false, a.follow(ctx)
	case ev.Rune() == 'S':
		// submit without editing: for a checkbox just toggled, or a search
		// box whose value the visitor already typed
		if f := a.fieldHere(); f != nil {
			return false, a.submit(ctx, f)
		}
		a.msg = "hier ist kein Feld"
	case ev.Rune() == 'B':
		return false, a.back(ctx)
	case ev.Rune() == 'F':
		return false, a.forward(ctx)
	case ev.Rune() == '/':
		term := a.prompt("/")
		if term == "" {
			return false, nil
		}
		if !a.view.Search(term, 1) {
			a.msg = "nicht gefunden: " + term
		}
	case ev.Rune() == 'n':
		if !a.view.RepeatSearch(1) {
			a.msg = "kein weiterer Treffer"
		}
	case ev.Rune() == 'N':
		if !a.view.RepeatSearch(-1) {
			a.msg = "kein frueherer Treffer"
		}
	}
	return false, nil
}

// currentLink is the link the cursor is on: the first one whose text does not
// start after the cursor.
func (a *app) currentLink() *browser.LinkRef {
	if a.view.CursorRow < 0 || a.view.CursorRow >= len(a.page.Lines) {
		return nil
	}
	line := a.page.Lines[a.view.CursorRow]
	for i := range line.Links {
		if line.Links[i].Col >= a.view.CursorCol {
			return &line.Links[i]
		}
	}
	if len(line.Links) > 0 {
		return &line.Links[0]
	}
	return nil
}

// nextLink moves the cursor to the next line that carries a link, and back to
// the top when there is none below.
func (a *app) nextLink(dir int) {
	n := len(a.page.Lines)
	if n == 0 {
		return
	}
	for step := 1; step <= n; step++ {
		row := (a.view.CursorRow + dir*step%n + n) % n
		if dir > 0 {
			row = (a.view.CursorRow + step) % n
		} else {
			row = ((a.view.CursorRow-step)%n + n) % n
		}
		if line := a.page.Lines[row]; len(line.Links) > 0 {
			a.view.CursorRow = row
			a.view.CursorCol = line.Links[0].Col
			a.view.EnsureBounds()
			return
		}
	}
}

// follow opens the link under the cursor.
func (a *app) follow(ctx context.Context) error {
	l := a.currentLink()
	if l == nil {
		a.msg = "hier ist kein Link"
		return nil
	}
	if err := a.open(ctx, l.Href); err != nil {
		a.msg = err.Error()
	}
	return nil
}

func (a *app) open(ctx context.Context, target string) error {
	cols, _ := a.scr.Size()
	page, err := browser.Load(ctx, a.sess, target, cols)
	if err != nil {
		return err
	}
	a.pushHist(entry{page: a.page, row: a.view.CursorRow})
	a.fwd = nil // a new way forward
	a.setPage(page)
	return nil
}

// back returns to the page before, at the line the visitor left it.
func (a *app) back(ctx context.Context) error {
	if len(a.hist) == 0 {
		a.msg = "keine Seite davor"
		return nil
	}
	e := a.hist[len(a.hist)-1]
	a.hist = a.hist[:len(a.hist)-1]
	a.fwd = append(a.fwd, entry{page: a.page, row: a.view.CursorRow})
	a.setPage(e.page)
	if e.row < len(a.view.Lines) {
		a.view.CursorRow = e.row
	}
	return nil
}

// forward returns to the page the visitor came back from, if any.
func (a *app) forward(ctx context.Context) error {
	if len(a.fwd) == 0 {
		a.msg = "keine Seite danach"
		return nil
	}
	e := a.fwd[len(a.fwd)-1]
	a.fwd = a.fwd[:len(a.fwd)-1]
	a.pushHist(entry{page: a.page, row: a.view.CursorRow})
	a.setPage(e.page)
	if e.row < len(a.view.Lines) {
		a.view.CursorRow = e.row
	}
	return nil
}

// histLimit is how many pages the history keeps. The pages themselves are
// held, not their addresses, so the history has to end somewhere: fifty
// pages of text is more than a session uses and small enough not to grow.
const histLimit = 50

// pushHist adds a page behind the visitor, dropping the oldest beyond the
// limit.
func (a *app) pushHist(e entry) {
	a.hist = append(a.hist, e)
	if len(a.hist) > histLimit {
		a.hist = a.hist[1:]
	}
}

// prompt reads one line at the bottom of the screen, for the search.
func (a *app) prompt(prefix string) string {
	var typed []rune
	for {
		a.msg = prefix + string(typed) + "_"
		a.draw()
		ev := a.scr.PollEvent()
		key, ok := ev.(*tcell.EventKey)
		if !ok {
			if _, resize := ev.(*tcell.EventResize); resize {
				a.scr.Sync()
			}
			continue
		}
		switch key.Key() {
		case tcell.KeyEscape, tcell.KeyCtrlC:
			a.msg = ""
			return ""
		case tcell.KeyEnter:
			a.msg = ""
			return string(typed)
		case tcell.KeyBackspace, tcell.KeyBackspace2:
			if len(typed) > 0 {
				typed = typed[:len(typed)-1]
			}
		default:
			if r := key.Rune(); r != 0 {
				typed = append(typed, r)
			}
		}
	}
}

// fieldHere is the field on the line the cursor is on, if any.
func (a *app) fieldHere() *browser.Field {
	return a.page.FieldAt(a.view.CursorRow)
}

// activateField is Enter on a field line: a button sends, a checkbox flips, a
// text field opens the editor and then sends - typing a search term and
// pressing Enter is the whole point of a form.
func (a *app) activateField(ctx context.Context, f *browser.Field) error {
	switch f.Type {
	case "checkbox":
		if f.Value == "an" {
			a.page.SetField(f, "aus")
		} else {
			a.page.SetField(f, "an")
		}
		return nil
	case "submit", "button":
		return a.submit(ctx, f)
	}
	v, ok := a.promptValue(f.Label+": ", f.Value)
	if !ok {
		return nil
	}
	a.page.SetField(f, v)
	return a.submit(ctx, f)
}

// submit sends the field's form and shows the answer.
func (a *app) submit(ctx context.Context, f *browser.Field) error {
	page, err := a.page.Submit(ctx, a.sess, f)
	if err != nil {
		return err
	}
	a.pushHist(entry{page: a.page, row: a.view.CursorRow})
	a.fwd = nil
	a.setPage(page)
	return nil
}

// promptValue reads one line, prefilled with what the field holds now.
// Escape leaves it alone.
func (a *app) promptValue(prefix, value string) (string, bool) {
	typed := []rune(value)
	for {
		a.msg = prefix + string(typed) + "_"
		a.draw()
		ev := a.scr.PollEvent()
		key, ok := ev.(*tcell.EventKey)
		if !ok {
			if _, resize := ev.(*tcell.EventResize); resize {
				a.scr.Sync()
			}
			continue
		}
		switch key.Key() {
		case tcell.KeyEscape:
			a.msg = ""
			return "", false
		case tcell.KeyCtrlC:
			a.msg = ""
			return "", false
		case tcell.KeyEnter:
			a.msg = ""
			return string(typed), true
		case tcell.KeyBackspace, tcell.KeyBackspace2:
			if len(typed) > 0 {
				typed = typed[:len(typed)-1]
			}
		default:
			if r := key.Rune(); r != 0 {
				typed = append(typed, r)
			}
		}
	}
}

func shorten(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "~"
}
