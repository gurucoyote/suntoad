package keymap

import (
	"errors"
	"testing"
)

func TestDispatchSingleKeyRunsCommand(t *testing.T) {
	km := New()
	km.AddMode(ModeNormal)
	ran := 0
	km.Bind(ModeNormal, Rune('x'), func(int) (bool, error) { ran++; return false, nil })

	d := NewDispatcher(km)
	res, err := d.Feed(Rune('x'))
	if err != nil {
		t.Fatalf("Feed() error = %v, want nil", err)
	}
	if res != ResultHandled {
		t.Fatalf("Feed() result = %v, want ResultHandled", res)
	}
	if ran != 1 {
		t.Fatalf("command ran %d times, want 1", ran)
	}
}

func TestDispatchSequenceRunsOnSecondKey(t *testing.T) {
	km := New()
	km.AddMode(ModeNormal)
	ran := 0
	km.Add(ModeNormal, []Key{Rune('d'), Rune('d')}, func(int) (bool, error) { ran++; return false, nil })

	d := NewDispatcher(km)
	res, err := d.Feed(Rune('d'))
	if err != nil {
		t.Fatalf("first Feed() error = %v", err)
	}
	if res != ResultWaiting {
		t.Fatalf("first Feed() result = %v, want ResultWaiting", res)
	}
	if ran != 0 {
		t.Fatalf("command ran on the first key, want 0 runs")
	}

	res, err = d.Feed(Rune('d'))
	if err != nil {
		t.Fatalf("second Feed() error = %v", err)
	}
	if res != ResultHandled {
		t.Fatalf("second Feed() result = %v, want ResultHandled", res)
	}
	if ran != 1 {
		t.Fatalf("command ran %d times, want 1", ran)
	}
}

func TestDispatchInnerNodeWaits(t *testing.T) {
	km := New()
	km.AddMode(ModeNormal)
	ran := 0
	km.Add(ModeNormal, []Key{Rune('g'), Rune('g')}, func(int) (bool, error) { ran++; return false, nil })

	d := NewDispatcher(km)
	res, err := d.Feed(Rune('g'))
	if err != nil {
		t.Fatalf("Feed() error = %v", err)
	}
	if res != ResultWaiting {
		t.Fatalf("Feed() on inner node = %v, want ResultWaiting", res)
	}
	if ran != 0 {
		t.Fatalf("inner node without command must not run anything, ran=%d", ran)
	}
}

func TestDispatchUnknownKeyIsUnhandled(t *testing.T) {
	km := New()
	km.AddMode(ModeNormal)

	d := NewDispatcher(km)
	res, err := d.Feed(Rune('z'))
	if err != nil {
		t.Fatalf("Feed() error = %v, want nil", err)
	}
	if res != ResultUnhandled {
		t.Fatalf("Feed() on unknown key = %v, want ResultUnhandled", res)
	}
}

func TestSetModeSwitchesTable(t *testing.T) {
	km := New()
	km.AddMode(ModeNormal)
	km.AddMode(ModeInsert)
	normal, insert := 0, 0
	km.Bind(ModeNormal, Rune('x'), func(int) (bool, error) { normal++; return false, nil })
	km.Bind(ModeInsert, Rune('x'), func(int) (bool, error) { insert++; return false, nil })
	km.Add(ModeNormal, []Key{Rune('d'), Rune('d')}, func(int) (bool, error) { normal++; return false, nil })

	d := NewDispatcher(km)
	d.SetMode(ModeInsert)
	if d.Mode() != ModeInsert {
		t.Fatalf("Mode() = %v, want ModeInsert", d.Mode())
	}
	if res, _ := d.Feed(Rune('x')); res != ResultHandled {
		t.Fatalf("insert Feed(x) = %v, want ResultHandled", res)
	}
	if insert != 1 || normal != 0 {
		t.Fatalf("insert table not used: insert=%d normal=%d", insert, normal)
	}

	// SetMode must discard any pending state.
	d.SetMode(ModeNormal)
	if res, _ := d.Feed(Rune('d')); res != ResultWaiting {
		t.Fatalf("normal Feed(d) = %v, want ResultWaiting", res)
	}
	d.SetMode(ModeInsert)
	if res, _ := d.Feed(Rune('d')); res != ResultUnhandled {
		t.Fatalf("pending state survived SetMode: %v", res)
	}
}

func TestCommandMayRequestMore(t *testing.T) {
	km := New()
	km.AddMode(ModeNormal)
	sel, dd := 0, 0
	// d immediately starts a selection that asks to keep waiting for a second d.
	km.Bind(ModeNormal, Rune('d'), func(int) (bool, error) { sel++; return true, nil })
	km.Add(ModeNormal, []Key{Rune('d'), Rune('d')}, func(int) (bool, error) { dd++; return false, nil })

	d := NewDispatcher(km)
	res, err := d.Feed(Rune('d'))
	if err != nil {
		t.Fatalf("Feed() error = %v", err)
	}
	if res != ResultWaiting {
		t.Fatalf("Feed() with waitMore=true = %v, want ResultWaiting", res)
	}
	if sel != 1 {
		t.Fatalf("selection command ran %d times, want 1", sel)
	}

	res, err = d.Feed(Rune('d'))
	if err != nil {
		t.Fatalf("second Feed() error = %v", err)
	}
	if res != ResultHandled || dd != 1 {
		t.Fatalf("second Feed() = %v dd=%d, want ResultHandled with dd=1", res, dd)
	}
}

