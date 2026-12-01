package cdp

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// SetText puts text into a form control: the element is focused, what stands
// there is selected, and the text is typed as input (Input.insertText), not
// written into the value property. The difference matters: a page that reacts to
// typing - React, Vue, anything with an input listener - only sees the typed way
// (measured on todomvc 2026-11-27: writing .value left the app's state empty).
func (p *Page) SetText(ctx context.Context, ref int, text string) error {
	focus := fmt.Sprintf(`(() => { const e = document.querySelector('[data-st-ref=\"%d\"]'); if (!e) return false; e.focus(); if (e.select) e.select(); return true; })()`, ref)
	raw, err := p.conn.Call(ctx, p.session, "Runtime.evaluate", map[string]any{
		"expression":    focus,
		"returnByValue": true,
	})
	if err != nil {
		return err
	}
	var res struct {
		Result struct {
			Value bool `json:"value"`
		} `json:"result"`
	}
	if json.Unmarshal(raw, &res) != nil || !res.Result.Value {
		return fmt.Errorf("field %d is not on the page any more - read it again", ref)
	}
	// A select list has no typing: the choice is set by its text, and the page
	// is told, because a form sees a change event and nothing else.
	if p.lines != nil {
		selExpr := fmt.Sprintf(`(() => {
  const e = document.querySelector('[data-st-ref=\"%d\"]');
  if (!e || e.tagName !== 'SELECT') return null;
  const want = %q.trim().toLowerCase();
  for (let i = 0; i < e.options.length; i++) {
    const t = (e.options[i].text || '').trim().toLowerCase();
    if (t === want || t.startsWith(want)) {
      // Both ways: the index for Chrome, the value for a browser whose
      // selectedIndex does not move (Obscura).
      e.selectedIndex = i;
      e.value = e.options[i].value;
      e.dispatchEvent(new Event('change', {bubbles: true}));
      return true;
    }
  }
  return false;
})()`, ref, text)
		rawSel, errSel := p.conn.Call(ctx, p.session, "Runtime.evaluate", map[string]any{
			"expression":    selExpr,
			"returnByValue": true,
		})
		if errSel == nil {
			var sel struct {
				Result struct {
					Value *bool `json:"value"`
				} `json:"result"`
			}
			if json.Unmarshal(rawSel, &sel) == nil && sel.Result.Value != nil {
				if *sel.Result.Value {
					return p.read(ctx)
				}
				return fmt.Errorf("keine solche Auswahl: %s", text)
			}
		}
	}
	if _, err := p.conn.Call(ctx, p.session, "Input.insertText", map[string]any{"text": text}); err != nil {
		// A browser that cannot type still takes the value; the page just does
		// not hear the keystrokes.
		if err := p.setValueByScript(ctx, ref, text); err != nil {
			return fmt.Errorf("could not type into field %d: %w", ref, err)
		}
	}
	return p.read(ctx)
}

// setValueByScript is the fallback: set the property and tell the page the value
// changed, so listeners run.
func (p *Page) setValueByScript(ctx context.Context, ref int, text string) error {
	expr := fmt.Sprintf(`(() => {
  const e = document.querySelector('[data-st-ref=\"%d\"]');
  if (!e) return false;
  const setter = Object.getOwnPropertyDescriptor(e.constructor.prototype, 'value');
  if (setter && setter.set) { setter.set.call(e, %q); } else { e.value = %q; }
  e.dispatchEvent(new Event('input', {bubbles: true}));
  e.dispatchEvent(new Event('change', {bubbles: true}));
  return true;
})()`, ref, text, text)
	raw, err := p.conn.Call(ctx, p.session, "Runtime.evaluate", map[string]any{
		"expression":    expr,
		"returnByValue": true,
	})
	if err != nil {
		return err
	}
	var res struct {
		Result struct {
			Value bool `json:"value"`
		} `json:"result"`
	}
	if json.Unmarshal(raw, &res) != nil || !res.Result.Value {
		return fmt.Errorf("field %d is gone", ref)
	}
	return nil
}

