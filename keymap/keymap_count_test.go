package keymap

import "testing"

// countDigitKeys lists the keys '0' to '9', the digits a repeat count is built
// from.
func countDigitKeys() []Key {
	keys := make([]Key, 0, 10)
	for r := '0'; r <= '9'; r++ {
		keys = append(keys, Rune(r))
	}
	return keys
}

// newCountKeymap registers the digits and binds s to a recording command, so a
// test can read back the counts the dispatcher handed over.
func newCountKeymap() (*Keymap, *[]int) {
	km := New()
	km.SetCountDigits(countDigitKeys()...)
	got := &[]int{}
	km.Bind(ModeNormal, Rune('s'), func(count int) (bool, error) {
		*got = append(*got, count)
		return false, nil
	})
	return km, got
}

func feedAll(t *testing.T, d *Dispatcher, keys ...Key) {
	t.Helper()
	for _, k := range keys {
		if _, err := d.Feed(k); err != nil {
			t.Fatalf("Feed(%v): %v", k, err)
		}
	}
}

func TestCountWithoutDigitsIsOne(t *testing.T) {
	km, got := newCountKeymap()
	d := NewDispatcher(km)
	feedAll(t, d, Rune('s'))
	want := []int{1}
	if len(*got) != 1 || (*got)[0] != want[0] {
		t.Fatalf("counts = %v, want %v", *got, want)
	}
}

func TestCountDigitReachesTheCommand(t *testing.T) {
	km, got := newCountKeymap()
	d := NewDispatcher(km)
	feedAll(t, d, Rune('3'), Rune('s'))
	if len(*got) != 1 || (*got)[0] != 3 {
		t.Fatalf("counts = %v, want [3]", *got)
	}
}

func TestCountAccumulatesSeveralDigits(t *testing.T) {
	km, got := newCountKeymap()
	d := NewDispatcher(km)
	feedAll(t, d, Rune('1'), Rune('2'), Rune('s'))
	if len(*got) != 1 || (*got)[0] != 12 {
		t.Fatalf("counts = %v, want [12]", *got)
	}
}

func TestCountZeroExtendsACount(t *testing.T) {
	km, got := newCountKeymap()
	d := NewDispatcher(km)
	feedAll(t, d, Rune('1'), Rune('0'), Rune('s'))
	if len(*got) != 1 || (*got)[0] != 10 {
		t.Fatalf("counts = %v, want [10]", *got)
	}
}

func TestLeadingZeroIsNotACount(t *testing.T) {
	km, got := newCountKeymap()
	hits := 0
	km.Bind(ModeNormal, Rune('0'), func(int) (bool, error) {
		hits++
		return false, nil
	})
	d := NewDispatcher(km)
	// A leading zero belongs to the caller's own binding...
	feedAll(t, d, Rune('0'))
	if hits != 1 {
		t.Fatalf("binding for zero ran %d times, want 1", hits)
	}
	// ...and does not start a count for what follows.
	feedAll(t, d, Rune('0'), Rune('s'))
	if len(*got) != 1 || (*got)[0] != 1 {
		t.Fatalf("counts = %v, want [1]", *got)
	}
}

func TestCountSurvivesAnIntermediateNode(t *testing.T) {
	km, got := newCountKeymap()
	km.Add(ModeNormal, []Key{Rune('g'), Rune('g')}, func(count int) (bool, error) {
		*got = append(*got, count)
		return false, nil
	})
	d := NewDispatcher(km)
	feedAll(t, d, Rune('2'), Rune('g'), Rune('g'))
	if len(*got) != 1 || (*got)[0] != 2 {
		t.Fatalf("counts = %v, want [2]", *got)
	}
}

func TestCountSurvivesACommandThatKeepsTheNode(t *testing.T) {
	// The shape of "dd": the first d runs a command that keeps the node open,
	// the second d completes the sequence. "3dd" must reach the second one with
	// the count still intact.
	km, got := newCountKeymap()
	pref := &[]int{}
	km.Bind(ModeNormal, Rune('d'), func(count int) (bool, error) {
		*pref = append(*pref, count)
		return true, nil
	})
	km.Add(ModeNormal, []Key{Rune('d'), Rune('d')}, func(count int) (bool, error) {
		*got = append(*got, count)
		return false, nil
	})
	d := NewDispatcher(km)
	feedAll(t, d, Rune('3'), Rune('d'), Rune('d'))
	if len(*pref) != 1 || (*pref)[0] != 3 {
		t.Fatalf("prefix counts = %v, want [3]", *pref)
	}
	if len(*got) != 1 || (*got)[0] != 3 {
		t.Fatalf("counts = %v, want [3]", *got)
	}
}