func TestCommandImmediateWhenReady(t *testing.T) {
	km := New()
	km.AddMode(ModeNormal)
	sel, dd := 0, 0
	// Selection is already present, so the command does not wait.
	km.Bind(ModeNormal, Rune('d'), func(int) (bool, error) { sel++; return false, nil })
	km.Add(ModeNormal, []Key{Rune('d'), Rune('d')}, func(int) (bool, error) { dd++; return false, nil })

	d := NewDispatcher(km)
	res, err := d.Feed(Rune('d'))
	if err != nil {
		t.Fatalf("Feed() error = %v", err)
	}
	if res != ResultHandled {
		t.Fatalf("Feed() with waitMore=false = %v, want ResultHandled", res)
	}
	if sel != 1 {
		t.Fatalf("selection command ran %d times, want 1", sel)
	}

	// Pending state must be closed: a second d starts over and runs the
	// selection again instead of completing the dd sequence.
	res, err = d.Feed(Rune('d'))
	if err != nil {
		t.Fatalf("second Feed() error = %v", err)
	}
	if res != ResultHandled || sel != 2 || dd != 0 {
		t.Fatalf("pending state not closed: res=%v sel=%d dd=%d", res, sel, dd)
	}
}

func TestUnmatchedKeyCancelsAndRedelivers(t *testing.T) {
	km := New()
	km.AddMode(ModeNormal)
	dd := 0
	x := 0
	km.Add(ModeNormal, []Key{Rune('d'), Rune('d')}, func(int) (bool, error) { dd++; return false, nil })
	km.Bind(ModeNormal, Rune('x'), func(int) (bool, error) { x++; return false, nil })

	d := NewDispatcher(km)
	if res, _ := d.Feed(Rune('d')); res != ResultWaiting {
		t.Fatalf("Feed(d) = %v, want ResultWaiting", res)
	}
	res, err := d.Feed(Rune('x'))
	if err != nil {
		t.Fatalf("redelivered Feed() error = %v", err)
	}
	if res != ResultHandled {
		t.Fatalf("redelivered Feed() = %v, want ResultHandled", res)
	}
	if x != 1 {
		t.Fatalf("root x command ran %d times, want 1 (redeliver)", x)
	}
	if dd != 0 {
		t.Fatalf("dd command ran %d times, want 0", dd)
	}
}

func TestEscapeCancelsPending(t *testing.T) {
	km := New()
	km.AddMode(ModeNormal)
	dd := 0
	km.Add(ModeNormal, []Key{Rune('d'), Rune('d')}, func(int) (bool, error) { dd++; return false, nil })

	d := NewDispatcher(km)
	if res, _ := d.Feed(Rune('d')); res != ResultWaiting {
		t.Fatalf("Feed(d) = %v, want ResultWaiting", res)
	}
	res, err := d.Feed(KeyOf(KeyEsc))
	if err != nil {
		t.Fatalf("Feed(Esc) error = %v", err)
	}
	if res != ResultCancelled {
		t.Fatalf("Feed(Esc) with pending = %v, want ResultCancelled", res)
	}

	// Pending state must be closed: a single d opens a fresh state.
	if res, _ := d.Feed(Rune('d')); res != ResultWaiting {
		t.Fatalf("Feed(d) after cancel = %v, want ResultWaiting", res)
	}
	if dd != 0 {
		t.Fatalf("dd command ran %d times, want 0", dd)
	}

	// Esc with nothing pending is unhandled.
	d.Reset()
	if res, _ := d.Feed(KeyOf(KeyEsc)); res != ResultUnhandled {
		t.Fatalf("Feed(Esc) without pending = %v, want ResultUnhandled", res)
	}
}

func TestResetClearsPending(t *testing.T) {
	km := New()
	km.AddMode(ModeNormal)
	dd := 0
	km.Add(ModeNormal, []Key{Rune('d'), Rune('d')}, func(int) (bool, error) { dd++; return false, nil })

	d := NewDispatcher(km)
	if res, _ := d.Feed(Rune('d')); res != ResultWaiting {
		t.Fatalf("Feed(d) = %v, want ResultWaiting", res)
	}
	d.Reset()
	if res, _ := d.Feed(Rune('d')); res != ResultWaiting {
		t.Fatalf("Feed(d) after Reset = %v, want ResultWaiting", res)
	}
	if dd != 0 {
		t.Fatalf("Reset did not clear pending state, dd ran %d times", dd)
	}
}

func TestCommandErrorIsReturned(t *testing.T) {
	km := New()
	km.AddMode(ModeNormal)
	want := errors.New("boom")
	km.Bind(ModeNormal, Rune('x'), func(int) (bool, error) { return false, want })

	d := NewDispatcher(km)
	res, err := d.Feed(Rune('x'))
	if !errors.Is(err, want) {
		t.Fatalf("Feed() error = %v, want %v", err, want)
	}
	if res != ResultHandled {
		t.Fatalf("Feed() result = %v, want ResultHandled together with the error", res)
	}
}

func TestCountIsOne(t *testing.T) {
	km := New()
	km.AddMode(ModeNormal)
	got := -1
	km.Bind(ModeNormal, Rune('x'), func(count int) (bool, error) { got = count; return false, nil })

	d := NewDispatcher(km)
	if _, err := d.Feed(Rune('x')); err != nil {
		t.Fatalf("Feed() error = %v", err)
	}
	if got != 1 {
		t.Fatalf("command count = %d, want 1", got)
	}
}
