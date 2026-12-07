package main

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/gurucoyote/suntoad/internal/browser"
	"github.com/gurucoyote/suntoad/internal/ui/prompt"
)

// searchMode is how a term is compared with a line: as a word, as a regular
// expression, or letter by letter (fuzzy).
type searchMode int

const (
	searchLiteral searchMode = iota
	searchRegex
	searchFuzzy
)

func (m searchMode) name() string {
	switch m {
	case searchRegex:
		return "Regex"
	case searchFuzzy:
		return "fuzzy"
	}
	return "wörtlich"
}

// filterState is the filter view (:fv): the matching lines of a source page with
// a few lines around each hit, and where every row points in the source
// (suntoad-5ah.6).
type filterState struct {
	page *browser.Page
	src  *browser.Page
	// rows[i] is the source line of filter line i, -1 for a heading or a gap.
	rows []int
	term string
	mode searchMode
	ctx  int
	// firstHit is the filter line of the first match, for the cursor.
	firstHit int
}

// matchLine reports whether line matches term under mode.
func matchLine(line, term string, mode searchMode) bool {
	switch mode {
	case searchRegex:
		re, err := regexp.Compile(term)
		if err != nil {
			return false
		}
		return re.MatchString(line)
	case searchFuzzy:
		return fuzzySubsequence(line, term)
	}
	return strings.Contains(strings.ToLower(line), strings.ToLower(term))
}

// filterActive is true while the filter view is the page in front.
func (a *app) filterActive() bool {
	return a.filter != nil && a.page == a.filter.page
}

// buildFilterPage lays out the filter view for term over src: a heading, then
// each hit line with ctx lines around it, blocks separated by an empty line.
func buildFilterPage(src *browser.Page, term string, mode searchMode, ctx int) (*filterState, int) {
	lines := src.Lines
	hit := make([]bool, len(lines))
	hits := 0
	for i := range lines {
		if matchLine(lines[i].Text, term, mode) {
			hit[i] = true
			hits++
		}
	}
	items := make([]browser.ListItem, 0, hits*(2*ctx+1)+2)
	rows := make([]int, 0, cap(items))
	title := fmt.Sprintf("Filter %s: %s - %d Treffer, %d Zeilen Kontext", mode.name(), term, hits, ctx)
	items = append(items, browser.ListItem{Text: title})
	rows = append(rows, -1)
	firstHit := -1
	last := -2
	for i := range lines {
		if !hit[i] {
			continue
		}
		from := max(0, i-ctx)
		to := min(len(lines)-1, i+ctx)
		if last >= 0 && from > last+1 {
			items = append(items, browser.ListItem{Text: ""})
			rows = append(rows, -1)
		}
		for j := from; j <= to; j++ {
			if j <= last {
				continue
			}
			items = append(items, browser.ListItem{Text: lines[j].Text})
			rows = append(rows, j)
			if j == i && firstHit < 0 {
				firstHit = len(items) - 1
			}
			last = j
		}
	}
	if hits == 0 {
		items = append(items, browser.ListItem{Text: "(kein Treffer)"})
		rows = append(rows, -1)
	}
	page := browser.ListPage("Filter", items)
	return &filterState{page: page, src: src, rows: rows, term: term, mode: mode, ctx: ctx, firstHit: firstHit}, hits
}

// showFilter puts the filter view in front (:fv). The search runs on the source
// page, never on what is already filtered.
func (a *app) showFilter(term string, mode searchMode) {
	src := a.page
	if a.filterActive() {
		src = a.filter.src
	}
	if term == "" {
		term = a.view.LastSearch
		if term == "" {
			a.msg = "worin filtern? :fv <wort>"
			return
		}
	}
	state, hits := buildFilterPage(src, term, mode, a.filterCtx)
	if hits == 0 {
		a.msg = fmt.Sprintf("no match for %q in this page", term)
		return
	}
	a.pushHist(entry{page: a.page, row: a.view.CursorRow})
	a.fwd = nil
	a.setPage(state.page)
	a.filter = state
	if state.firstHit >= 0 {
		a.view.CursorRow = state.firstHit
		a.view.EnsureBounds()
	}
	a.msg = fmt.Sprintf("%d Treffer, %d Zeilen Kontext - Enter springt zur Zeile, + und - ändern den Kontext", hits, state.ctx)
}

