package textlayer

// Form controls, from the same index the display and the click test use.
//
// The paint stream is blind to controls: a page with eight of them produced 43
// marks and not one on an input, select, textarea or button - the engine paints
// them as artifacts (docs/messungen.md, 2026-11-19). What does know them is the
// live document's element index, a node-to-rectangle map. This file turns that
// index into the field list, so the browser's display and the PDF's /AcroForm
// talk about the same fields, in the same order, with the same names.

import (
	"strings"

	"github.com/go-webengine/engine/dom"
	enginelayout "github.com/go-webengine/engine/layout"
)

// Field is one control the reader can reach.
type Field struct {
	// Kind is the control's kind, in the words the display already uses:
	// text, password, checkbox, radio, select, textarea, submit, button,
	// reset, file, image, search, email, tel, url, number, date.
	Kind string
	// Name is what the control calls itself: name, else id. Empty when the
	// page gives it neither - a Vue input often does.
	Name string
	// Label is what a reader hears for this control: the text of its label
	// element, its own text, aria-label, placeholder, then its kind in words.
	Label string
	// Value is what the control shows: a textarea's text, the chosen option
	// of a select, "on" or "off" for a box, a password masked with stars.
	Value string
	// Options are the option texts of a select, the chosen one first.
	Options []string
	// Checked is the state of a box or a radio button.
	Checked bool
	// Rect is the control's box in device pixels of the whole page, the same
	// space enginelayout.Rect uses everywhere else.
	Rect enginelayout.Rect
	// Node is the control itself, for callers that need its attributes.
	Node *dom.Node
}

// Fields collects the controls of a document in document order.
//
// A control the page did not lay out (hidden input, display:none) has no index
// entry and is absent - which is right: nobody can reach it and nothing should
// be written into the PDF for it.
func Fields(root *dom.Node, els map[*dom.Node]enginelayout.Rect) []Field {
	if root == nil {
		return nil
	}
	labels := labelTexts(root)
	var out []Field
	walkNodes(root, func(n *dom.Node) {
		rect, ok := els[n]
		if !ok {
			return
		}
		kind := kindOf(n)
		if kind == "" {
			return
		}
		f := Field{Kind: kind, Name: nameOf(n), Value: valueOf(n), Rect: rect, Node: n}
		f.Checked = checkedOf(n)
		if kind == "select" || kind == "multiselect" {
			f.Options = optionTexts(n)
		}
		if id := n.Attr["id"]; id != "" {
			f.Label = labels[id]
		}
		if f.Label == "" {
			f.Label = ownLabel(n)
		}
		if f.Label == "" {
			f.Label = n.Attr["aria-label"]
		}
		if f.Label == "" {
			f.Label = n.Attr["placeholder"]
		}
		if f.Label == "" {
			f.Label = f.Name
		}
		if f.Label == "" {
			f.Label = kindName(f.Kind)
		}
		out = append(out, f)
	})
	return out
}

// kindOf names a control, or answers "" for a node that is not one. A hidden
// input is no control: it is never shown, never reachable, and carries no
// field in a form.
func kindOf(n *dom.Node) string {
	switch n.Tag {
	case "input":
		typ := strings.ToLower(n.Attr["type"])
		switch typ {
		case "":
			return "text"
		case "hidden":
			return ""
		}
		return typ
	case "select":
		// A select that takes several choices is its own kind: the display has
		// to show all of them and the form has to send all of them
		// (suntoad-p39).
		if _, ok := n.Attr["multiple"]; ok {
			return "multiselect"
		}
		return "select"
	case "textarea":
		return "textarea"
	case "button":
		typ := strings.ToLower(n.Attr["type"])
		if typ == "" || typ == "submit" {
			return "submit"
		}
		return "button"
	}
	return ""
}

// nameOf is the control's name, falling back to its id: a form without a name
// cannot be sent, but it can still be labelled.
func nameOf(n *dom.Node) string {
	if name := n.Attr["name"]; name != "" {
		return name
	}
	return n.Attr["id"]
}

