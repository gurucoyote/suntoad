package browser

import (
	"context"
	"fmt"

	"github.com/go-webengine/engine"
	"github.com/go-webengine/engine/dom"

	"github.com/gurucoyote/suntoad/fetch"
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
	np, _, err := p.withLive(ctx, s, func(live *engine.LiveDocument, root *dom.Node) error {
		node := findFieldNode(root, f)
		if node == nil {
			return fmt.Errorf("field %q is not in the page", f.Label)
		}
		if _, _, err := live.Focus(ctx, node); err != nil {
			return fmt.Errorf("typing into %q: %w", f.Label, err)
		}
		// Type appends, so an already filled field has to be emptied first with
		// the backspaces a user would press - that keeps a controlled input's
		// own state in step. Measured: 2,3 ms per backspace.
		for n := len([]rune(node.Attr["value"])); n > 0; n-- {
			if _, _, err := live.Backspace(ctx, node); err != nil {
				return fmt.Errorf("clearing %q: %w", f.Label, err)
			}
		}
		if value != "" {
			if _, _, err := live.Type(ctx, node, value); err != nil {
				return fmt.Errorf("typing into %q: %w", f.Label, err)
			}
		}
		// The page's own handler decides what Enter means; this is the key it
		// listens for.
		if _, _, _, err := live.KeyDown(ctx, node, "Enter"); err != nil {
			return fmt.Errorf("enter in %q: %w", f.Label, err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return np, nil
}

// findFieldNode finds the control in a freshly parsed tree. The field carries
// the node of the page it came from, not of this tree, so the lookup repeats
// what a script would have done: id, name, placeholder, class, tag - a
// script-driven control often carries nothing but a class.
func findFieldNode(root *dom.Node, f *Field) *dom.Node {
	if f.node == nil {
		return nil
	}
	want := f.node
	var byTag []*dom.Node
	var found *dom.Node
	walkTree(root, func(n *dom.Node) {
		if found != nil || n.Type != dom.Element || n.Tag != want.Tag {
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
