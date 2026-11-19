package nav

import "testing"

// sample is a document with every kind the index knows.
func sample() []Line {
	return []Line{
		{Heading: 1},      // 0
		{},                // 1 paragraph
		{Heading: 2},      // 2
		{},                // 3 paragraph
		{ListStart: true}, // 4 list item 1
		{},                // 5 list item 2
		{ListStart: true}, // 6 list item 1 of a second list
		{Links: 2},        // 7
		{Heading: 2},      // 8
		{Links: 1},        // 9
		{Field: true},     // 10
		{Heading: 3},      // 11
	}
}

func TestSeekForwardStopsBeforeTheEdge(t *testing.T) {
	ix := Build(sample())

	for _, tc := range []struct {
		from  int
		kind  Kind
		level int
		want  int
	}{
		{0, Heading, 0, 2},
		{2, Heading, 0, 8},
		{8, Heading, 0, 11},
		{11, Heading, 0, -1}, // end of document: nothing after the last heading
		{0, Heading, 1, -1},  // no other level-1 heading
		{2, Heading, 2, 8},
		{3, List, 0, 4},
		{4, List, 0, 6}, // the second list, not the second item of the first
		{6, List, 0, -1},
		{0, Link, 0, 7},
		{7, Link, 0, 9},
		{0, Field, 0, 10},
		{10, Field, 0, -1},
	} {
		got, ok := ix.Seek(tc.from, tc.kind, tc.level, 1)
		if tc.want < 0 {
			if ok {
				t.Errorf("from %d, next %v level %d: got line %d, want nothing", tc.from, tc.kind, tc.level, got)
			}
			continue
		}
		if !ok || got != tc.want {
			t.Errorf("from %d, next %v level %d: got %d (%v), want %d", tc.from, tc.kind, tc.level, got, ok, tc.want)
		}
	}
}

func TestSeekBackward(t *testing.T) {
	ix := Build(sample())
	for _, tc := range []struct {
		from  int
		kind  Kind
		level int
		want  int
	}{
		{11, Heading, 0, 8},
		{8, Heading, 0, 2},
		{2, Heading, 0, 0},
		{0, Heading, 0, -1},
		{11, Heading, 3, -1},
		{9, Link, 0, 7},
		{7, Link, 0, -1},
		{10, List, 0, 6},
	} {
		got, ok := ix.Seek(tc.from, tc.kind, tc.level, -1)
		if tc.want < 0 {
			if ok {
				t.Errorf("from %d, previous %v level %d: got line %d, want nothing", tc.from, tc.kind, tc.level, got)
			}
			continue
		}
		if !ok || got != tc.want {
			t.Errorf("from %d, previous %v level %d: got %d (%v), want %d", tc.from, tc.kind, tc.level, got, ok, tc.want)
		}
	}
}

// TestSeekNeverReturnsTheCurrentLine is the rule that makes a key repeatable:
// twice pressed is twice moved.
func TestSeekNeverReturnsTheCurrentLine(t *testing.T) {
	ix := Build([]Line{{Heading: 2}, {Heading: 2}, {Heading: 2}})
	line, ok := ix.Seek(0, Heading, 2, 1)
	if !ok || line != 1 {
		t.Fatalf("first seek: got %d (%v), want 1", line, ok)
	}
	line, ok = ix.Seek(line, Heading, 2, 1)
	if !ok || line != 2 {
		t.Fatalf("second seek: got %d (%v), want 2", line, ok)
	}
	if line, ok = ix.Seek(line, Heading, 2, 1); ok {
		t.Fatalf("third seek: got %d, want nothing", line)
	}
}

func TestCountsAndFirst(t *testing.T) {
	ix := Build(sample())
	if n := ix.Count(Heading); n != 4 {
		t.Errorf("headings: got %d, want 4", n)
	}
	if n := ix.Count(List); n != 2 {
		t.Errorf("lists: got %d, want 2", n)
	}
	if line, ok := ix.First(Heading, 1); !ok || line != 0 {
		t.Errorf("first level 1: got %d (%v), want 0", line, ok)
	}
	if line, ok := ix.First(Heading, 4); ok {
		t.Errorf("first level 4: got %d, want nothing", line)
	}
	if line, ok := ix.First(List, 0); !ok || line != 4 {
		t.Errorf("first list: got %d (%v), want 4", line, ok)
	}
}

// TestEmptyDocument keeps the caller free of special cases.
func TestEmptyDocument(t *testing.T) {
	ix := Build(nil)
	if ix.Len() != 0 {
		t.Errorf("empty index has %d entries", ix.Len())
	}
	if _, ok := ix.Seek(0, Heading, 0, 1); ok {
		t.Error("empty index found a heading")
	}
	if _, ok := ix.Seek(0, Heading, 0, -1); ok {
		t.Error("empty index found a heading backwards")
	}
}
