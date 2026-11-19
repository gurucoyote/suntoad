// Form fields, measured 2026-11-19: the paint stream carries NOTHING for a
// form control - a page with eight controls produced 43 marks, not one of
// them on an input, select, textarea, button or form; the controls are
// painted as artifacts. So the text layer cannot see them, and a browser that
// only read the paint stream would show labels and no fields.
//
// What does know them is the live document: Engine.OpenDocument gives
// LiveDocument.Elements(), a map from node to rectangle that includes every
// control with its attributes (type, name, value, checked). That is where
// this file gets its fields from. Typing into a field through the live
// document also works (measured: value "Terminalemulator" became
// "Terminalemulator und mehr"), but it needs JavaScript enabled; the browser
// does not use that path, it edits the DOM value and submits with fetch.
package browser

import (
	"net/url"
	"sort"
	"strings"

	"github.com/go-webengine/engine/dom"
	"github.com/go-webengine/engine/layout"
)

// Field is one control the visitor can reach.
type Field struct {
	Name  string
	Type  string // text, password, checkbox, radio, select, textarea, submit, button
	Label string // the label's text, or the name when there is none
	Value string // the value as the page carries it

	Line int // index into Page.Lines of the display line that shows the field
	Form int // index into Page.Forms

	node *dom.Node // the control itself, for its rectangle
	send string    // what the form sends for this field, when it differs from the display
}

// Form is one form element, as the submit needs it.
type Form struct {
	Action string
	Method string // GET or POST
	Values url.Values
}

// fields collects the controls of a document, their labels and their forms.
//
// Elements come from the live document's hit-test index, so a control the
// page did not lay out (hidden, display:none) is absent - which is right: it
// cannot be reached. A hidden input still counts for the submit, though, and
// is picked up by formValues.
func fields(root *dom.Node, els map[*dom.Node]layout.Rect, base string) ([]Field, []Form) {
	forms := []Form{}
	formIndex := map[*dom.Node]int{}

	// Every form first, in document order, so a field can name its form.
	walk(root, func(n *dom.Node) {
		if n.Tag != "form" {
			return
		}
		action := n.Attr["action"]
		if action == "" {
			action = base
		} else {
			action = resolve(base, action)
		}
		method := strings.ToUpper(n.Attr["method"])
		if method != "POST" {
			method = "GET"
		}
		formIndex[n] = len(forms)
		forms = append(forms, Form{Action: action, Method: method, Values: formValues(n)})
	})

	labels := labelTexts(root)

	// Controls, in document order, so the display keeps the page's order.
	var fields []Field
	walk(root, func(n *dom.Node) {
		if _, ok := els[n]; !ok {
			return // not laid out: not reachable
		}
		typ := ""
		switch n.Tag {
		case "input":
			typ = strings.ToLower(n.Attr["type"])
			if typ == "" {
				typ = "text"
			}
			if typ == "hidden" {
				return
			}
		case "select":
			typ = "select"
		case "textarea":
			typ = "textarea"
		case "button":
			typ = strings.ToLower(n.Attr["type"])
			if typ == "" || typ == "submit" {
				typ = "submit"
			} else {
				typ = "button"
			}
		default:
			return
		}
		f := Field{Name: n.Attr["name"], Type: typ, Value: valueOf(n), Form: -1, node: n, send: sendOf(n)}
		if f.Name == "" {
			f.Name = n.Attr["id"]
		}
		if id := n.Attr["id"]; id != "" {
			f.Label = labels[id]
		}
		if f.Label == "" {
			// A control inside its label, or a button with its own text.
			f.Label = ownLabel(n)
		}
		if f.Label == "" {
			// A control still has to be nameable even when it carries no
			// label element: aria-label, then the placeholder the visitor
			// reads on screen, then what kind of control it is.
			if a := n.Attr["aria-label"]; a != "" {
				f.Label = a
			}
		}
		if f.Label == "" {
			f.Label = n.Attr["placeholder"]
		}
		if f.Label == "" {
			f.Label = f.Name
		}
		if f.Label == "" {
			f.Label = typeName(f.Type)
		}
		if fm := enclosingForm(n); fm != nil {
			if i, ok := formIndex[fm]; ok {
				f.Form = i
			}
		}
		fields = append(fields, f)
	})
	return fields, forms
}

