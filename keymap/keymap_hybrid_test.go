package keymap

import "testing"

// A node can be an argument command and a sequence prefix at the same time. The
// shape exists for f: "f z" starts the fuzzy prompt, every other key after f is
// the target character of the jump.

func newHybridKeymap() (*Keymap, *[]Key, *[]string) {
	km := New()
	km.AddMode(ModeNormal)
	args := &[]Key{}
	kids := &[]string{}
	km.BindArg(ModeNormal, Rune('f'), func(arg Key) (Result, error) {
		*args = append(*args, arg)
		return ResultHandled, nil
	})
	km.Add(ModeNormal, []Key{Rune('f'), Rune('z')}, func(int) (bool, error) {
		*kids = append(*kids, "fz")
		return false, nil
	})
	return km, args, kids
}

func TestHybridNodePrefersTheChild(t *testing.T) {
	km, args, kids := newHybridKeymap()
	d := NewDispatcher(km)

	if res, _ := d.Feed(Rune('f')); res != ResultWaiting {
		t.Fatalf("f returned %v, want ResultWaiting", res)
	}
	res, err := d.Feed(Rune('z'))
	if err != nil {
		t.Fatalf("z: %v", err)
	}
	if res != ResultHandled {
		t.Fatalf("f then z returned %v, want ResultHandled", res)
	}
	if len(*kids) != 1 || (*kids)[0] != "fz" {
		t.Fatalf("sequence ran %v, want [fz]", *kids)
	}
	if len(*args) != 0 {
		t.Fatalf("the argument command ran with %v, want nothing", *args)
	}
}

func TestHybridNodeOtherKeyIsTheArgument(t *testing.T) {
	km, args, kids := newHybridKeymap()
	d := NewDispatcher(km)

	if res, _ := d.Feed(Rune('f')); res != ResultWaiting {
		t.Fatalf("f returned %v, want ResultWaiting", res)
	}
	if res, err := d.Feed(Rune('x')); err != nil || res != ResultHandled {
		t.Fatalf("f then x: %v / %v", res, err)
	}
	if len(*args) != 1 || (*args)[0] != Rune('x') {
		t.Fatalf("argument keys = %v, want [x]", *args)
	}
	if len(*kids) != 0 {
		t.Fatalf("the sequence ran, want nothing: %v", *kids)
	}
}

func TestHybridNodeEscapeCancels(t *testing.T) {
	km, args, kids := newHybridKeymap()
	d := NewDispatcher(km)

	feedAll(t, d, Rune('f'))
	res, err := d.Feed(KeyOf(KeyEsc))
	if err != nil {
		t.Fatalf("esc: %v", err)
	}
	if res != ResultCancelled {
		t.Fatalf("esc returned %v, want ResultCancelled", res)
	}
	if len(*args) != 0 || len(*kids) != 0 {
		t.Fatalf("esc reached a command: args=%v kids=%v", *args, *kids)
	}
	// The state is closed: the same key now starts over.
	if res, _ := d.Feed(Rune('f')); res != ResultWaiting {
		t.Fatalf("f after esc returned %v, want ResultWaiting", res)
	}
}

func TestHybridNodeDropsACount(t *testing.T) {
	km, _, kids := newHybridKeymap()
	counts := &[]int{}
	km.SetCountDigits(countDigitKeys()...)
	km.Add(ModeNormal, []Key{Rune('f'), Rune('z')}, func(count int) (bool, error) {
		*kids = append(*kids, "fz")
		*counts = append(*counts, count)
		return false, nil
	})
	d := NewDispatcher(km)

	feedAll(t, d, Rune('2'), Rune('f'), Rune('z'))
	if len(*counts) != 1 || (*counts)[0] != 1 {
		t.Fatalf("counts = %v, want [1] (a count does not reach a sequence under a hybrid node)", *counts)
	}
}

func TestHybridNodeKeepsAWaitingArgumentOpen(t *testing.T) {
	// A two-key argument (a register choice, say): the first key comes from the
	// hybrid node, the second from the open argument state.
	km := New()
	km.AddMode(ModeNormal)
	argKeys := &[]string{}
	km.BindArg(ModeNormal, Rune('f'), func(arg Key) (Result, error) {
		*argKeys = append(*argKeys, string(arg.Rune))
		if arg == Rune('"') {
			return ResultWaiting, nil
		}
		return ResultHandled, nil
	})
	km.Add(ModeNormal, []Key{Rune('f'), Rune('z')}, func(int) (bool, error) { return false, nil })
	d := NewDispatcher(km)

	feedAll(t, d, Rune('f'))
	if res, _ := d.Feed(Rune('"')); res != ResultWaiting {
		t.Fatalf("the argument command asked for another key, got %v", res)
	}
	if res, err := d.Feed(Rune('a')); err != nil || res != ResultHandled {
		t.Fatalf("second argument key: %v / %v", res, err)
	}
	if len(*argKeys) != 2 || (*argKeys)[0] != "\"" || (*argKeys)[1] != "a" {
		t.Fatalf("argument keys = %v, want [\" a]", *argKeys)
	}
}

func TestPlainArgumentNodeStillTakesEveryKey(t *testing.T) {
	// The old behaviour must not change: a node with an argument command and no
	// continuations takes the next key as its argument, even when that key has a
	// binding of its own at the root.
	km := New()
	km.AddMode(ModeNormal)
	args := &[]Key{}
	root := 0
	km.BindArg(ModeNormal, Rune('t'), func(arg Key) (Result, error) {
		*args = append(*args, arg)
		return ResultHandled, nil
	})
	km.Bind(ModeNormal, Rune('j'), func(int) (bool, error) {
		root++
		return false, nil
	})
	d := NewDispatcher(km)

	feedAll(t, d, Rune('t'), Rune('j'))
	if len(*args) != 1 || (*args)[0] != Rune('j') {
		t.Fatalf("argument keys = %v, want [j]", *args)
	}
	if root != 0 {
		t.Fatalf("the root binding for j ran %d times, want 0", root)
	}
}
