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
// which is what a person pressing Enter in the field would get.
func (p *Page) SubmitField(ctx context.Context, ref int) error {
	expr := fmt.Sprintf(`(() => {
  const e = document.querySelector('[data-st-ref=\"%d\"]');
  if (!e) return false;
  const form = e.form || (e.closest ? e.closest('form') : null);
  if (form && form.requestSubmit) { form.requestSubmit(); return true; }
  if (form && form.submit) { form.submit(); return true; }
  e.dispatchEvent(new KeyboardEvent('keydown', {key: 'Enter', code: 'Enter', keyCode: 13, bubbles: true}));
  return true;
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
			Value bool `json:"value"`
		} `json:"result"`
	}
	if json.Unmarshal(raw, &res) != nil || !res.Result.Value {
		return fmt.Errorf("field %d is not on the page any more - read it again", ref)
	}
	wait, cancel := context.WithTimeout(ctx, 5*time.Second)
	_, _ = p.conn.WaitEvent(wait, "Page.loadEventFired", p.session)
	cancel()
	p.lines = nil
	return p.read(ctx)
}
