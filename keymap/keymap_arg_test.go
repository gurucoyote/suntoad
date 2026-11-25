package keymap

import (
	"errors"
	"testing"
)

// argument commands: the form that f and t need, where the next key press is
// data rather than another lookup.

func TestBindArgRunsWithArgument(t *testing.T) {
	km := New()
	km.AddMode(ModeNormal)
	var got Key
	km.BindArg(ModeNormal, Rune('f'), func(arg Key) (Result, error) {
		got = arg
		return ResultHandled, nil
	})
	d := NewDispatcher(km)

	res, err := d.Feed(Rune('f'))
	if err != nil {
		t.Fatalf("feed f: %v", err)
	}
	if res != ResultWaiting {
		t.Fatalf("f returned %v, want ResultWaiting", res)
	}

	res, err = d.Feed(Rune('o'))
	if err != nil {
		t.Fatalf("feed o: %v", err)
	}
	if res != ResultHandled {
		t.Fatalf("argument returned %v, want ResultHandled", res)
	}
	if got != Rune('o') {
		t.Fatalf("command saw %+v, want rune o", got)
	}
}

func TestBindArgEscCancelsWithoutCalling(t *testing.T) {
	km := New()
	km.AddMode(ModeNormal)
	called := false
	km.BindArg(ModeNormal, Rune('f'), func(Key) (Result, error) {
		called = true
		return ResultHandled, nil
	})
	d := NewDispatcher(km)

	if res, _ := d.Feed(Rune('f')); res != ResultWaiting {
		t.Fatalf("f returned %v, want ResultWaiting", res)
	}
	res, err := d.Feed(KeyOf(KeyEsc))
	if err != nil {
		t.Fatalf("esc: %v", err)
	}
	if res != ResultCancelled {
		t.Fatalf("esc returned %v, want ResultCancelled", res)
	}
	if called {
		t.Fatal("Esc must cancel the argument state, not reach the command")
	}
	// The state is closed: a following key is looked up normally.
	if res, _ := d.Feed(Rune('f')); res != ResultWaiting {
		t.Fatalf("f after esc returned %v, want ResultWaiting", res)
	}
}

func TestBindArgRefusedArgumentClosesState(t *testing.T) {
	km := New()
	km.AddMode(ModeNormal)
	km.BindArg(ModeNormal, Rune('f'), func(arg Key) (Result, error) {
		if arg.Code != KeyRune {
			return ResultCancelled, nil
		}
		return ResultHandled, nil
	})
	d := NewDispatcher(km)

	if res, _ := d.Feed(Rune('f')); res != ResultWaiting {
		t.Fatalf("f returned %v, want ResultWaiting", res)
	}
	res, err := d.Feed(KeyOf(KeyEnter))
	if err != nil {
		t.Fatalf("enter: %v", err)
	}
	if res != ResultCancelled {
		t.Fatalf("refused argument returned %v, want ResultCancelled", res)
	}
	// Closed: the next key is a normal lookup again, not another argument.
	km.Bind(ModeNormal, Rune('x'), func(int) (bool, error) { return false, nil })
	if res, _ := d.Feed(Rune('x')); res != ResultHandled {
		t.Fatalf("x after a refused argument returned %v, want ResultHandled", res)
	}
}

func TestBindArgCanAskForAnotherKey(t *testing.T) {
	km := New()
	km.AddMode(ModeNormal)
	var seen []Key
	km.BindArg(ModeNormal, Rune('"'), func(arg Key) (Result, error) {
		seen = append(seen, arg)
		if len(seen) == 1 {
			return ResultWaiting, nil
		}
		return ResultHandled, nil
	})
	d := NewDispatcher(km)

	if res, _ := d.Feed(Rune('"')); res != ResultWaiting {
		t.Fatalf("quote returned %v, want ResultWaiting", res)
	}
	if res, _ := d.Feed(Rune('a')); res != ResultWaiting {
		t.Fatalf("first argument returned %v, want ResultWaiting", res)
	}
	if res, _ := d.Feed(Rune('p')); res != ResultHandled {
		t.Fatalf("second argument returned %v, want ResultHandled", res)
	}
	if len(seen) != 2 || seen[0] != Rune('a') || seen[1] != Rune('p') {
		t.Fatalf("command saw %v, want a then p", seen)
	}
}

