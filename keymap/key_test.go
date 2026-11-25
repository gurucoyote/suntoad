package keymap

import "testing"

func TestKeyEquality(t *testing.T) {
	a := Key{Code: KeyRune, Rune: 'x', Mod: ModNone}
	b := Key{Code: KeyRune, Rune: 'x', Mod: ModNone}
	if a != b {
		t.Fatalf("equal keys compare unequal: %#v vs %#v", a, b)
	}
	c := Key{Code: KeyRune, Rune: 'y', Mod: ModNone}
	if a == c {
		t.Fatalf("distinct keys compare equal: %#v vs %#v", a, c)
	}
	// Keys must be usable as map keys; equal keys must hit the same entry.
	m := map[Key]int{a: 1}
	if m[b] != 1 {
		t.Fatalf("equal keys did not map to the same entry")
	}
}

func TestRuneKeySetsCodeAndRune(t *testing.T) {
	k := Rune('q')
	if k.Code != KeyRune {
		t.Fatalf("Rune('q').Code = %v, want KeyRune", k.Code)
	}
	if k.Rune != 'q' {
		t.Fatalf("Rune('q').Rune = %q, want 'q'", k.Rune)
	}
	if k.Mod != ModNone {
		t.Fatalf("Rune('q').Mod = %v, want ModNone", k.Mod)
	}

	esc := KeyOf(KeyEsc)
	if esc.Code != KeyEsc || esc.Rune != 0 {
		t.Fatalf("KeyOf(KeyEsc) = %#v, want Code=KeyEsc Rune=0", esc)
	}
}

func TestModFlagsDistinct(t *testing.T) {
	mods := []Mod{ModShift, ModCtrl, ModAlt}
	seen := make(map[Mod]bool, len(mods))
	for _, m := range mods {
		if m == ModNone {
			t.Fatalf("modifier flag must be a non-zero bit, got ModNone")
		}
		if seen[m] {
			t.Fatalf("modifier flags are not distinct, duplicate value %d", m)
		}
		seen[m] = true
	}
	// Flags must combine without collapsing into one another.
	both := ModShift | ModCtrl
	if both == ModShift || both == ModCtrl {
		t.Fatalf("modifier flags do not combine independently: %d", both)
	}
}
