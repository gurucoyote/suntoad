package input

import (
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestFromTcellRune(t *testing.T) {
	ev := FromTcell(tcell.NewEventKey(tcell.KeyRune, 'x', tcell.ModNone))
	if ev.Key != KeyRune || ev.Rune != 'x' {
		t.Fatalf("expected rune x, got key=%v rune=%q", ev.Key, ev.Rune)
	}
}

func TestFromTcellSpecials(t *testing.T) {
	cases := []struct {
		key  tcell.Key
		want Key
	}{
		{tcell.KeyEscape, KeyEscape},
		{tcell.KeyEnter, KeyEnter},
		{tcell.KeyTab, KeyTab},
		{tcell.KeyBacktab, KeyBacktab},
		{tcell.KeyBackspace, KeyBackspace},
		{tcell.KeyBackspace2, KeyBackspace},
		{tcell.KeyDelete, KeyDelete},
		{tcell.KeyUp, KeyUp},
		{tcell.KeyDown, KeyDown},
		{tcell.KeyLeft, KeyLeft},
		{tcell.KeyRight, KeyRight},
		{tcell.KeyHome, KeyHome},
		{tcell.KeyEnd, KeyEnd},
		{tcell.KeyPgUp, KeyPageUp},
		{tcell.KeyPgDn, KeyPageDown},
		{tcell.KeyCtrlZ, KeyCtrlZ},
	}
	for _, tc := range cases {
		ev := FromTcell(tcell.NewEventKey(tc.key, 0, tcell.ModNone))
		if ev.Key != tc.want {
			t.Fatalf("key %v expected %v, got %v", tc.key, tc.want, ev.Key)
		}
	}
}

func TestFromTcellModifiers(t *testing.T) {
	ev := FromTcell(tcell.NewEventKey(tcell.KeyRune, 'a', tcell.ModShift|tcell.ModCtrl|tcell.ModAlt))
	if ev.Mod&ModShift == 0 || ev.Mod&ModCtrl == 0 || ev.Mod&ModAlt == 0 {
		t.Fatalf("expected shift/ctrl/alt modifiers, got %v", ev.Mod)
	}
}

func TestFromTcellCtrlRuneMapping(t *testing.T) {
	ev := FromTcell(tcell.NewEventKey(tcell.KeyCtrlA, 0, tcell.ModNone))
	if ev.Key != KeyRune || ev.Rune != 'a' || ev.Mod&ModCtrl == 0 {
		t.Fatalf("expected ctrl-a rune mapping, got key=%v rune=%q mod=%v", ev.Key, ev.Rune, ev.Mod)
	}

	ctrlZ := FromTcell(tcell.NewEventKey(tcell.KeyCtrlZ, 0, tcell.ModNone))
	if ctrlZ.Key != KeyCtrlZ {
		t.Fatalf("expected ctrl-z to map to KeyCtrlZ, got %v", ctrlZ.Key)
	}
}

// Shift+Enter must be distinguishable from plain Enter: the next ticket routes
// it to "open in a new buffer".
func TestFromTcellShiftEnter(t *testing.T) {
	ev := FromTcell(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModShift))
	if ev.Key != KeyEnter {
		t.Fatalf("expected KeyEnter, got %v", ev.Key)
	}
	if ev.Mod&ModShift == 0 {
		t.Fatalf("expected ModShift on Shift+Enter, got %v", ev.Mod)
	}

	plain := FromTcell(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone))
	if plain.Key != KeyEnter || plain.Mod&ModShift != 0 {
		t.Fatalf("plain Enter must carry no Shift, got key=%v mod=%v", plain.Key, plain.Mod)
	}
}

func TestFromTcellCtrlZ(t *testing.T) {
	ctrlZ := FromTcell(tcell.NewEventKey(tcell.KeyCtrlZ, 0, tcell.ModNone))
	if ctrlZ.Key != KeyCtrlZ || ctrlZ.Mod&ModCtrl == 0 {
		t.Fatalf("expected ctrl-z key, got key=%v mod=%v", ctrlZ.Key, ctrlZ.Mod)
	}
}