func TestBindArgPassesErrorsThrough(t *testing.T) {
	km := New()
	km.AddMode(ModeNormal)
	want := errors.New("nothing found")
	km.BindArg(ModeNormal, Rune('f'), func(Key) (Result, error) {
		return ResultHandled, want
	})
	d := NewDispatcher(km)

	if res, _ := d.Feed(Rune('f')); res != ResultWaiting {
		t.Fatalf("f returned %v, want ResultWaiting", res)
	}
	res, err := d.Feed(Rune('z'))
	if !errors.Is(err, want) {
		t.Fatalf("err = %v, want %v", err, want)
	}
	if res != ResultHandled {
		t.Fatalf("result = %v, want ResultHandled", res)
	}
}

func TestBindArgResetClearsArgumentState(t *testing.T) {
	km := New()
	km.AddMode(ModeNormal)
	km.BindArg(ModeNormal, Rune('f'), func(Key) (Result, error) {
		return ResultHandled, nil
	})
	km.Bind(ModeNormal, Rune('f'), nil) // no effect on the argument command
	d := NewDispatcher(km)

	if res, _ := d.Feed(Rune('f')); res != ResultWaiting {
		t.Fatalf("f returned %v, want ResultWaiting", res)
	}
	d.Reset()
	km.Bind(ModeNormal, Rune('x'), func(int) (bool, error) { return false, nil })
	if res, _ := d.Feed(Rune('x')); res != ResultHandled {
		t.Fatalf("x after Reset returned %v, want ResultHandled", res)
	}
}

func TestSetModeClearsArgumentState(t *testing.T) {
	km := New()
	km.AddMode(ModeNormal)
	km.AddMode(ModeInsert)
	km.BindArg(ModeNormal, Rune('f'), func(Key) (Result, error) {
		return ResultHandled, nil
	})
	d := NewDispatcher(km)

	if res, _ := d.Feed(Rune('f')); res != ResultWaiting {
		t.Fatalf("f returned %v, want ResultWaiting", res)
	}
	d.SetMode(ModeInsert)
	d.SetMode(ModeNormal)
	if res, _ := d.Feed(Rune('f')); res != ResultWaiting {
		t.Fatalf("f after a mode round trip returned %v, want ResultWaiting", res)
	}
}

// An argument command on a node wins over a plain command registered on the
// same node; the behaviour is pinned here so it cannot drift silently.
func TestArgumentCommandWinsOverPlainCommand(t *testing.T) {
	km := New()
	km.AddMode(ModeNormal)
	plainCalled := false
	km.Bind(ModeNormal, Rune('f'), func(int) (bool, error) {
		plainCalled = true
		return false, nil
	})
	km.BindArg(ModeNormal, Rune('f'), func(Key) (Result, error) {
		return ResultHandled, nil
	})
	km.Bind(ModeNormal, Rune('x'), func(int) (bool, error) { return false, nil })
	d := NewDispatcher(km)

	if res, _ := d.Feed(Rune('f')); res != ResultWaiting {
		t.Fatalf("f returned %v, want ResultWaiting", res)
	}
	if plainCalled {
		t.Fatal("the plain command must not run while an argument is expected")
	}
	if res, _ := d.Feed(Rune('x')); res != ResultHandled {
		t.Fatalf("argument returned %v, want ResultHandled", res)
	}
	// A following key is a normal lookup again.
	if res, _ := d.Feed(Rune('x')); res != ResultHandled {
		t.Fatalf("x after the argument returned %v, want ResultHandled", res)
	}
}

// Sequences keep working next to argument commands.
func TestSequencesSurviveArgumentBindings(t *testing.T) {
	km := New()
	km.AddMode(ModeNormal)
	ran := 0
	km.BindArg(ModeNormal, Rune('f'), func(Key) (Result, error) {
		return ResultHandled, nil
	})
	km.Add(ModeNormal, []Key{Rune('d'), Rune('d')}, func(int) (bool, error) {
		ran++
		return false, nil
	})
	d := NewDispatcher(km)

	if res, _ := d.Feed(Rune('d')); res != ResultWaiting {
		t.Fatalf("first d returned %v, want ResultWaiting", res)
	}
	if res, _ := d.Feed(Rune('d')); res != ResultHandled {
		t.Fatalf("second d returned %v, want ResultHandled", res)
	}
	if ran != 1 {
		t.Fatalf("dd ran %d times, want 1", ran)
	}
}

