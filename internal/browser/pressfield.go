package browser

import (
	"context"
	"fmt"
	"image"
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
// impossible there and the browser says so: "belongs to no form".
//
// The path is the engine's own input API, not a hand-written script: one
// script pass mounts the app, then Focus, Type (a full keydown/input/keyup
// per character, so a controlled input sees every keystroke) and KeyDown
// ("Enter") do what a user would do. Afterwards the text comes out of the
// same tree with the scripts switched off.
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

	node := findFieldNode(root, f)
	if node == nil {
		live.Close()
		return nil, fmt.Errorf("field %q is not in the page", f.Label)
	}
	if _, _, err := live.Focus(ctx, node); err != nil {
		live.Close()
		return nil, fmt.Errorf("typing into %q: %w", f.Label, err)
	}
	// Type appends, so an already filled field has to be emptied first with
	// the backspaces a user would press - that keeps a controlled input's
	// own state in step.
	for n := len([]rune(node.Attr["value"])); n > 0; n-- {
		if _, _, err := live.Backspace(ctx, node); err != nil {
			live.Close()
			return nil, fmt.Errorf("clearing %q: %w", f.Label, err)
		}
	}
	if value != "" {
		if _, _, err := live.Type(ctx, node, value); err != nil {
			live.Close()
			return nil, fmt.Errorf("typing into %q: %w", f.Label, err)
		}
	}
	// The page's own handler decides what Enter means; prevented tells us it
	// took the key, which is exactly the case this method exists for.
	if _, _, _, err := live.KeyDown(ctx, node, "Enter"); err != nil {
		live.Close()
		return nil, fmt.Errorf("Enter in %q: %w", f.Label, err)
	}
	live.Close()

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

	return &Page{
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
	}, nil
}

// findFieldNode finds the control in a freshly parsed tree. The field carries
// the node of the page it came from, not of this tree, so the lookup repeats
// what the script would have done: id, name, placeholder, class, tag - a
// script-driven control often carries nothing but a class.
func findFieldNode(root *dom.Node, f *Field) *dom.Node {
	if f.node == nil {
		return nil
	}
	want := f.node
	var byTag []*dom.Node
	var found *dom.Node
	walkTree(root, func(n *dom.Node) {
		if n.Type != dom.Element || n.Tag != want.Tag {
			return
		}
		if found != nil {
			return
		}
		byTag = append(byTag, n)
		if id := want.Attr["id"]; id != "" && n.Attr["id"] == id {
			found = n
			return
		}
		if name := want.Attr["name"]; name != "" && n.Attr["name"] == name {
			found = n
			return
		}
		if ph := want.Attr["placeholder"]; ph != "" && n.Attr["placeholder"] == ph {
			found = n
			return
		}
		if cls := want.Attr["class"]; cls != "" && n.Attr["class"] == cls {
			found = n
		}
	})
	if found != nil {
		return found
	}
	// Nothing matched beyond the tag: the first element of that kind is the
	// best guess, and for a page with a single input it is the right one.
	if len(byTag) > 0 {
		return byTag[0]
	}
	return nil
}

// walkTree calls fn for every node in document order.
func walkTree(n *dom.Node, fn func(*dom.Node)) {
	if n == nil {
		return
	}
	fn(n)
	for _, c := range n.Children {
		walkTree(c, fn)
	}
}

// fieldValueText is the text a field shows as its value, empty for controls
// whose value is not text.
func fieldValueText(f *Field) string {
	if f.Type == "checkbox" || f.Type == "radio" || f.Type == "submit" || f.Type == "button" {
		return ""
	}
	return strings.TrimSpace(f.Value)
}
