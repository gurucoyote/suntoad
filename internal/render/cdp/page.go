package cdp

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// pxPerCol is how wide one terminal column is taken to be, the same value the
// engine path uses for its viewport.
const pxPerCol = 8.0

// Page is one open document read through CDP.
type Page struct {
	conn    *Conn
	session string
	target  string
	url     string
	title   string
	lines   []Line
	cols    int
	// refGen counts the reads that changed the page. A Ref survives a relayout
	// (its number lives on the element), so a new width does not count as a
	// change; only a new page or a click that rewrote the DOM does.
	refGen int
	// browser is the name the endpoint gave itself, for the status line.
	browser string
}

// HTML is the page as it stands now, after scripts ran: the live DOM, not the
// bytes the server sent. That is what makes a tagged PDF from a script-built
// page possible (suntoad-6ao.5).
func (p *Page) HTML(ctx context.Context) (string, error) {
	expr := `(() => {
  const dt = document.doctype ? new XMLSerializer().serializeToString(document.doctype) : '';
  const html = document.documentElement ? document.documentElement.outerHTML : '';
  return (dt ? dt + '\n' : '') + html;
})()`
	raw, err := p.conn.Call(ctx, p.session, "Runtime.evaluate", map[string]any{
		"expression":    expr,
		"returnByValue": true,
	})
	if err != nil {
		return "", err
	}
	var res struct {
		Result struct {
			Value     string `json:"value"`
			Subtype   string `json:"subtype"`
			ClassName string `json:"className"`
		} `json:"result"`
		Exception struct {
			Text string `json:"text"`
		} `json:"exceptionDetails"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return "", err
	}
	if res.Exception.Text != "" {
		return "", fmt.Errorf("the page could not be read as HTML: %s", res.Exception.Text)
	}
	if res.Result.Value == "" {
		return "", fmt.Errorf("the page gave no HTML")
	}
	return res.Result.Value, nil
}

// Browser names the browser behind the page, as far as it says so.
func (p *Page) Browser() string { return p.browser }

// Open creates a tab, attaches to it, sets the viewport to cols columns, loads
// url and reads the page.
func Open(ctx context.Context, endpoint, target string, cols int) (*Page, error) {
	conn, err := Dial(ctx, endpoint)
	if err != nil {
		return nil, err
	}
	p := &Page{conn: conn, cols: cols}
	if err := p.load(ctx, target); err != nil {
		conn.Close()
		return nil, err
	}
	return p, nil
}

// load does the steps one page needs: target, session, domains, viewport,
// navigation, wait for load, read.
func (p *Page) load(ctx context.Context, target string) error {
	raw, err := p.conn.Call(ctx, "", "Target.createTarget", map[string]any{"url": "about:blank"})
	if err != nil {
		return fmt.Errorf("could not open a tab: %w", err)
	}
	var created struct {
		TargetID string `json:"targetId"`
	}
	if err := json.Unmarshal(raw, &created); err != nil {
		return err
	}
	p.target = created.TargetID
	raw, err = p.conn.Call(ctx, "", "Target.attachToTarget", map[string]any{"targetId": p.target, "flatten": true})
	if err != nil {
		return fmt.Errorf("could not attach to the tab: %w", err)
	}
	var attached struct {
		SessionID string `json:"sessionId"`
	}
	if err := json.Unmarshal(raw, &attached); err != nil {
		return err
	}
	p.session = attached.SessionID

	for _, step := range []struct {
		method string
		params any
	}{
		{"Page.enable", nil},
		{"Accessibility.enable", map[string]any{}},
		{"Lifecycle.enable", map[string]any{}},
		{"Emulation.setDeviceMetricsOverride", map[string]any{
			"width":             int(float64(p.cols) * pxPerCol),
			"height":            1000,
			"deviceScaleFactor": 1,
			"mobile":            false,
		}},
	} {
		if _, err := p.conn.Call(ctx, p.session, step.method, step.params); err != nil {
			// A browser without Lifecycle is still usable: only the load wait
			// gets coarser.
			if step.method == "Lifecycle.enable" {
				continue
			}
			return fmt.Errorf("%s failed: %w", step.method, err)
		}
	}

	return p.navigateAndWait(ctx, target)
}

// Navigate goes to another address in the same tab and reads it. Following a
// link and going back both need it.
func (p *Page) Navigate(ctx context.Context, target string) error {
	p.lines = nil
	p.url = ""
	return p.navigateAndWait(ctx, target)
}

// navigateAndWait starts the navigation and waits for its load: a redirect chain
// is not settled when Page.navigate returns (measured on the engine side, and it
// is the same protocol here).
func (p *Page) navigateAndWait(ctx context.Context, target string) error {
	if _, err := p.conn.Call(ctx, p.session, "Page.navigate", map[string]any{"url": target}); err != nil {
		return fmt.Errorf("could not load %s: %w", target, err)
	}
	waitCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	if _, err := p.conn.WaitEvent(waitCtx, "Page.loadEventFired", p.session); err != nil {
		// A page that never fires load (a download, a script that holds it)
		// still has text worth reading: say so instead of failing.
		return fmt.Errorf("%s did not finish loading: %w", target, err)
	}
	return p.read(waitCtx)
}

// read pulls the accessibility tree and the document, and builds the lines.
func (p *Page) read(ctx context.Context) error {
	// A page that is still changing gives half a page: wait for the DOM to
	// settle before reading it (suntoad-6ao.9). The wait has a floor as well as
	// a quiet window, because content that arrives on a timer (measured: 800 ms
	// on a local page) is not a mutation yet when the quiet window first ends.
	return p.readOnce(ctx)
}

// readOnce is one pass: settle, then build the lines from the DOM.
func (p *Page) readOnce(ctx context.Context) error {
	p.settle(ctx)
	// A browser that has not laid out yet reports paragraphs but no line boxes
	// (measured 2026-11-27: 7 lines from a fresh obscura, 20 from one that had
	// painted). Page.getLayoutMetrics forces the layout without a screenshot.
	p.forceLayout(ctx)
	tree, err := p.axTree(ctx)
	if err != nil {
		return err
	}
	if !hasLineBoxes(tree.Nodes) {
		time.Sleep(120 * time.Millisecond)
		p.forceLayout(ctx)
		if again, err := p.axTree(ctx); err == nil && hasLineBoxes(again.Nodes) {
			tree = again
		}
	}
	// The DOM carries the structure in every browser; the accessibility tree
	// does not (Obscura: no line boxes, no heading role). So DOM first, tree as
	// the fallback.
	if raw, err := p.conn.Call(ctx, p.session, "Runtime.evaluate", map[string]any{
		"expression":    domScript,
		"returnByValue": true,
	}); err == nil {
		var res struct {
			Result struct {
				Value json.RawMessage `json:"value"`
			} `json:"result"`
		}
		if json.Unmarshal(raw, &res) == nil && len(res.Result.Value) > 0 {
			p.lines = linesFromDOM(res.Result.Value)
			p.refGen++
		}
	}
	if len(p.lines) == 0 {
		hrefs := map[int]string{}
		if raw, err := p.conn.Call(ctx, p.session, "DOM.getDocument", map[string]any{"depth": -1, "pierce": false}); err == nil {
			hrefs = hrefsFromDOM(raw)
		}
		p.lines = linesFromTree(tree.Nodes, hrefs)
	}
	if !hasLineBoxes(tree.Nodes) {
		// No line boxes: the browser gave blocks, so the wrapping is ours.
		p.lines = wrapLines(p.lines, p.cols)
	}

	// Title and address come from the document, so a page that names itself in
	// a heading and not in the title still has the right address.
	if raw, err := p.conn.Call(ctx, p.session, "Runtime.evaluate", map[string]any{
		"expression":    "[document.title, location.href]",
		"returnByValue": true,
	}); err == nil {
		var res struct {
			Result struct {
				Value []string `json:"value"`
			} `json:"result"`
		}
		if json.Unmarshal(raw, &res) == nil && len(res.Result.Value) == 2 {
			p.title, p.url = res.Result.Value[0], res.Result.Value[1]
		}
	}
	if p.title == "" {
		for _, n := range tree.Nodes {
			if n.role() == "RootWebArea" && n.Name.Value != "" {
				p.title = n.Name.Value
				break
			}
		}
	}
	return nil
}

// forceLayout makes the browser lay the page out: the accessibility tree only
// carries InlineTextBox nodes after a layout pass.
func (p *Page) forceLayout(ctx context.Context) {
	_, _ = p.conn.Call(ctx, p.session, "Page.getLayoutMetrics", map[string]any{})
}

// axTree fetches and decodes the accessibility tree.
func (p *Page) axTree(ctx context.Context) (struct {
	Nodes []axNode `json:"nodes"`
}, error) {
	var tree struct {
		Nodes []axNode `json:"nodes"`
	}
	raw, err := p.conn.Call(ctx, p.session, "Accessibility.getFullAXTree", map[string]any{})
	if err != nil {
		return tree, fmt.Errorf("no accessibility tree: %w", err)
	}
	if err := json.Unmarshal(raw, &tree); err != nil {
		return tree, err
	}
	return tree, nil
}

// settle waits until the document stops changing, best effort: a page that
// never calms down is read anyway, after the ceiling inside the script.
func (p *Page) settle(ctx context.Context) {
	wait, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	_, _ = p.conn.Call(wait, p.session, "Runtime.evaluate", map[string]any{
		"expression":    settleScript,
		"awaitPromise":  true,
		"returnByValue": true,
	})
}

// RefGen is the read a Ref belongs to. Whoever holds a Ref compares this before
// acting on it: the same number means the element is from the page as it stands.
// A relayout keeps the number, because the Refs themselves survive it.
func (p *Page) RefGen() int { return p.refGen }

// Click acts on the element a Ref points at - a button, a summary, a link
// without href. It is how a page that reacts in JavaScript is operated, where
// there is no address to navigate to.
func (p *Page) Click(ctx context.Context, ref int) error {
	expr := fmt.Sprintf("(() => { const e = document.querySelector('[data-st-ref=\"%d\"]'); if (!e) return false; e.click(); return true; })()", ref)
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
	if err := json.Unmarshal(raw, &res); err != nil {
		return err
	}
	if !res.Result.Value {
		return fmt.Errorf("element %d is not on the page any more - read it again", ref)
	}
	// A click may load a page or change it in place; either way what counts is
	// the DOM once it is quiet again.
	// A click that loads a page fires load; one that changes the page in place
	// does not, so the wait is short and the settle below does the rest.
	wait, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	_, _ = p.conn.WaitEvent(wait, "Page.loadEventFired", p.session)
	cancel()
	p.lines = nil
	// A click changed the page, so the read counts: a Ref taken before it belongs
	// to the page as it was.
	return p.read(ctx)
}

// Relayout sets a new viewport width and reads the page again. Used on a
// terminal resize, so the text rewraps without loading the page again.
func (p *Page) Relayout(ctx context.Context, cols int) error {
	if cols < 20 {
		cols = 20
	}
	p.cols = cols
	if _, err := p.conn.Call(ctx, p.session, "Emulation.setDeviceMetricsOverride", map[string]any{
		"width":             int(float64(cols) * pxPerCol),
		"height":            1000,
		"deviceScaleFactor": 1,
		"mobile":            false,
	}); err != nil {
		return err
	}
	// A relayout is a new width on the same page: the Refs stay valid, so the
	// generation stays too and a key pressed afterwards is not refused.
	gen := p.refGen
	if err := p.read(ctx); err != nil {
		return err
	}
	p.refGen = gen
	return nil
}

// URL is the address the page ended up at.
func (p *Page) URL() string { return p.url }

// Title is the document's title.
func (p *Page) Title() string { return p.title }

// Lines is what was read.
func (p *Page) Lines() []Line { return p.lines }

// Close closes the tab and the connection.
func (p *Page) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if p.target != "" {
		_, _ = p.conn.Call(ctx, "", "Target.closeTarget", map[string]any{"targetId": p.target})
	}
	return p.conn.Close()
}
