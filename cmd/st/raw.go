package main

import (
	"fmt"
	"path/filepath"

	"github.com/gurucoyote/suntoad/internal/browser"
)

// srcView is a text file's source on screen: the lines as the file has them,
// wrapped for the terminal, plus the source line of every visible line, so the
// cursor can be traced back (suntoad-5ah.7).
type srcView struct {
	page *browser.Page
	doc  *browser.Page
	rows []int
	cols int
}

// srcActive is true while the source view is the page in front.
func (a *app) srcActive() bool {
	return a.src != nil && a.page == a.src.page
}

// sourceDoc is the page whose source the view shows, also when the view is not
// open: for a normal page that is the page itself.
func (a *app) sourceDoc() *browser.Page {
	if a.srcActive() {
		return a.src.doc
	}
	return a.page
}

// toggleSource is R: show the file's own lines (:raw), and R again goes back to
// the laid-out page.
func (a *app) toggleSource() {
	if a.srcActive() {
		if err := a.back(a.curCtx); err != nil {
			a.msg = err.Error()
		}
		return
	}
	doc := a.page
	if doc.Src == nil {
		a.msg = "only text and Markdown files have a source"
		return
	}
	cols := a.pageWidth()
	title := "Quelle: " + filepath.Base(doc.Src.Path)
	if doc.Src.Path == "" {
		// A buffer without a file, such as a mail or note compose buffer, keeps
		// its own name instead of "Quelle: ." (suntoad-4qb regression).
		title = doc.Title
		if title == "" {
			title = "source"
		}
	}
	lines, rows := doc.Src.View(cols)
	page := &browser.Page{Title: title, Lines: lines, Built: true}
	a.pushHist(entry{page: a.page, row: a.view.CursorRow})
	a.fwd = nil
	a.setPage(page)
	a.src = &srcView{page: page, doc: doc, rows: rows, cols: cols}
	a.msg = fmt.Sprintf("%d lines of source, %d on screen - B or Esc back",
		len(doc.Src.Lines), len(lines))
}

// rebuildSource lays the source out again for a new width, at the source line
// the cursor was on.
func (a *app) rebuildSource(cols int) {
	v := a.src
	if v == nil {
		return
	}
	onSource := -1
	if row := a.view.CursorRow; row >= 0 && row < len(v.rows) {
		onSource = v.rows[row]
	}
	lines, rows := v.doc.Src.View(cols)
	page := &browser.Page{Title: v.page.Title, Lines: lines, Built: true}
	a.src = &srcView{page: page, doc: v.doc, rows: rows, cols: cols}
	a.page = page
	a.view.Lines = page.Runes()
	a.view.CursorRow = 0
	if onSource >= 0 {
		for i, r := range rows {
			if r == onSource {
				a.view.CursorRow = i
				break
			}
		}
	}
	a.view.EnsureBounds()
}

// sourceLine is the source line under the cursor, or -1 when the cursor is not
// on one.
func (a *app) sourceLine() int {
	if !a.srcActive() {
		return -1
	}
	if row := a.view.CursorRow; row >= 0 && row < len(a.src.rows) {
		return a.src.rows[row]
	}
	return -1
}
