package main

import (
	"testing"

	"github.com/gdamore/tcell/v2"
)

func runesOf(s string) []*tcell.EventKey {
	out := make([]*tcell.EventKey, 0, len(s))
	for _, r := range s {
		out = append(out, tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone))
	}
	return out
}

// TestCtrlEnterSequenceBecomesOneKey: both encodings a terminal uses for
// Ctrl+Enter arrive as runes; the filter must return one key and no runes.
func TestCtrlEnterSequenceBecomesOneKey(t *testing.T) {
	for _, form := range []string{"[13;5u", "[27;5;13~"} {
		f := newCtrlEnterFilter(make(chan tcell.Event, 8))
		var got []tcell.Event
		for _, ev := range runesOf(form) {
			got = append(got, f.feed(ev)...)
		}
		if len(got) != 1 {
			t.Fatalf("%s: %d Ereignisse, erwartet 1", form, len(got))
		}
		k, ok := got[0].(*tcell.EventKey)
		if !ok || k.Key() != tcell.KeyEnter || k.Modifiers()&tcell.ModCtrl == 0 {
			t.Fatalf("%s: %#v, erwartet Enter mit Strg", form, got[0])
		}
	}
}

// TestLoneBracketComesThrough: a typed '[' is held only until the burst is
// known not to be a key, then it arrives as typed.
func TestLoneBracketComesThrough(t *testing.T) {
	f := newCtrlEnterFilter(make(chan tcell.Event, 8))
	if out := f.feed(runesOf("[")[0]); len(out) != 0 {
		t.Fatalf("'[' sofort durchgereicht: %d", len(out))
	}
	out := f.feed(tcell.NewEventKey(tcell.KeyRune, 'a', tcell.ModNone))
	if len(out) != 2 {
		t.Fatalf("%d Ereignisse, erwartet 2 ('[' und 'a')", len(out))
	}
	if k := out[0].(*tcell.EventKey); k.Rune() != '[' {
		t.Fatalf("erstes Zeichen %q", k.Rune())
	}
}

// TestOtherEventsFlushTheBurst: a resize or a key in the middle of a burst must
// not swallow what was typed.
func TestOtherEventsFlushTheBurst(t *testing.T) {
	f := newCtrlEnterFilter(make(chan tcell.Event, 8))
	f.feed(runesOf("[")[0])
	out := f.feed(tcell.NewEventResize(80, 24))
	if len(out) != 2 {
		t.Fatalf("%d Ereignisse, erwartet '[' und Resize", len(out))
	}
	if _, ok := out[1].(*tcell.EventResize); !ok {
		t.Fatalf("zweites Ereignis %T", out[1])
	}
}

// TestBracketTypingIsNotDelayed: '[' inside normal text must pass through with
// the rest of the text (prefix check, not "wait for 8 runes").
func TestBracketTypingIsNotDelayed(t *testing.T) {
	f := newCtrlEnterFilter(make(chan tcell.Event, 8))
	var got []tcell.Event
	for _, ev := range runesOf("[x]") {
		got = append(got, f.feed(ev)...)
	}
	if len(got) != 3 {
		t.Fatalf("%d Ereignisse, erwartet 3", len(got))
	}
}
