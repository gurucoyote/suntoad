package main

// The reader of a buffer is looked up by name. A buffer carries the name
// ("engine", "cdp"), the app carries the table, and loading asks the table: a
// third reader is one entry, not another branch in the loading path
// (suntoad-y29).
//
// The connections live in the entries: two buffers with the same name share a
// session, two with different names do not.

import (
	"context"
	"fmt"
	"strings"

	"github.com/gurucoyote/suntoad/fetch"
	"github.com/gurucoyote/suntoad/internal/browser"
)

// renderer is one way of getting HTML into lines.
type renderer interface {
	// Name is the key a buffer carries.
	Name() string
	// Label is what the status line calls it.
	Label() string
	// Load reads target and lays it out for cols columns.
	Load(ctx context.Context, target, dir string, cols int, log func(string)) (*browser.Page, error)
}

// engineRenderer is our own browser: it fetches the bytes and lays them out.
type engineRenderer struct{ sess *fetch.Session }

func (r *engineRenderer) Name() string  { return "engine" }
func (r *engineRenderer) Label() string { return "engine" }

func (r *engineRenderer) Load(ctx context.Context, target, dir string, cols int, log func(string)) (*browser.Page, error) {
	return browser.LoadWith(ctx, r.sess, target, cols, log)
}

// cdpRenderer is the headless browser: obscura builds the DOM and our engine
// lays its HTML out. Obscura is started on first use and then shared by every
// buffer that reads this way.
type cdpRenderer struct {
	sess   *cdpSession
	engine *fetch.Session
}

func (r *cdpRenderer) Name() string  { return "cdp" }
func (r *cdpRenderer) Label() string { return "cdp (obscura)" }

func (r *cdpRenderer) Load(ctx context.Context, target, dir string, cols int, log func(string)) (*browser.Page, error) {
	if log != nil {
		log("cdp: " + target)
	}
	if r.sess == nil {
		sess, err := openCDP(ctx, "", target, cols)
		if err != nil {
			return nil, err
		}
		r.sess = sess
	} else if err := r.sess.Navigate(ctx, cdpAddress(target)); err != nil {
		return nil, err
	}
	html, err := r.sess.page.HTML(ctx)
	if err != nil {
		return nil, fmt.Errorf("cdp: HTML: %w", err)
	}
	base := r.sess.page.URL()
	if base == "" {
		base = cdpAddress(target)
	}
	return browser.LoadHTML(ctx, r.engine, base, html, r.sess.page.Title(), cols, log)
}

// registerWays fills the table of readers this run offers.
func (a *app) registerWays() {
	a.ways = map[string]renderer{
		"engine": &engineRenderer{sess: a.sess},
		"cdp":    &cdpRenderer{engine: a.sess},
		"shell":  &shellRenderer{engine: a.sess},
	}
	if a.defaultWay == "" {
		a.defaultWay = "engine"
	}
}

// wayName names a reader for people; an unknown name is said as it is.
func (a *app) wayName(name string) string {
	if r, ok := a.ways[name]; ok && r != nil {
		return r.Label()
	}
	if name == "" {
		return "engine"
	}
	return name
}

// wayOf says which reader the buffer in front asks for.
func (a *app) wayOf() string {
	if len(a.bufs) > 0 && a.cur < len(a.bufs) && a.bufs[a.cur] != nil && a.bufs[a.cur].way != "" {
		return a.bufs[a.cur].way
	}
	return a.wayForNewBuffer()
}

// rendererFor answers the entry a buffer's name stands for. An unknown name
// falls back to the engine, because a buffer must always be readable.
func (a *app) rendererFor(name string) renderer {
	if r, ok := a.ways[name]; ok && r != nil {
		return r
	}
	if r, ok := a.ways["engine"]; ok && r != nil {
		return r
	}
	// No table at all (a test, or a run that never registered): the engine is
	// always there, because it is only a session and a layout.
	return &engineRenderer{sess: a.sess}
}

// loadWay reads target with the reader the buffer asks for.
func (a *app) loadWay(ctx context.Context, way, target string, cols int, log func(string)) (*browser.Page, error) {
	r := a.rendererFor(way)
	if r == nil {
		return nil, fmt.Errorf("keine Leseweise eingerichtet")
	}
	dir := ""
	if len(a.bufs) > 0 && a.cur < len(a.bufs) && a.bufs[a.cur] != nil {
		dir = a.bufs[a.cur].dir
	}
	return r.Load(ctx, target, dir, cols, log)
}

// setWay switches the buffer in front to another reader. The page is not
// fetched again here: :r does that, in the new way.
func (a *app) setWay(way string) {
	if len(a.bufs) == 0 || a.cur >= len(a.bufs) {
		a.msg = "no buffer, no reading way"
		return
	}
	if _, ok := a.ways[way]; !ok {
		a.msg = "this reading way does not exist: " + way
		return
	}
	was := a.bufs[a.cur].way
	a.bufs[a.cur].way = way
	if was == way {
		a.msg = "this buffer already reads with " + a.wayName(way)
		return
	}
	a.msg = "this buffer now reads with " + a.wayName(way) + " - :r loads the page again"
}

// wayLabel is the short mark the buffer list shows next to a buffer.
func (a *app) wayLabel(way string) string {
	if r, ok := a.ways[way]; ok && r != nil {
		return r.Name()
	}
	if way == "" {
		return "engine"
	}
	return way
}

// wayForNewBuffer is the way a freshly opened buffer reads: the run's default.
func (a *app) wayForNewBuffer() string {
	if a.defaultWay != "" {
		return a.defaultWay
	}
	return "engine"
}

// waySummary names the ways for the help page.
func (a *app) waySummary() string {
	names := make([]string, 0, len(a.ways))
	for _, key := range []string{"engine", "cdp", "shell"} {
		if _, ok := a.ways[key]; ok {
			names = append(names, a.wayName(key))
		}
	}
	return strings.Join(names, ", ")
}