// SubmitField sends the form a control belongs to, the way the engine path does
// it with S: requestSubmit runs the page's own validation and submit handlers,
// which is what a person pressing Enter in the field would get. A control
// without a form gets real key events instead, because such a page listens for
// them and nothing else.
func (p *Page) SubmitField(ctx context.Context, ref int) error {
	expr := fmt.Sprintf(`(() => {
  const e = document.querySelector('[data-st-ref=\"%d\"]');
  if (!e) return 'gone';
  const form = e.form || (e.closest ? e.closest('form') : null);
  if (form && form.requestSubmit) { form.requestSubmit(); return 'form'; }
  if (form && form.submit) { form.submit(); return 'form'; }
  e.focus();
  return 'key';
})()`, ref)
	raw, err := p.conn.Call(ctx, p.session, "Runtime.evaluate", map[string]any{
		"expression":    expr,
		"returnByValue": true,
	})
	if err != nil {
		return err
	}
	var res struct {
		Result struct {
			Value string `json:"value"`
		} `json:"result"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return err
	}
	switch res.Result.Value {
	case "gone":
		return fmt.Errorf("field %d is not on the page any more - read it again", ref)
	case "key":
		if err := p.pressEnter(ctx); err != nil {
			return err
		}
	}
	wait, cancel := context.WithTimeout(ctx, 5*time.Second)
	_, _ = p.conn.WaitEvent(wait, "Page.loadEventFired", p.session)
	cancel()
	p.lines = nil
	return p.read(ctx)
}

// pressEnter sends a real Enter key to the focused element: keyDown, the
// character, keyUp - the way a terminal would.
func (p *Page) pressEnter(ctx context.Context) error {
	for _, ev := range []map[string]any{
		{"type": "keyDown", "key": "Enter", "code": "Enter", "windowsVirtualKeyCode": 13, "nativeVirtualKeyCode": 13},
		{"type": "char", "text": "\r", "key": "Enter", "code": "Enter", "windowsVirtualKeyCode": 13},
		{"type": "keyUp", "key": "Enter", "code": "Enter", "windowsVirtualKeyCode": 13, "nativeVirtualKeyCode": 13},
	} {
		if _, err := p.conn.Call(ctx, p.session, "Input.dispatchKeyEvent", ev); err != nil {
			return fmt.Errorf("could not press Enter: %w", err)
		}
	}
	return nil
}

// SetChoices picks several options of a multi select, by their text. Obscura's
// selectedIndex is unreliable (measured 2026-11-27), so the flag is set on each
// option itself and the value property is written from them; the page hears one
// change event, which is what a form listens for (suntoad-p39).
func (p *Page) SetChoices(ctx context.Context, ref int, texts []string) error {
	want, err := json.Marshal(texts)
	if err != nil {
		return err
	}
	expr := fmt.Sprintf(`(() => {
  const e = document.querySelector('[data-st-ref="%d"]');
  if (!e || e.tagName !== 'SELECT' || !e.hasAttribute('multiple')) return false;
  const want = %s.map(w => (w || '').trim().toLowerCase());
  for (const o of e.options) {
    const t = (o.text || '').trim().toLowerCase();
    o.selected = want.some(w => w !== '' && (t === w || t.startsWith(w)));
  }
  // The value property is NOT written here: on a multi select it would put the
  // selection back to a single option (measured on Obscura 2026-12-01), and the
  // flags are what the form sends anyway.
  e.dispatchEvent(new Event('change', {bubbles: true}));
  return true;
})()`, ref, string(want))
	raw, err := p.conn.Call(ctx, p.session, "Runtime.evaluate", map[string]any{
		"expression":    expr,
		"returnByValue": true,
	})
	if err != nil {
		return err
	}
	var res struct {
		Result struct {
			Value bool `json:"value"`
		} `json:"result"`
	}
	if json.Unmarshal(raw, &res) != nil || !res.Result.Value {
		return fmt.Errorf("field %d is not a multi select any more - read the page again", ref)
	}
	return p.read(ctx)
}

// SetFiles hands paths on this machine to a file input. There is no way in from
// the page: a script cannot name a file on disk, so the browser does it through
// CDP (DOM.setFileInputFiles), which is the only door that exists.
func (p *Page) SetFiles(ctx context.Context, ref int, paths []string) error {
	if len(paths) == 0 {
		return fmt.Errorf("no file chosen")
	}
	// The selector is resolved to a node id first: setFileInputFiles takes a node,
	// not a reference.
	raw, err := p.conn.Call(ctx, p.session, "Runtime.evaluate", map[string]any{
		"expression":    fmt.Sprintf(`document.querySelector('[data-st-ref="%d"]') !== null`, ref),
		"returnByValue": true,
	})
	if err != nil {
		return err
	}
	var found struct {
		Result struct {
			Value bool `json:"value"`
		} `json:"result"`
	}
	if json.Unmarshal(raw, &found) != nil || !found.Result.Value {
		return fmt.Errorf("field %d is not on the page any more - read it again", ref)
	}
	docRaw, err := p.conn.Call(ctx, p.session, "DOM.getDocument", map[string]any{"depth": 0})
	if err != nil {
		return err
	}
	var doc struct {
		Root struct {
			NodeID int `json:"nodeId"`
		} `json:"root"`
	}
	if err := json.Unmarshal(docRaw, &doc); err != nil {
		return err
	}
	qRaw, err := p.conn.Call(ctx, p.session, "DOM.querySelector", map[string]any{
		"nodeId":   doc.Root.NodeID,
		"selector": fmt.Sprintf(`[data-st-ref="%d"]`, ref),
	})
	if err != nil {
		return err
	}
	var q struct {
		NodeID int `json:"nodeId"`
	}
	if err := json.Unmarshal(qRaw, &q); err != nil || q.NodeID == 0 {
		return fmt.Errorf("field %d not found for the upload", ref)
	}
	if _, err := p.conn.Call(ctx, p.session, "DOM.setFileInputFiles", map[string]any{
		"files":  paths,
		"nodeId": q.NodeID,
	}); err != nil {
		return fmt.Errorf("this browser cannot take a file into a form: %w", err)
	}
	return p.read(ctx)
}
