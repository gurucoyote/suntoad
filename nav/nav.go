// Package nav is the jump index a reading view needs: where are the headings,
// where do lists start, where are links and form fields. It answers one
// question - "give me the next heading of level 2 below here" - and nothing
// else.
//
// It imports nothing but the standard library and knows no document type, so
// it can be copied into another viewer unchanged: the caller describes its
// lines once (Line), and the index does the rest. That is on purpose. The
// browser and vannevar want the same keys, and this is written to be lifted
// over rather than rewritten.
package nav

import "slices"

// Kind is what a line can be for the navigation keys.
type Kind int

const (
	Heading Kind = iota // a heading, Line.Level says which
	List                // the first line of a list
	Link                // a line that carries at least one link
	Field               // the line of a form field
)

// String names a kind the way the status bar says it.
func (k Kind) String() string {
	switch k {
	case Heading:
		return "Überschrift"
	case List:
		return "Liste"
	case Link:
		return "Link"
	case Field:
		return "Feld"
	}
	return "?"
}

// Line describes one line of the document, as the caller knows it. The zero
// value is an ordinary line of text.
type Line struct {
	Heading   int  // 1..6 for a heading, 0 otherwise
	ListStart bool // the first line of a list
	Links     int  // how many links the line carries
	Field     bool // the line shows a form field
}

// Entry is one jump target.
type Entry struct {
	Line  int  // index into the document's lines
	Kind  Kind // what it is
	Level int  // heading level, 0 for everything else
}

// Index is the sorted list of jump targets of one document.
type Index struct {
	entries []Entry
}

// Build makes the index from the lines, in order.
func Build(lines []Line) Index {
	var ix Index
	for i, l := range lines {
		if l.Heading > 0 {
			ix.entries = append(ix.entries, Entry{Line: i, Kind: Heading, Level: l.Heading})
		}
		if l.ListStart {
			ix.entries = append(ix.entries, Entry{Line: i, Kind: List})
		}
		if l.Links > 0 {
			ix.entries = append(ix.entries, Entry{Line: i, Kind: Link})
		}
		if l.Field {
			ix.entries = append(ix.entries, Entry{Line: i, Kind: Field})
		}
	}
	return ix
}

// Len is how many targets the index holds.
func (ix Index) Len() int { return len(ix.entries) }

// Count is how many targets of a kind the document has.
func (ix Index) Count(k Kind) int {
	n := 0
	for _, e := range ix.entries {
		if e.Kind == k {
			n++
		}
	}
	return n
}

// Entries returns the targets, for a caller that wants to draw them.
func (ix Index) Entries() []Entry { return ix.entries }

// Seek finds the next target of a kind after from (dir > 0) or before it
// (dir < 0). A level above zero narrows headings to that level; for every
// other kind the level is ignored. The line the cursor is on never counts as
// the next one, so pressing the key twice moves twice.
//
// The second result is false at the edge of the document: no wrapping, so a
// screen-reader style reading view says "no more" instead of jumping silently
// back to the top.
func (ix Index) Seek(from int, k Kind, level, dir int) (int, bool) {
	if dir == 0 {
		dir = 1
	}
	if dir > 0 {
		for _, e := range ix.entries {
			if e.Line <= from || e.Kind != k {
				continue
			}
			if k == Heading && level > 0 && e.Level != level {
				continue
			}
			return e.Line, true
		}
		return 0, false
	}
	for _, e := range slices.Backward(ix.entries) {

		if e.Line >= from || e.Kind != k {
			continue
		}
		if k == Heading && level > 0 && e.Level != level {
			continue
		}
		return e.Line, true
	}
	return 0, false
}

// First is the first target of a kind, for the jump into the content: the
// first heading, or the first paragraph when a document has none.
func (ix Index) First(k Kind, level int) (int, bool) {
	return ix.Seek(-1, k, level, 1)
}
