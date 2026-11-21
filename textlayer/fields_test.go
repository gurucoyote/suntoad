package textlayer

import (
	"testing"

	"github.com/go-webengine/engine/dom"
	enginelayout "github.com/go-webengine/engine/layout"
)

// The pure half: a parsed page and a hand-made index, no engine run.
func TestFieldsCarryKindNameLabelAndValue(t *testing.T) {
	const page = `<html><body>
<label for="q">Suchbegriff</label><input id="q" name="q" value="Hallo">
<label for="pw">Passwort</label><input id="pw" name="pw" type="password" value="geheim">
<label for="m">Merken</label><input id="m" name="m" type="checkbox" checked>
<input id="n" name="n" type="checkbox">
<select id="s" name="s"><option value="de">Deutsch</option><option value="en" selected>Englisch</option></select>
<textarea id="t" name="t">Zeile eins
Zeile zwei</textarea>
<button type="submit">Suchen</button>
<input type="hidden" name="token" value="geheim">
<input id="frei" type="text" aria-label="Ohne Namen">
<input id="ohne" type="search" placeholder="Suchen...">
<span>kein Feld</span>
</body></html>`
	root, err := dom.Parse(page)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	// Every element gets a rectangle; the span and the hidden input get one
	// too, because the property under test is that a rectangle is not enough
	// to be a field.
	els := map[*dom.Node]enginelayout.Rect{}
	i := 0
	walkNodes(root, func(n *dom.Node) {
		if n.Type != dom.Element {
			return
		}
		els[n] = enginelayout.Rect{X: float64(i) * 10, Y: float64(i) * 20, W: 100, H: 20}
		i++
	})

	fields := Fields(root, els)
	want := []struct {
		kind, name, label, value string
		checked                  bool
	}{
		{"text", "q", "Suchbegriff", "Hallo", false},
		{"password", "pw", "Passwort", "******", false},
		{"checkbox", "m", "Merken", "an", true},
		{"checkbox", "n", "n", "aus", false},
		{"select", "s", "s", "Englisch", false},
		{"textarea", "t", "t", "Zeile eins\nZeile zwei", false},
		{"submit", "", "Suchen", "Suchen", false},
		{"text", "frei", "Ohne Namen", "", false},
		{"search", "ohne", "Suchen...", "", false},
	}
	if len(fields) != len(want) {
		t.Fatalf("%d fields, want %d: %+v", len(fields), len(want), fields)
	}
	for j, w := range want {
		f := fields[j]
		if f.Kind != w.kind || f.Name != w.name || f.Label != w.label || f.Value != w.value || f.Checked != w.checked {
			t.Errorf("field %d = {%s %s %q %q checked=%v}, want {%s %s %q %q checked=%v}",
				j, f.Kind, f.Name, f.Label, f.Value, f.Checked,
				w.kind, w.name, w.label, w.value, w.checked)
		}
		if f.Rect.W == 0 || f.Rect.H == 0 {
			t.Errorf("field %d carries no rectangle: %+v", j, f.Rect)
		}
		if f.Node == nil {
			t.Errorf("field %d carries no node", j)
		}
	}
	// The select keeps its options, the chosen one first.
	if got := fields[4].Options; len(got) != 2 || got[0] != "Englisch" || got[1] != "Deutsch" {
		t.Errorf("select options = %q, want [Englisch Deutsch]", got)
	}
}

// A control the page did not lay out has no index entry: absent, not empty.
func TestFieldsSkipWhatIsNotLaidOut(t *testing.T) {
	root, err := dom.Parse(`<html><body><input name="a"><input name="b"></body></html>`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	var laid *dom.Node
	walkNodes(root, func(n *dom.Node) {
		if n.Tag == "input" && laid == nil {
			laid = n
		}
	})
	fields := Fields(root, map[*dom.Node]enginelayout.Rect{laid: {W: 50, H: 20}})
	if len(fields) != 1 || fields[0].Name != "a" {
		t.Fatalf("fields = %+v, want only the laid-out one", fields)
	}
}
