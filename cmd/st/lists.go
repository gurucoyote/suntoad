package main

import (
	"fmt"
	"strings"

	"github.com/gurucoyote/suntoad/internal/browser"
)

// linkItem is one link of a page, numbered from 1 in reading order.
type linkItem struct {
	Number int
	Text   string
	Href   string
	Line   int // the display line the link sits on
	Col    int
}

// pageLinks numbers every link of a page in reading order. The number is what
// ":linklist" shows and what the agent will say when it clicks ("click 3"), so
// both talk about the same link (Martin, 05.12.).
func pageLinks(p *browser.Page) []linkItem {
	if p == nil {
		return nil
	}
	var out []linkItem
	for i, l := range p.Lines {
		for _, lk := range l.Links {
			out = append(out, linkItem{
				Number: len(out) + 1,
				Text:   lk.Text,
				Href:   lk.Href,
				Line:   i,
				Col:    lk.Col,
			})
		}
	}
	return out
}

// fieldItem is one input field of a page, numbered from 1 in page order.
type fieldItem struct {
	Number int
	Label  string
	Type   string
	Value  string
	Line   int
	Index  int // index into page.Fields
}

// pageFields numbers the fields of a page. A password never shows its value:
// the list may be read aloud and copied, and the value is not the reader's to
// see again (Martin, 05.12.).
func pageFields(p *browser.Page) []fieldItem {
	if p == nil {
		return nil
	}
	out := make([]fieldItem, 0, len(p.Fields))
	for i, f := range p.Fields {
		value := f.Value
		switch f.Type {
		case "password":
			if value == "" {
				value = "(empty)"
			} else {
				value = "(set)"
			}
		case "checkbox", "radio":
			if value == "" {
				value = "(off)"
			}
		}
		label := f.Label
		if label == "" {
			label = f.Name
		}
		out = append(out, fieldItem{
			Number: i + 1,
			Label:  label,
			Type:   f.Type,
			Value:  value,
			Line:   f.Line,
			Index:  i,
		})
	}
	return out
}

// listJump is a list page (:linklist, :fields) that knows where each of its rows
// came from, so Enter leads back to that line of the page instead of following
// a link (Martin, 05.12.).
type listJump struct {
	page    *browser.Page
	from    *browser.Page
	targets []int // source line per row, -1 for no target
	what    string
}

// showLinks lists the links of the open page with their numbers.
func (a *app) showLinks() {
	links := pageLinks(a.page)
	if len(links) == 0 {
		a.msg = "no links on this page"
		return
	}
	items := make([]browser.ListItem, 0, len(links))
	targets := make([]int, 0, len(links))
	for _, lk := range links {
		text := lk.Text
		if strings.TrimSpace(text) == "" {
			text = "(no text)"
		}
		items = append(items, browser.ListItem{
			Text: fmt.Sprintf("%d  %s  ->  %s", lk.Number, clipText(text, 40), clipText(lk.Href, 60)),
		})
		targets = append(targets, lk.Line)
	}
	a.openListPage("Links", items, targets, "link")
}

// showFields lists the fields of the open page with their numbers.
func (a *app) showFields() {
	fields := pageFields(a.page)
	if len(fields) == 0 {
		a.msg = "no fields on this page"
		return
	}
	items := make([]browser.ListItem, 0, len(fields))
	targets := make([]int, 0, len(fields))
	for _, f := range fields {
		text := fmt.Sprintf("%d  %s, %s", f.Number, clipText(f.Label, 40), f.Type)
		if f.Value != "" {
			text += ", " + clipText(f.Value, 30)
		}
		items = append(items, browser.ListItem{Text: text})
		targets = append(targets, f.Line)
	}
	a.openListPage("Fields", items, targets, "field")
}

// openListPage puts the list in front and remembers where its rows lead.
func (a *app) openListPage(title string, items []browser.ListItem, targets []int, what string) {
	from := a.page
	a.pushHist(entry{page: a.page, row: a.view.CursorRow})
	a.fwd = nil
	a.setPage(browser.ListPage(title, items))
	a.listJump = &listJump{page: a.page, from: from, targets: targets, what: what}
	a.view.CursorRow = 0
	a.view.EnsureBounds()
	a.msg = fmt.Sprintf("%d %s, Enter jumps, B comes back", len(items), title)
}

// listEnter is Enter on a list page: it leads to the line the entry came from.
func (a *app) listEnter() bool {
	if a.listJump == nil || a.page != a.listJump.page {
		return false
	}
	row := a.view.CursorRow
	if row < 0 || row >= len(a.listJump.targets) {
		return true
	}
	line := a.listJump.targets[row]
	what := a.listJump.what
	from := a.listJump.from
	a.setPage(from)
	a.listJump = nil
	if line >= 0 && line < len(a.page.Lines) {
		a.view.CursorRow = line
		a.view.EnsureBounds()
		a.msg = fmt.Sprintf("%s %d, line %d", what, row+1, line+1)
	}
	return true
}
