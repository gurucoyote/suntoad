package main

import (
	"strings"
	"testing"

	"github.com/gurucoyote/suntoad/internal/browser"
)

// probeLines builds a source page whose line i carries "zeile i" and lets one
// test put a term on chosen lines.
func probeLines(n int, hits map[int]string) []browser.Line {
	lines := make([]browser.Line, n)
	for i := range lines {
		lines[i] = browser.Line{Text: "zeile " + string(rune('a'+i)), Field: -1}
	}
	for i, text := range hits {
		lines[i].Text = text
	}
	return lines
}

// TestMatchLine: the three kinds, each with its own rule.
func TestMatchLine(t *testing.T) {
	if !matchLine("Kapitel Eins", "eins", searchLiteral) {
		t.Error("literal is not case-insensitive")
	}
	if matchLine("Kapitel Eins", "zwei", searchLiteral) {
		t.Error("literal found a word that is not there")
	}
	if !matchLine("Kapitel Eins", "(?i)^kapitel", searchRegex) {
		t.Error("regex did not match")
	}
	if !matchLine("probe.html liegt im Testdata", "prbehtml", searchFuzzy) {
		t.Error("fuzzy did not match the letters in order")
	}
	if matchLine("probe.html", "zzz", searchFuzzy) {
		t.Error("fuzzy found letters that are not there")
	}
}

// TestBuildFilterPageContext: a hit brings ctx lines on both sides, a second hit
// far away gets its own block behind an empty line, and every row knows its
// source line.
func TestBuildFilterPageContext(t *testing.T) {
	src := &browser.Page{Lines: probeLines(20, map[int]string{5: "Treffer hier", 15: "Treffer dort"})}
	state, hits := buildFilterPage(src, "Treffer", searchLiteral, 3)
	if hits != 2 {
		t.Fatalf("%d hits, want 2", hits)
	}
	if len(state.rows) != len(state.page.Lines) {
		t.Fatalf("rows %d and lines %d differ", len(state.rows), len(state.page.Lines))
	}
	// Line 0 is the heading, then 2..8 (hit 5 with 3 on each side).
	if state.rows[0] != -1 {
		t.Errorf("the heading points at source line %d", state.rows[0])
	}
	if state.rows[1] != 2 {
		t.Errorf("the first context line points at %d, want 2", state.rows[1])
	}
	// A gap between the blocks is an empty line with no source.
	gaps := 0
	for i, r := range state.rows {
		if r == -1 && i > 0 {
			gaps++
		}
	}
	if gaps != 1 {
		t.Errorf("%d gap rows, want 1", gaps)
	}
	// The hit line itself is in the page.
	found := false
	for _, l := range state.page.Lines {
		if strings.Contains(l.Text, "Treffer hier") {
			found = true
		}
	}
	if !found {
		t.Error("the hit line is missing from the filter page")
	}
}

// TestBuildFilterPageNoHit: no hit still gives a page that says so, and no
// selectable row.
func TestBuildFilterPageNoHit(t *testing.T) {
	src := &browser.Page{Lines: probeLines(5, nil)}
	state, hits := buildFilterPage(src, "nichts", searchLiteral, 3)
	if hits != 0 {
		t.Fatalf("%d hits, want 0", hits)
	}
	for _, r := range state.rows {
		if r >= 0 {
			t.Fatalf("a row points at source line %d although nothing matches", r)
		}
	}
}

// TestFilterEnterJumpsToTheSourceLine: Enter in the filter view goes back to the
// source page at the line the row points to.
func TestFilterEnterJumpsToTheSourceLine(t *testing.T) {
	a := newTestApp(t, probeLines(20, map[int]string{12: "Treffer hier"}))
	source := a.page
	a.showFilter("Treffer", searchLiteral)
	if !a.filterActive() {
		t.Fatal("the filter view is not in front")
	}
	if err := a.filterEnter(a.curCtx); err != nil {
		t.Fatal(err)
	}
	if a.page != source {
		t.Fatal("Enter did not return to the source page")
	}
	if a.view.CursorRow != 12 {
		t.Fatalf("the cursor sits on line %d, want 12", a.view.CursorRow)
	}
}

// TestFilterContextCanChangeWhileActive: + and - change the context of the view
// in front, and :fc sets it.
func TestFilterContextCanChangeWhileActive(t *testing.T) {
	a := newTestApp(t, probeLines(20, map[int]string{10: "Treffer"}))
	a.filterCtx = 3
	a.showFilter("Treffer", searchLiteral)
	before := len(a.page.Lines)
	a.changeFilterContext(2)
	if a.filter.ctx != 5 {
		t.Fatalf("context is %d after +, want 5", a.filter.ctx)
	}
	if len(a.page.Lines) <= before {
		t.Fatalf("the view did not grow: %d lines, was %d", len(a.page.Lines), before)
	}
	a.setFilterCtx(0)
	if a.filter.ctx != 0 {
		t.Fatalf(":fc 0 left %d", a.filter.ctx)
	}
	a.changeFilterContext(-5)
	if a.filter.ctx != 0 {
		t.Fatalf("the context went below zero: %d", a.filter.ctx)
	}
}

// TestSearchInFilterUsesTheSource: a search typed in the filter view runs on the
// source page, so a line that was filtered away is found.
func TestSearchInFilterUsesTheSource(t *testing.T) {
	a := newTestApp(t, probeLines(20, map[int]string{3: "eins", 17: "zwei"}))
	a.showFilter("eins", searchLiteral)
	if len(a.page.Lines) > 12 {
		t.Fatalf("the filter view shows too much: %d lines", len(a.page.Lines))
	}
	a.applyFilterTerm("zwei", searchLiteral)
	found := false
	for _, l := range a.page.Lines {
		if l.Text == "zwei" {
			found = true
		}
	}
	if !found {
		t.Fatal("the second term was not found in the source page")
	}
	if a.filter.src != a.hist[len(a.hist)-1].page {
		t.Fatal("the filter view lost its source page")
	}
}