// --- AddArg: argument command at the end of a sequence ---

func TestAddArgRunsWithArgument(t *testing.T) {
	km := New()
	km.AddMode(ModeNormal)
	var got Key
	km.AddArg(ModeNormal, []Key{Rune('d'), Rune('i')}, func(arg Key) (Result, error) {
		got = arg
		return ResultHandled, nil
	})
	// Bind d so it opens a pending state.
	km.Bind(ModeNormal, Rune('d'), func(int) (bool, error) { return true, nil })
	d := NewDispatcher(km)

	// First d opens the pending state.
	if res, _ := d.Feed(Rune('d')); res != ResultWaiting {
		t.Fatalf("d returned %v, want ResultWaiting", res)
	}
	// Then i is the next key of the sequence.
	if res, _ := d.Feed(Rune('i')); res != ResultWaiting {
		t.Fatalf("i returned %v, want ResultWaiting", res)
	}
	// The argument key.
	res, err := d.Feed(Rune('w'))
	if err != nil {
		t.Fatalf("feed w: %v", err)
	}
	if res != ResultHandled {
		t.Fatalf("argument returned %v, want ResultHandled", res)
	}
	if got != Rune('w') {
		t.Fatalf("command saw %+v, want rune w", got)
	}
}

func TestAddArgEscCancels(t *testing.T) {
	km := New()
	km.AddMode(ModeNormal)
	called := false
	km.AddArg(ModeNormal, []Key{Rune('d'), Rune('i')}, func(Key) (Result, error) {
		called = true
		return ResultHandled, nil
	})
	km.Bind(ModeNormal, Rune('d'), func(int) (bool, error) { return true, nil })
	d := NewDispatcher(km)

	feedAll(t, d, Rune('d'), Rune('i'))
	res, err := d.Feed(KeyOf(KeyEsc))
	if err != nil {
		t.Fatalf("esc: %v", err)
	}
	if res != ResultCancelled {
		t.Fatalf("esc returned %v, want ResultCancelled", res)
	}
	if called {
		t.Fatal("Esc must cancel the argument state, not reach the command")
	}
}

func TestAddArgRefusedArgumentClosesState(t *testing.T) {
	km := New()
	km.AddMode(ModeNormal)
	km.AddArg(ModeNormal, []Key{Rune('d'), Rune('i')}, func(arg Key) (Result, error) {
		if arg.Code != KeyRune {
			return ResultCancelled, nil
		}
		return ResultHandled, nil
	})
	km.Bind(ModeNormal, Rune('d'), func(int) (bool, error) { return true, nil })
	d := NewDispatcher(km)

	feedAll(t, d, Rune('d'), Rune('i'))
	res, err := d.Feed(KeyOf(KeyEnter))
	if err != nil {
		t.Fatalf("enter: %v", err)
	}
	if res != ResultCancelled {
		t.Fatalf("refused argument returned %v, want ResultCancelled", res)
	}
}

func TestAddArgCanNestUnderExistingPrefix(t *testing.T) {
	// dd already exists. diw should work alongside it.
	km := New()
	km.AddMode(ModeNormal)

	// d is a prefix (waitMore)
	km.Bind(ModeNormal, Rune('d'), func(int) (bool, error) { return true, nil })

	// dd still works
	ddRan := 0
	km.Add(ModeNormal, []Key{Rune('d'), Rune('d')}, func(int) (bool, error) {
		ddRan++
		return false, nil
	})

	// di works as argument prefix under the same d node
	var argGot Key
	km.AddArg(ModeNormal, []Key{Rune('d'), Rune('i')}, func(arg Key) (Result, error) {
		argGot = arg
		return ResultHandled, nil
	})

	d := NewDispatcher(km)

	// dd still works.
	feedAll(t, d, Rune('d'), Rune('d'))
	if ddRan != 1 {
		t.Fatalf("dd ran %d, want 1", ddRan)
	}

	// diw triggers the AddArg (w is the argument).
	feedAll(t, d, Rune('d'), Rune('i'), Rune('w'))
	if argGot != Rune('w') {
		t.Fatalf("diw argument = %+v, want w", argGot)
	}
}