// formValues is what the form would send as it stands: every successful
// control, hidden inputs included, and the selected option of a select.
func formValues(form *dom.Node) url.Values {
	vals := url.Values{}
	walk(form, func(n *dom.Node) {
		switch n.Tag {
		case "input":
			typ := strings.ToLower(n.Attr["type"])
			name := n.Attr["name"]
			if name == "" {
				return
			}
			switch typ {
			case "submit", "button", "reset", "image":
				return // only sent when that very button was pressed
			case "checkbox", "radio":
				if _, ok := n.Attr["checked"]; ok {
					v := n.Attr["value"]
					if v == "" {
						v = "on"
					}
					vals.Add(name, v)
				}
			default:
				vals.Add(name, n.Attr["value"])
			}
		case "textarea":
			if name := n.Attr["name"]; name != "" {
				vals.Add(name, textOf(n))
			}
		case "select":
			name := n.Attr["name"]
			if name == "" {
				return
			}
			vals.Add(name, selectedOption(n))
		}
	})
	return vals
}

// valueOf is what the visitor sees in the control: a select shows its chosen
// option, a textarea its text, a checkbox its state.
func valueOf(n *dom.Node) string {
	switch n.Tag {
	case "select":
		return selectedOption(n)
	case "textarea":
		return textOf(n)
	case "input":
		if n.Attr["type"] == "checkbox" || n.Attr["type"] == "radio" {
			if _, ok := n.Attr["checked"]; ok {
				return "an"
			}
			return "aus"
		}
		if n.Attr["type"] == "password" {
			return strings.Repeat("*", len([]rune(n.Attr["value"])))
		}
		return n.Attr["value"]
	case "button":
		return textOf(n)
	}
	return ""
}

// selectedOption is the text of the chosen option: what the visitor reads.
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

// sendOf is the value the form would send for this control: an option's
// value attribute, not its text. Empty when the display value is the one to
// send.
func sendOf(n *dom.Node) string {
	switch n.Tag {
	case "select":
		for _, c := range n.Children {
			if c.Tag != "option" {
				continue
			}
			if _, ok := c.Attr["selected"]; ok {
				return optionValue(c)
			}
		}
		for _, c := range n.Children {
			if c.Tag == "option" {
				return optionValue(c)
			}
		}
	case "button":
		if v, ok := n.Attr["value"]; ok {
			return v
		}
	}
	return ""
}

func optionValue(o *dom.Node) string {
	if v, ok := o.Attr["value"]; ok {
		return v
	}
	return textOf(o)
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

// labelTexts maps a control's id to the text of its label.
func labelTexts(root *dom.Node) map[string]string {
	out := map[string]string{}
	walk(root, func(n *dom.Node) {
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

// typeName is what a control is called when the page gives it no name at
// all: a bare input on a Vue app has neither label nor name, and "Textfeld"
// is more use to a screen reader than an empty bracket.
func typeName(typ string) string {
	switch typ {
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
	case "submit", "button":
		return "Knopf"
	case "file":
		return "Dateiauswahl"
	}
	return "Feld"
}

// ownLabel is the label a control carries itself: a button's own text, or the
// text around it inside its label element.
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

func enclosingForm(n *dom.Node) *dom.Node {
	for p := n.Parent; p != nil; p = p.Parent {
		if p.Tag == "form" {
			return p
		}
	}
	return nil
}

func walk(n *dom.Node, fn func(*dom.Node)) {
	if n == nil {
		return
	}
	if n.Type == dom.Element {
		fn(n)
	}
	for _, c := range n.Children {
		walk(c, fn)
	}
}

// resolve turns a form action into an absolute address.
func resolve(base, ref string) string {
	u, err := url.Parse(base)
	if err != nil {
		return ref
	}
	r, err := url.Parse(ref)
	if err != nil {
		return ref
	}
	return u.ResolveReference(r).String()
}

// sortFieldsByLine keeps the fields in reading order for the tab key.
func sortFieldsByLine(fields []Field) {
	sort.SliceStable(fields, func(i, j int) bool { return fields[i].Line < fields[j].Line })
}
