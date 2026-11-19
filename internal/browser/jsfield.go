package browser

import (
	"context"
	"fmt"
	"image"
	"strconv"
	"strings"

	"github.com/go-webengine/engine"
	"github.com/go-webengine/engine/dom"

	"joshua/fetch"
	"joshua/nav"
	"joshua/textlayer"
)

// PressField types into a control the page drives itself: no form, no submit
// button, only an event handler that listens for Enter. Measured on
// todomvc.com/examples/vue/dist/, where the input sits in a Vue app and the
// todo is added in a keyup.enter handler - submitting through a form is
// impossible there, and the browser said so: "belongs to no form".
//
// The path is: build the page again from its own HTML, let ONE script pass
// mount the app, put the value in through the page's own session, give it the
// Enter it listens for, and then take the text out of the same tree with the
// layout pass. That costs one script settle per key press, and it keeps the
// text pipeline exactly as it is - no second render, no duplicate mount.
func (p *Page) PressField(ctx context.Context, s *fetch.Session, f *Field, value string) (*Page, error) {
	if p.html == "" {
		return nil, fmt.Errorf("no source for %s", p.URL)
	}
	root, err := dom.Parse(p.html)
	if err != nil {
		return nil, err
	}
	e := s.Engine()
	cols := p.cols
	if cols < 20 {
		cols = 20
	}
	vp := image.Rect(0, 0, int(float64(cols)*pxPerCol+0.5), int(layoutHeight+0.5))
	doc := &engine.Document{URL: p.baseURL, Title: p.Title, Root: root, HTML: p.html}

	live, err := e.OpenDocument(ctx, doc, vp)
	if err != nil {
		return nil, fmt.Errorf("script for %s: %w", p.URL, err)
	}
	// The rectangles come from this one mount, before typing: the page's own
	// nodes, so the field keeps its place even when the script changes what
	// follows it.
	els := live.Elements()
	msg, evalErr := live.Eval(pressScript(f, value))
	live.Close()
	if evalErr != nil {
		return nil, fmt.Errorf("typing into %q: %w", f.Label, evalErr)
	}
	if s, ok := msg.(string); ok && s != "ok" {
		return nil, fmt.Errorf("typing into %q: %s", f.Label, s)
	}

	// The script has changed the tree; lay it out without running it again.
	wasNoJS := e.DisableJS
	e.DisableJS = true
	lay := e.LayoutDocument(ctx, doc, vp)
	e.DisableJS = wasNoJS
	if lay == nil {
		return nil, fmt.Errorf("layout of %s came back empty", p.URL)
	}
	tl := textlayer.Record(lay)

	fields, forms := fields(root, els, p.baseURL)
	placed, fields := buildLines(tl, fields, els)
	sortFieldsByLine(fields)

	np := &Page{
		URL:     p.URL,
		Title:   p.Title,
		Target:  p.Target,
		html:    p.html,
		baseURL: p.baseURL,
		root:    root,
		cols:    cols,
		Forms:   forms,
		Fields:  fields,
		Lines:   placed,
		Nav:     nav.Build(navLines(placed, fields)),
	}
	return np, nil
}

// pressScript finds the control in the page and lets the page itself handle
// the Enter. It looks by id, then name, then placeholder, then tag and class,
// because a script-driven control often carries nothing but a class.
func pressScript(f *Field, value string) string {
	var lookups []string
	if f.node != nil {
		if id := f.node.Attr["id"]; id != "" {
			lookups = append(lookups, "document.getElementById("+strconv.Quote(id)+")")
		}
		if name := f.node.Attr["name"]; name != "" {
			lookups = append(lookups, "document.querySelector("+strconv.Quote("[name="+cssQuote(name)+"]")+")")
		}
		if ph := f.node.Attr["placeholder"]; ph != "" {
			lookups = append(lookups, "document.querySelector("+strconv.Quote("[placeholder="+cssQuote(ph)+"]")+")")
		}
		if cls := f.node.Attr["class"]; cls != "" {
			sel := f.node.Tag + "." + cssQuote(strings.Fields(cls)[0])
			lookups = append(lookups, "document.querySelector("+strconv.Quote(sel)+")")
		}
		lookups = append(lookups, "document.querySelector("+strconv.Quote(f.node.Tag)+")")
	}
	if len(lookups) == 0 {
		lookups = []string{"document.activeElement"}
	}
	find := "var el = " + lookups[0]
	for _, l := range lookups[1:] {
		find += " || " + l
	}
	find += ";\n\tif (!el) { return \"das Feld ist im Skript nicht zu finden\" }\n"

	return `(function () {
	` + find + `	if (typeof el.focus === "function") { el.focus() }
	el.value = ` + strconv.Quote(value) + `;
	try { el.dispatchEvent(new Event("input", {bubbles: true})) } catch (e) {}
	try { el.dispatchEvent(new Event("change", {bubbles: true})) } catch (e) {}
	try {
		el.dispatchEvent(new KeyboardEvent("keydown", {key: "Enter", keyCode: 13, which: 13, bubbles: true}))
		el.dispatchEvent(new KeyboardEvent("keyup", {key: "Enter", keyCode: 13, which: 13, bubbles: true}))
	} catch (e) {
		var down = new Event("keydown", {bubbles: true})
		down.key = "Enter"
		el.dispatchEvent(down)
		var up = new Event("keyup", {bubbles: true})
		up.key = "Enter"
		el.dispatchEvent(up)
	}
	return "ok"
})()`
}

// cssQuote escapes a value for use inside a CSS attribute selector.
func cssQuote(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), `"`, `\"`)
}
