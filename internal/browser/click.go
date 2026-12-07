package browser

import (
	"context"
	"fmt"
	"image"
	"strconv"
	"strings"

	"github.com/go-webengine/engine"
	"github.com/go-webengine/engine/dom"

	"github.com/gurucoyote/suntoad/fetch"
	"github.com/gurucoyote/suntoad/nav"
	"github.com/gurucoyote/suntoad/textlayer"
)

// withLive builds the page again from its own HTML, lets one script pass
// mount it, runs fn against that live document and returns the page as it
// stands afterwards, plus whether fn changed the DOM at all.
//
// Fresh parse every time on purpose: measured 2026-11-19, a second
// OpenDocument on an already-parsed tree does not run the page's scripts
// again, so a reused tree has no listeners.
func (p *Page) withLive(ctx context.Context, s *fetch.Session, fn func(live *engine.LiveDocument, root *dom.Node) error) (*Page, bool, error) {
	if p.html == "" {
		return nil, false, fmt.Errorf("no source for %s", p.URL)
	}
	source := p.sourceWithStorage(s)
	root, err := dom.Parse(source)
	if err != nil {
		return nil, false, err
	}
	e := s.Engine()
	cols := max(p.cols, 20)
	vp := image.Rect(0, 0, int(float64(cols)*pxPerCol+0.5), int(layoutHeight+0.5))
	doc := &engine.Document{URL: p.baseURL, Title: p.Title, Root: root, HTML: source}

	live, err := e.OpenDocument(ctx, doc, vp)
	if err != nil {
		return nil, false, fmt.Errorf("script for %s: %w", p.URL, err)
	}
	els := live.Elements()
	p.collectStorage(s, live)
	before := fingerprint(root)
	runErr := fn(live, root)
	changed := fingerprint(root) != before
	p.collectStorage(s, live)
	live.Close()
	if runErr != nil {
		return nil, changed, runErr
	}

	// The script changed the tree; lay it out without running it again.
	wasNoJS := e.DisableJS
	e.DisableJS = true
	lay := e.LayoutDocument(ctx, doc, vp)
	e.DisableJS = wasNoJS
	if lay == nil {
		return nil, changed, fmt.Errorf("layout of %s came back empty", p.URL)
	}
	tl := textlayer.Record(lay)

	fields, forms := fields(root, els, p.baseURL)
	placed, fields := buildLines(tl, fields, els, p.baseURL)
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
	}, changed, nil
}

// fingerprint is a cheap shape of the tree: how many elements, how much text.
// It answers "did this click change anything at all", not what changed.
func fingerprint(n *dom.Node) string {
	var elems, letters int
	walkTree(n, func(x *dom.Node) {
		if x.Type == dom.Element {
			elems++
		}
		letters += len(x.Text)
	})
	return strconv.Itoa(elems) + ":" + strconv.Itoa(letters)
}

// ClickField presses a control the way a user does: Enter on a button line
// sends a real click, Enter on a checkbox or radio line flips it and tells
// the page about it. Measured 2026-11-19: the engine dispatches mousedown,
// mouseup and click, but has no default action - a checkbox stays unchecked
// on its own, so the state is flipped here and "change" is fired afterwards.
func (p *Page) ClickField(ctx context.Context, s *fetch.Session, f *Field) (*Page, bool, error) {
	return p.withLive(ctx, s, func(live *engine.LiveDocument, root *dom.Node) error {
		node := findFieldNode(root, f)
		if node == nil {
			return fmt.Errorf("field %q is not in the page", f.Label)
		}
		switch f.Type {
		case "checkbox":
			if node.Attr["checked"] == "" {
				node.Attr["checked"] = "checked"
			} else {
				delete(node.Attr, "checked")
			}
		case "radio":
			name := node.Attr["name"]
			if name != "" {
				walkTree(root, func(x *dom.Node) {
					if x.Tag == "input" && strings.EqualFold(x.Attr["type"], "radio") && x.Attr["name"] == name && x != node {
						delete(x.Attr, "checked")
					}
				})
			}
			node.Attr["checked"] = "checked"
		}
		if _, _, _, err := live.Click(ctx, node); err != nil {
			return err
		}
		// A page that binds a control to "change" (Vue's v-model does) only
		// sees the flip through that event.
		if f.Type == "checkbox" || f.Type == "radio" {
			sel, ok := selectorFor(node)
			if !ok {
				return nil
			}
			if _, err := live.Eval(`(function () {
	var el = document.querySelector(` + strconv.Quote(sel) + `);
	if (!el) { return "not found" }
	el.dispatchEvent(new Event("change", {bubbles: true}));
	return "ok"
})()`); err != nil {
				return fmt.Errorf("change for %q: %w", f.Label, err)
			}
		}
		return nil
	})
}

// selectorFor builds a CSS selector that finds this exact node again, for the
// few cases where an event has to be dispatched by script: id first, then
// name, placeholder, tag with class, and finally the bare tag.
func selectorFor(n *dom.Node) (string, bool) {
	if n == nil {
		return "", false
	}
	if id := n.Attr["id"]; id != "" {
		return "#" + cssEscape(id), true
	}
	if name := n.Attr["name"]; name != "" {
		return n.Tag + `[name="` + cssAttr(name) + `"]`, true
	}
	if ph := n.Attr["placeholder"]; ph != "" {
		return n.Tag + `[placeholder="` + cssAttr(ph) + `"]`, true
	}
	if cls := n.Attr["class"]; cls != "" {
		return n.Tag + "." + cssEscape(strings.Fields(cls)[0]), true
	}
	if n.Tag != "" {
		return n.Tag, true
	}
	return "", false
}

// cssEscape escapes an identifier for use after "#" or ".".
func cssEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteString(`\` + string(r))
		}
	}
	return b.String()
}

// cssAttr escapes a value for a quoted attribute selector.
func cssAttr(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), `"`, `\"`)
}
