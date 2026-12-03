package main

import (
	"sync"
	"time"

	"github.com/gdamore/tcell/v2"
)

// Ctrl+Enter has no key code of its own: a terminal either sends a plain Enter
// (and the modifier is lost) or, when modifyOtherKeys or the kitty protocol is
// on, an escape sequence. tcell knows neither form for Enter, so the sequence
// arrives as ordinary runes - "&#91;13;5u" (kitty/CSI-u) or "&#91;27;5;13~"
// (xterm modifyOtherKeys). This filter holds a rune burst that starts with '['
// for a few milliseconds and turns the whole sequence into one Ctrl+Enter.
//
// A lone '[' is passed on when the burst does not match, only a little later:
// 40 ms is shorter than a keystroke, so typing '[' feels unchanged.
//
// Tested with the bytes a terminal sends (see ctrlenter_test.go); whether a
// terminal sends them at all is the terminal's business and is asked for with
// modifyOtherKeys level 1 in ttyctl.go.
var ctrlEnterForms = []string{"[13;5u", "[27;5;13~"}

// ctrlEnterFilter turns the rune burst into one key event.
type ctrlEnterFilter struct {
	mu      sync.Mutex
	pending []*tcell.EventKey
	timer   *time.Timer
	out     chan<- tcell.Event
}

func newCtrlEnterFilter(out chan<- tcell.Event) *ctrlEnterFilter {
	return &ctrlEnterFilter{out: out}
}

// feed takes one event and reports the events to forward, in order.
func (f *ctrlEnterFilter) feed(ev tcell.Event) []tcell.Event {
	f.mu.Lock()
	defer f.mu.Unlock()
	k, ok := ev.(*tcell.EventKey)
	if !ok {
		return append(f.flushLocked(), ev)
	}
	if len(f.pending) == 0 {
		if k.Key() == tcell.KeyRune && k.Rune() == '[' {
			f.pending = append(f.pending, k)
			if f.timer != nil {
				f.timer.Stop()
			}
			f.timer = time.AfterFunc(40*time.Millisecond, f.expire)
			return nil
		}
		return []tcell.Event{ev}
	}
	f.pending = append(f.pending, k)
	seq := burstRunes(f.pending)
	for _, form := range ctrlEnterForms {
		if seq == form {
			f.clearLocked()
			return []tcell.Event{tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModCtrl)}
		}
	}
	if isPrefix(seq) {
		return nil
	}
	return f.flushLocked()
}

// expire hands a lone '[' on when the burst never became a key.
func (f *ctrlEnterFilter) expire() {
	f.mu.Lock()
	out := f.flushLocked()
	f.mu.Unlock()
	for _, e := range out {
		f.out <- e
	}
}

func (f *ctrlEnterFilter) flushLocked() []tcell.Event {
	out := make([]tcell.Event, 0, len(f.pending))
	for _, k := range f.pending {
		out = append(out, k)
	}
	f.clearLocked()
	return out
}

func (f *ctrlEnterFilter) clearLocked() {
	if f.timer != nil {
		f.timer.Stop()
		f.timer = nil
	}
	f.pending = nil
}

// burstRunes is the text of the runes collected so far.
func burstRunes(evs []*tcell.EventKey) string {
	out := make([]rune, 0, len(evs))
	for _, k := range evs {
		if k.Key() != tcell.KeyRune {
			return ""
		}
		out = append(out, k.Rune())
	}
	return string(out)
}

// isPrefix says the burst may still become a Ctrl+Enter.
func isPrefix(seq string) bool {
	for _, form := range ctrlEnterForms {
		if len(seq) < len(form) && form[:len(seq)] == seq {
			return true
		}
	}
	return false
}
