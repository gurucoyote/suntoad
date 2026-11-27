package main

import (
	"fmt"
	"strings"

	"suntoad/internal/render/cdp"
)

// cdpBuffer is one page held open in the reading screen: its lines, its place,
// its own way back. Switching buffers keeps all of that, so a reader can keep
// an article next to a search result - the same idea as in our own browser, in
// as much as this screen has.
type cdpBuffer struct {
	src    pageSource
	lines  []cdp.Line
	prefix []int
	title  string
	url    string
	host   string
	gen    int
	trail  []trailEntry
	row    int
	top    int
	msg    string
}

// saveCur takes the reader's state into the buffer it belongs to.
func (r *cdpReader) saveCur() {
	if len(r.bufs) == 0 || r.idx < 0 || r.idx >= len(r.bufs) {
		return
	}
	b := r.bufs[r.idx]
	b.src, b.lines, b.prefix = r.source, r.lines, r.prefix
	b.title, b.url, b.host, b.gen = r.title, r.url, r.host, r.gen
	b.trail, b.msg = r.trail, r.msg
	b.row, b.top = r.view.CursorRow, r.view.TopRow
}

// loadBuf makes a buffer the one on screen, with its place and its way back.
func (r *cdpReader) loadBuf(i int) {
	if i < 0 || i >= len(r.bufs) {
		r.msg = "so viele Puffer gibt es nicht - :ls zeigt sie"
		return
	}
	r.idx = i
	b := r.bufs[i]
	r.source, r.lines, r.prefix = b.src, b.lines, b.prefix
	r.title, r.url, r.host, r.gen = b.title, b.url, b.host, b.gen
	r.trail, r.msg = b.trail, b.msg
	r.helpOnly = false
	r.view.Lines = nil
	for _, l := range r.lines {
		r.view.Lines = append(r.view.Lines, []rune(addPrefix(l)))
	}
	r.view.CursorRow = min(b.row, max(0, len(r.view.Lines)-1))
	r.view.TopRow = b.top
	r.view.EnsureBounds()
	r.repaint = true
}

// openBuffer reads an address into a new buffer and shows it. The buffer it
// leaves keeps its place.
func (r *cdpReader) openBuffer(url string) {
	if r.newPage == nil {
		r.msg = "dieser Lesebildschirm kann keine Puffer oeffnen"
		return
	}
	r.saveCur()
	r.busy("lade " + url + " in einen neuen Puffer")
	page, err := r.newPage(r.ctx, url, r.cols)
	if err != nil {
		r.msg = err.Error()
		return
	}
	b := &cdpBuffer{src: page, lines: page.Lines(), gen: page.RefGen(),
		title: page.Title(), url: page.URL(), host: page.Browser()}
	r.bufs = append(r.bufs, b)
	r.idx = len(r.bufs) - 1
	r.source, r.lines = b.src, b.lines
	r.title, r.url, r.host, r.gen = b.title, b.url, b.host, b.gen
	r.trail, r.msg = nil, ""
	r.helpOnly = false
	r.prefix = r.prefix[:0]
	r.view.CursorRow, r.view.TopRow = 0, 0
	r.fill()
	r.msg = fmt.Sprintf("Puffer %d von %d", r.idx+1, len(r.bufs))
}

// listBuffers shows the open pages with numbers, the current one marked.
func (r *cdpReader) listBuffers() {
	r.saveCur()
	texts := make([]string, 0, len(r.bufs))
	for i, b := range r.bufs {
		name := b.title
		if name == "" {
			name = b.url
		}
		mark := " "
		if i == r.idx {
			mark = "*"
		}
		texts = append(texts, fmt.Sprintf("%s %d. %s - %s", mark, i+1, name, b.url))
	}
	r.setLines(texts)
	r.msg = fmt.Sprintf("%d Puffer - :b 2 wechselt, :onew URL oeffnet einen neuen", len(r.bufs))
}

// closeBuffer ends the buffer on screen; its page is closed with it.
func (r *cdpReader) closeBuffer() {
	if len(r.bufs) <= 1 {
		r.msg = "der letzte Puffer bleibt - q beendet den Bildschirm"
		return
	}
	b := r.bufs[r.idx]
	if closer, ok := b.src.(interface{ Close() error }); ok {
		_ = closer.Close()
	}
	r.bufs = append(r.bufs[:r.idx], r.bufs[r.idx+1:]...)
	if r.idx >= len(r.bufs) {
		r.idx = len(r.bufs) - 1
	}
	r.loadBuf(r.idx)
	r.msg = fmt.Sprintf("%d Puffer", len(r.bufs))
}

// buffersIn runs "ls"/"b"/"onew"/"bd" and says whether it took the command.
func (r *cdpReader) buffersIn(name, arg string) bool {
	switch name {
	case "ls", "buffers", "puffer":
		r.listBuffers()
	case "b":
		var n int
		if _, err := fmt.Sscanf(strings.TrimSpace(arg), "%d", &n); err != nil || n < 1 {
			r.msg = "welche Nummer? :ls zeigt die Puffer mit Nummern"
			return true
		}
		r.saveCur()
		r.loadBuf(n - 1)
	case "bn", "bnext":
		r.saveCur()
		r.loadBuf((r.idx + 1) % len(r.bufs))
	case "bp", "bprev":
		r.saveCur()
		r.loadBuf((r.idx - 1 + len(r.bufs)) % len(r.bufs))
	case "onew":
		if strings.TrimSpace(arg) == "" {
			r.msg = "Adresse fehlt: :onew https://…"
			return true
		}
		r.openBuffer(strings.TrimSpace(arg))
	case "bd", "bclose":
		r.closeBuffer()
	default:
		return false
	}
	return true
}

// listAll shows every page this screen has read, oldest first: the history of
// the session, across buffers. Enter opens the line under the cursor.
func (r *cdpReader) listAll() {
	if len(r.all) == 0 {
		r.msg = "der Verlauf ist leer"
		return
	}
	r.pick = append([]trailEntry(nil), r.all...)
	texts := make([]string, 0, len(r.all))
	for i, e := range r.all {
		name := e.title
		if name == "" {
			name = e.url
		}
		texts = append(texts, fmt.Sprintf("%d. %s - %s", i+1, name, e.url))
	}
	r.setLines(texts)
	r.msg = fmt.Sprintf("%d Seiten im Verlauf - Enter oeffnet die Zeile, q beendet", len(texts))
}

// pickHere opens the history line under the cursor in this buffer.
func (r *cdpReader) pickHere() {
	if r.pick == nil {
		return
	}
	row := r.view.CursorRow
	if row < 0 || row >= len(r.pick) {
		r.msg = "keine Zeile unter dem Cursor"
		return
	}
	url := r.pick[row].url
	r.pick = nil
	if r.url != "" && r.url != url {
		r.trail = append(r.trail, trailEntry{url: r.url, title: r.title})
	}
	r.busy("lade " + url)
	if err := r.source.Navigate(r.ctx, url); err != nil {
		r.msg = err.Error()
		return
	}
	r.afterLoad(url)
}
