package browser

import (
	"strconv"
	"strings"

	"github.com/go-webengine/engine/dom"
	"github.com/go-webengine/engine/layout"

	"joshua/textlayer"
)

// buildLines turns a recorded paint stream into display lines: a blank line
// between blocks, headings marked with as many # as their level, links on the
// lines their rectangle covers, and a line for every form field right after
// the line that shows its label.
//
// It returns the lines and the fields with Line pointing at the line that
// shows them, which is what the keys act on.
func buildLines(t *textlayer.Doc, fields []Field, els map[*dom.Node]layout.Rect) ([]Line, []Field) {
	out := make([]Line, 0, len(t.Lines))
	// src maps each display line back to its line in the text layer; the
	// blank lines between blocks have none.
	src := make([]int, 0, len(t.Lines))
	lastBlock := -1
	lastRole := ""
	// lastItem is the list item that already carries a marker, so its
	// continuation lines stay unmarked while a nested item still gets one.
	var lastItem *dom.Node
	for i, l := range t.Lines {
		heading, role := 0, ""
		if l.Block >= 0 && l.Block < len(t.Blocks) {
			heading = t.Blocks[l.Block].Level
			role = t.Blocks[l.Block].Role
		}
		// A list begins where "li" follows something that is not "li": the
		// text layer names list items but has no block for the list itself
		// (measured: roles h1, p, li, th, td - no ul).
		listStart := role == "li" && lastRole != "li"
		lastRole = role
		text := l.Text
		if heading > 0 {
			text = strings.Repeat("#", heading) + " " + text
		}
		// A list item gets its marker here: measured 2026-11-19, an unordered
		// list and a Markdown "- item" both came out as bare text, so a reader
		// could not tell a list from a paragraph. An ordered list is different
		// - there the engine paints "5. " itself - so the marker is only added
		// when the line does not already start with it.
		if item := nearestItem(l.Node); item != nil && item != lastItem {
			lastItem = item
			if mark := listMarker(item, text); mark != "" {
				text = mark + text
			}
		}
		if lastBlock >= 0 && l.Block != lastBlock {
			out = append(out, Line{Field: -1})
			src = append(src, -1)
		}
		lastBlock = l.Block
		out = append(out, Line{Text: text, Heading: heading, ListStart: listStart, Field: -1})
		src = append(src, i)
	}

	for i := range t.Links {
		l := &t.Links[i]
		if l.Text == "" {
			continue // an image link has no text to put the cursor on
		}
		y0, y1 := l.Rect[1], l.Rect[3]
		for j := range out {
			if src[j] < 0 {
				continue
			}
			y := t.Lines[src[j]].Y
			if y < y0 || y > y1 {
				continue
			}
			col := strings.Index(out[j].Text, l.Text)
			if col < 0 {
				continue
			}
			out[j].Links = append(out[j].Links, LinkRef{
				Col:  len([]rune(out[j].Text[:col])),
				Text: l.Text,
				Href: l.Href,
			})
		}
	}

	// Where does each field belong? The first display line whose baseline is
	// inside the control's box; a field taller than a line (a textarea) takes
	// its first line, and a control on no line at all (an image button) takes
	// the line just above it.
	insertAfter := make([]int, len(fields))
	for i := range fields {
		f := &fields[i]
		r, ok := els[f.node]
		if !ok {
			insertAfter[i] = -1
			continue
		}
		best := -1
		for j := range out {
			if src[j] < 0 {
				continue
			}
			y := t.Lines[src[j]].Y
			if y >= r.Y && y <= r.Y+r.H {
				best = j
				break
			}
			if y <= r.Y {
				best = j
			}
		}
		insertAfter[i] = best
	}

	// Insert from the bottom up, so earlier indices stay valid.
	order := make([]int, len(fields))
	for i := range order {
		order[i] = i
	}
	// Ascending by anchor, and for two fields on the same anchor the left
	// one first: that is the reading order of a row with a field and a button.
	less := func(a, b int) bool {
		ia, ib := insertAfter[order[a]], insertAfter[order[b]]
		if ia != ib {
			return ia < ib
		}
		return fields[order[a]].node != nil && fields[order[b]].node != nil &&
			els[fields[order[a]].node].X < els[fields[order[b]].node].X
	}
	for a := 0; a < len(order); a++ {
		for b := a + 1; b < len(order); b++ {
			if less(b, a) {
				order[a], order[b] = order[b], order[a]
			}
		}
	}
	inserted := 0
	for _, i := range order {
		at := insertAfter[i]
		if at < 0 {
			continue
		}
		pos := at + 1 + inserted
		out = append(out, Line{Field: -1})
		copy(out[pos+1:], out[pos:])
		out[pos] = Line{Text: fieldText(fields[i]), Field: i}
		fields[i].Line = pos
		inserted++
	}
	return out, fields
}

// fieldText is how a field reads in the page: its label and its value, in one
// line a screen reader speaks as one.
func fieldText(f Field) string {
	v := strings.Join(strings.Fields(f.Value), " ")
	if f.Type == "password" {
		v = strings.Repeat("*", len([]rune(v)))
	}
	if v == "" {
		v = "(leer)"
	}
	switch f.Type {
	case "checkbox":
		return "[" + f.Label + ": " + v + "]"
	case "submit", "button":
		return "[" + f.Label + "]"
	}
	return "[" + f.Label + ": " + v + "]"
}

// listMarker is the sign in front of a list item: "• " for an unordered
// list, "1. " for an ordered one, two spaces more for every level of nesting.
//
// The numbering is counted in the tree, not taken from the paint; an
// <ol start="5"> keeps its start. When the line already begins with the
// marker (the engine paints ordered numbers), nothing is added.
func listMarker(item *dom.Node, text string) string {
	parent := item.Parent
	for parent != nil && parent.Tag != "ul" && parent.Tag != "ol" {
		parent = parent.Parent
	}
	if parent == nil {
		return ""
	}
	depth := 0
	for p := parent; p != nil; p = p.Parent {
		if p.Tag == "ul" || p.Tag == "ol" {
			depth++
		}
	}
	indent := strings.Repeat("  ", max(depth-1, 0))
	trimmed := strings.TrimLeft(text, " \t")
	if parent.Tag == "ul" {
		if strings.HasPrefix(trimmed, "•") {
			return indent // the engine painted the bullet, the depth still shows
		}
		return indent + "• "
	}
	number := 1
	if v := strings.TrimSpace(parent.Attr["start"]); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			number = n
		}
	}
	for _, c := range parent.Children {
		if c == item {
			break
		}
		if c.Type == dom.Element && c.Tag == "li" {
			number++
		}
	}
	if strings.HasPrefix(trimmed, strconv.Itoa(number)+".") {
		return indent // the engine painted the number, the depth still shows
	}
	return indent + strconv.Itoa(number) + ". "
}

// nearestItem is the innermost list item a line belongs to, or nil for a line
// outside any list.
func nearestItem(n *dom.Node) *dom.Node {
	for n != nil && n.Tag != "li" {
		n = n.Parent
	}
	return n
}