// checkedOf reports the state of a box or radio button.
func checkedOf(n *dom.Node) bool {
	if n.Tag != "input" {
		return false
	}
	typ := strings.ToLower(n.Attr["type"])
	if typ != "checkbox" && typ != "radio" {
		return false
	}
	_, ok := n.Attr["checked"]
	return ok
}

// valueOf is what the control shows the reader.
func valueOf(n *dom.Node) string {
	switch n.Tag {
	case "select":
		return selectedOption(n)
	case "textarea":
		return textOf(n)
	case "input":
		switch strings.ToLower(n.Attr["type"]) {
		case "checkbox", "radio":
			if _, ok := n.Attr["checked"]; ok {
				return "on"
			}
			return "off"
		case "password":
			return strings.Repeat("*", len([]rune(n.Attr["value"])))
		}
		return n.Attr["value"]
	case "button":
		return textOf(n)
	}
	return ""
}

// selectedOption is the text of the chosen option, else the first one - what
// the reader sees, not what the form would send.
func selectedOption(sel *dom.Node) string {
	first := ""
	for _, c := range sel.Children {
		if c.Tag != "option" {
			continue
		}
		if first == "" {
			first = textOf(c)
		}
		if _, ok := c.Attr["selected"]; ok {
			return textOf(c)
		}
	}
	return first
}

// optionTexts are the option texts of a select, the chosen one first.
func optionTexts(sel *dom.Node) []string {
	var chosen []string
	var rest []string
	for _, c := range sel.Children {
		if c.Tag != "option" {
			continue
		}
		t := textOf(c)
		if _, ok := c.Attr["selected"]; ok {
			chosen = append(chosen, t)
			continue
		}
		rest = append(rest, t)
	}
	return append(chosen, rest...)
}

func textOf(n *dom.Node) string {
	var b strings.Builder
	var rec func(*dom.Node)
	rec = func(x *dom.Node) {
		if x.Type == dom.Text {
			b.WriteString(x.Text)
			return
		}
		for _, c := range x.Children {
			rec(c)
		}
	}
	rec(n)
	return strings.TrimSpace(b.String())
}

// labelTexts maps a control's id to the text of its label element.
func labelTexts(root *dom.Node) map[string]string {
	out := map[string]string{}
	walkNodes(root, func(n *dom.Node) {
		if n.Tag != "label" {
			return
		}
		if id := n.Attr["for"]; id != "" {
			if t := textOf(n); t != "" {
				out[id] = t
			}
		}
	})
	return out
}

// ownLabel is the label a control carries itself: a button's own text, an
// input's value, or the text around it inside its label element.
func ownLabel(n *dom.Node) string {
	if n.Tag == "button" {
		if t := textOf(n); t != "" {
			return t
		}
		return n.Attr["aria-label"]
	}
	if n.Tag == "input" {
		if t := n.Attr["value"]; t != "" {
			return t
		}
		return n.Attr["aria-label"]
	}
	for p := n.Parent; p != nil; p = p.Parent {
		if p.Tag == "label" {
			t := textOf(p)
			if v := textOf(n); v != "" && t != "" {
				t = strings.Replace(t, v, "", 1)
			}
			return strings.TrimSpace(t)
		}
		if p.Tag == "body" {
			break
		}
	}
	return ""
}

// kindName is what a control is called when the page gives it no name at all:
// "Textfeld" is more use to a reader than an empty bracket.
func kindName(kind string) string {
	switch kind {
	case "text", "search", "email", "tel", "url", "number", "date":
		return "Textfeld"
	case "password":
		return "Passwort"
	case "checkbox":
		return "Kästchen"
	case "radio":
		return "Auswahlknopf"
	case "select":
		return "Auswahl"
	case "textarea":
		return "Mehrzeiliges Textfeld"
	case "submit", "button", "reset":
		return "Knopf"
	case "file":
		return "Dateiauswahl"
	}
	return "Feld"
}

func walkNodes(n *dom.Node, fn func(*dom.Node)) {
	if n == nil {
		return
	}
	if n.Type == dom.Element {
		fn(n)
	}
	for _, c := range n.Children {
		walkNodes(c, fn)
	}
}