func TestCountClearedAfterACommand(t *testing.T) {
	km, got := newCountKeymap()
	d := NewDispatcher(km)
	feedAll(t, d, Rune('3'), Rune('s'), Rune('s'))
	if len(*got) != 2 || (*got)[0] != 3 || (*got)[1] != 1 {
		t.Fatalf("counts = %v, want [3 1]", *got)
	}
}

func TestCountClearedByEscape(t *testing.T) {
	km, got := newCountKeymap()
	d := NewDispatcher(km)
	feedAll(t, d, Rune('3'), KeyOf(KeyEsc), Rune('s'))
	if len(*got) != 1 || (*got)[0] != 1 {
		t.Fatalf("counts = %v, want [1]", *got)
	}
}

func TestCountClearedWhenAPendingStateIsDiscarded(t *testing.T) {
	km, got := newCountKeymap()
	km.Bind(ModeNormal, Rune('d'), func(int) (bool, error) { return true, nil })
	km.Add(ModeNormal, []Key{Rune('d'), Rune('d')}, func(count int) (bool, error) {
		*got = append(*got, count)
		return false, nil
	})
	d := NewDispatcher(km)
	// "3d" opens the pending state, a key without a binding throws it away.
	feedAll(t, d, Rune('3'), Rune('d'))
	if res, _ := d.Feed(Rune('z')); res != ResultUnhandled {
		t.Fatalf("Feed(z) = %v, want unhandled", res)
	}
	feedAll(t, d, Rune('d'), Rune('d'))
	if len(*got) != 1 || (*got)[0] != 1 {
		t.Fatalf("counts = %v, want [1]", *got)
	}
}

func TestCountClearedByReset(t *testing.T) {
	km, got := newCountKeymap()
	d := NewDispatcher(km)
	feedAll(t, d, Rune('4'))
	d.Reset()
	feedAll(t, d, Rune('s'))
	if len(*got) != 1 || (*got)[0] != 1 {
		t.Fatalf("counts = %v, want [1]", *got)
	}
}

func TestCountIsCapped(t *testing.T) {
	km, got := newCountKeymap()
	d := NewDispatcher(km)
	for i := 0; i < 12; i++ {
		feedAll(t, d, Rune('9'))
	}
	feedAll(t, d, Rune('s'))
	if len(*got) != 1 || (*got)[0] != 999999999 {
		t.Fatalf("counts = %v, want [999999999]", *got)
	}
}

func TestDigitsAreOrdinaryKeysWithoutRegistration(t *testing.T) {
	km, got := newCountKeymap()
	plain := New()
	plain.Bind(ModeNormal, Rune('s'), func(count int) (bool, error) {
		*got = append(*got, count)
		return false, nil
	})
	d := NewDispatcher(plain)
	if res, _ := d.Feed(Rune('3')); res != ResultUnhandled {
		t.Fatalf("Feed(3) on a keymap without count digits = %v, want unhandled", res)
	}
	feedAll(t, d, Rune('s'))
	if len(*got) != 1 || (*got)[0] != 1 {
		t.Fatalf("counts = %v, want [1]", *got)
	}
	_ = km
}

func TestCountIsNotHandedToAnArgumentCommand(t *testing.T) {
	km, got := newCountKeymap()
	argRun := 0
	km.BindArg(ModeNormal, Rune('f'), func(Key) (Result, error) {
		argRun++
		return ResultHandled, nil
	})
	d := NewDispatcher(km)
	feedAll(t, d, Rune('3'), Rune('f'), Rune('x'))
	if argRun != 1 {
		t.Fatalf("argument command ran %d times, want 1", argRun)
	}
	feedAll(t, d, Rune('s'))
	if len(*got) != 1 || (*got)[0] != 1 {
		t.Fatalf("counts = %v, want [1]", *got)
	}
}
