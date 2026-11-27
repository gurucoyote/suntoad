package cdp

import (
	"context"
	"strings"
	"testing"
	"time"
)

// TestFieldLinesReadAsFields: a control is not prose. It reads as what it is,
// what stands in it, and a password shows its length, never its value.
func TestFieldLinesReadAsFields(t *testing.T) {
	cases := []struct {
		field Field
		want  string
	}{
		{Field{Kind: FieldText, Label: "Suchbegriff", Value: "Terminalemulator"}, "Eingabe: Suchbegriff: Terminalemulator"},
		{Field{Kind: FieldText, Label: "Benutzer"}, "Eingabe: Benutzer"},
		{Field{Kind: FieldPassword, Label: "Passwort", Value: "geheim"}, "Passwort: Passwort: ******"},
		{Field{Kind: FieldCheck, Label: "merken", Checked: true}, "[x] Kästchen: merken"},
		{Field{Kind: FieldRadio, Label: "rot"}, "[ ] Auswahlknopf: rot"},
		{Field{Kind: FieldSelect, Label: "Sprache", Value: "de"}, "Auswahlliste: Sprache: de"},
	}
	for _, c := range cases {
		if got := fieldText(&c.field); got != c.want {
			t.Fatalf("%+v reads as %q, want %q", c.field, got, c.want)
		}
	}
}

// TestSetTextTypesIntoTheField: the text goes in as typing, after focusing and
// selecting what stands there, and the page is read again afterwards.
func TestSetTextTypesIntoTheField(t *testing.T) {
	f := &fakeBrowser{dom: []domLine{{
		Tag: "INPUT", Ref: 4,
		Field: &domField{Kind: "text", Label: "Suchbegriff", Name: "q", Value: "alt"},
	}}}
	base := f.start(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	page, err := Open(ctx, base, "https://fake.test/formular", 40)
	if err != nil {
		t.Fatal(err)
	}
	defer page.Close()
	gen := page.RefGen()
	if err := page.SetText(ctx, 4, "neu"); err != nil {
		t.Fatal(err)
	}
	if len(f.focused) != 1 || !strings.Contains(f.focused[0], "4") {
		t.Fatalf("the focus went %v", f.focused)
	}
	if len(f.inserted) != 1 || f.inserted[0] != "neu" {
		t.Fatalf("typed %v", f.inserted)
	}
	if page.RefGen() == gen {
		t.Fatal("the page was not read again after typing")
	}
}

// TestSetTextOnAFieldThatIsGone: a ref from an older read is reported, not
// silently swallowed.
func TestSetTextOnAFieldThatIsGone(t *testing.T) {
	f := &fakeBrowser{dom: []domLine{{Tag: "P", Text: "nur Text"}}}
	f.noFocus = true
	base := f.start(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	page, err := Open(ctx, base, "https://fake.test/seite", 40)
	if err != nil {
		t.Fatal(err)
	}
	defer page.Close()
	err = page.SetText(ctx, 99, "x")
	if err == nil || !strings.Contains(err.Error(), "not on the page") {
		t.Fatalf("the error is %v", err)
	}
}

// TestSetTextOnASelectChoosesByText: a select list has no typing. The choice is
// made by the option's text, and the page hears a change event.
func TestSetTextOnASelectChoosesByText(t *testing.T) {
	f := &fakeBrowser{dom: []domLine{{
		Tag: "SELECT", Ref: 6,
		Field: &domField{Kind: "select", Label: "Sprache", Name: "sprache", Value: "Deutsch", Options: []string{"Deutsch", "Englisch"}},
	}}}
	base := f.start(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	page, err := Open(ctx, base, "https://fake.test/formular", 40)
	if err != nil {
		t.Fatal(err)
	}
	defer page.Close()
	if err := page.SetText(ctx, 6, "Englisch"); err != nil {
		t.Fatal(err)
	}
	if len(f.selects) != 1 || !strings.Contains(f.selects[0], "selectedIndex") {
		t.Fatalf("the select was set by %v", f.selects)
	}
	if len(f.inserted) != 0 {
		t.Fatalf("it typed into a select list: %v", f.inserted)
	}
}

// TestSubmitWithoutAFormPressesEnter: a control outside a form gets real key
// events, not a synthetic click.
func TestSubmitWithoutAFormPressesEnter(t *testing.T) {
	f := &fakeBrowser{
		dom:          []domLine{{Tag: "INPUT", Ref: 9, Field: &domField{Kind: "text", Label: "Suche", Value: "x"}}},
		submitAnswer: "key",
	}
	base := f.start(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	page, err := Open(ctx, base, "https://fake.test/suche", 40)
	if err != nil {
		t.Fatal(err)
	}
	defer page.Close()
	if err := page.SubmitField(ctx, 9); err != nil {
		t.Fatal(err)
	}
	if f.keys != 3 {
		t.Fatalf("%d key events went out", f.keys)
	}
}

// TestARefThatIsGoneIsReportedWhenSending: S on a stale ref says so.
func TestARefThatIsGoneIsReportedWhenSending(t *testing.T) {
	f := &fakeBrowser{dom: []domLine{{Tag: "P", Text: "nur Text"}}}
	f.submitAnswer = "gone"
	base := f.start(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	page, err := Open(ctx, base, "https://fake.test/seite", 40)
	if err != nil {
		t.Fatal(err)
	}
	defer page.Close()
	err = page.SubmitField(ctx, 42)
	if err == nil || !strings.Contains(err.Error(), "not on the page") {
		t.Fatalf("the error is %v", err)
	}
}