// rebuildFilter lays the filter view out again, keeping the source line the
// cursor is on if it is still shown.
func (a *app) rebuildFilter() {
	f := a.filter
	if f == nil {
		return
	}
	onSource := -1
	if a.view.CursorRow >= 0 && a.view.CursorRow < len(f.rows) {
		onSource = f.rows[a.view.CursorRow]
	}
	state, hits := buildFilterPage(f.src, f.term, f.mode, f.ctx)
	// Replace the filter page in place: the history entry that leads back to
	// the source stays the same page pointer.
	a.page = state.page
	a.view.Lines = state.page.Runes()
	a.view.CursorRow = 0
	if onSource >= 0 {
		for i, r := range state.rows {
			if r == onSource {
				a.view.CursorRow = i
				break
			}
		}
	}
	a.view.EnsureBounds()
	a.filter = state
	a.msg = fmt.Sprintf("%d Treffer, %d Zeilen Kontext", hits, state.ctx)
}

// changeFilterContext widens or narrows the context of the filter view (+ and -
// while it is in front).
func (a *app) changeFilterContext(delta int) {
	if !a.filterActive() {
		a.msg = "+ and - change the context in the filter view (:fv)"
		return
	}
	next := min(max(a.filter.ctx+delta, 0), 20)
	a.filterCtx = next
	a.filter.ctx = next
	a.rebuildFilter()
}

// setFilterCtx sets how many lines around each hit the filter view shows (:fc).
func (a *app) setFilterCtx(n int) {
	n = min(max(n, 0), 20)
	a.filterCtx = n
	if a.filterActive() {
		a.filter.ctx = n
		a.rebuildFilter()
		return
	}
	a.msg = fmt.Sprintf("Kontext: %d Zeilen (gilt für das nächste :fv)", n)
}

// filterEnter is Enter in the filter view: back to the source page, at the line
// the row points to.
func (a *app) filterEnter(ctx context.Context) error {
	f := a.filter
	target := -1
	if a.view.CursorRow >= 0 && a.view.CursorRow < len(f.rows) {
		target = f.rows[a.view.CursorRow]
	}
	if target < 0 {
		a.msg = "this line is not a match"
		return nil
	}
	src := f.src
	a.filter = nil
	// The source page is the one the filter was opened from.
	if n := len(a.hist); n > 0 && a.hist[n-1].page == src {
		if err := a.back(ctx); err != nil {
			return err
		}
		a.view.CursorRow = min(target, len(a.view.Lines)-1)
		a.view.EnsureBounds()
		return nil
	}
	a.setPage(src)
	a.view.CursorRow = min(target, len(a.view.Lines)-1)
	a.view.EnsureBounds()
	return nil
}

// promptKindFor is the input line for a search: the prefix says which kind of
// search the visitor is typing into.
func promptKindFor(dir int, mode searchMode) (prompt.Kind, string) {
	if dir < 0 {
		switch mode {
		case searchRegex:
			return prompt.PromptSearchBackward, "|"
		case searchFuzzy:
			return prompt.PromptSearchBackward, "fZ "
		}
		return prompt.PromptSearchBackward, "?"
	}
	switch mode {
	case searchRegex:
		return prompt.PromptSearchForward, "\\"
	case searchFuzzy:
		return prompt.PromptSearchForward, "fz "
	}
	return prompt.PromptSearchForward, "/"
}

// searchInFilter runs a new search inside the filter view on the source page and
// rebuilds the view, so a hit that was filtered away is found too.
func (a *app) searchInFilter(dir int, mode searchMode) {
	kind, prefix := promptKindFor(dir, mode)
	term, ok := a.ask(kind, prefix, a.searchHist)
	if !ok || term == "" {
		return
	}
	a.searchHist = append(a.searchHist, term)
	a.applyFilterTerm(term, mode)
}

// applyFilterTerm rebuilds the filter view for a new term, still on the source
// page.
func (a *app) applyFilterTerm(term string, mode searchMode) {
	f := a.filter
	if f == nil {
		return
	}
	state, hits := buildFilterPage(f.src, term, mode, f.ctx)
	if hits == 0 {
		a.msg = fmt.Sprintf("no match for %q in der Quelldatei", term)
		return
	}
	a.page = state.page
	a.view.Lines = state.page.Runes()
	a.view.CursorRow = max(state.firstHit, 0)
	a.view.EnsureBounds()
	a.filter = state
	a.msg = fmt.Sprintf("%d Treffer für %q in der Quelldatei, %d Zeilen Kontext", hits, term, state.ctx)
}
