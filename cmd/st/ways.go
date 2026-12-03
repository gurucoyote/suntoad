package main

// A buffer reads either with our own browser (the engine) or through the
// headless one (obscura via CDP). Which one is the buffer's own business: one
// buffer can show a page obscura rendered while another shows one the engine
// laid out (suntoad-y29). The way travels with the buffer, so :b returns to a
// page in the way it was read.

import (
	"context"
	"fmt"
	"strings"

	"suntoad/internal/browser"
)

// wayName is what the list and the status line call a way.
func wayName(way string) string {
	if way == "cdp" {
		return "cdp (obscura)"
	}
	return "engine"
}

// wayOf says how the buffer in front reads.
func (a *app) wayOf() string {
	if len(a.bufs) > 0 && a.cur < len(a.bufs) && a.bufs[a.cur] != nil && a.bufs[a.cur].way != "" {
		return a.bufs[a.cur].way
	}
	if a.defaultWay != "" {
		return a.defaultWay
	}
	return "engine"
}

// loadWay reads target the way this buffer reads: the engine fetches the bytes
// and lays them out, cdp lets obscura build the DOM and lays out its HTML.
func (a *app) loadWay(ctx context.Context, way, target string, cols int, log func(string)) (*browser.Page, error) {
	if way != "cdp" {
		return browser.LoadWith(ctx, a.sess, target, cols, log)
	}
	if log != nil {
		log("cdp: " + target)
	}
	if a.cdp == nil {
		sess, err := openCDP(ctx, "", target, cols)
		if err != nil {
			return nil, err
		}
		a.cdp = sess
	} else if err := a.cdp.Navigate(ctx, cdpAddress(target)); err != nil {
		return nil, err
	}
	html, err := a.cdp.page.HTML(ctx)
	if err != nil {
		return nil, fmt.Errorf("cdp: HTML: %w", err)
	}
	base := a.cdp.page.URL()
	if base == "" {
		base = cdpAddress(target)
	}
	return browser.LoadHTML(ctx, a.sess, base, html, a.cdp.page.Title(), cols, log)
}

// setWay switches the buffer in front to the other reader. The page is not
// fetched again here: R does that, in the new way.
func (a *app) setWay(way string) {
	if len(a.bufs) == 0 || a.cur >= len(a.bufs) {
		a.msg = "kein Puffer, keine Leseweise"
		return
	}
	was := a.bufs[a.cur].way
	a.bufs[a.cur].way = way
	if was == way {
		a.msg = "dieser Puffer liest schon mit " + wayName(way)
		return
	}
	a.msg = "dieser Puffer liest jetzt mit " + wayName(way) + " - :r lädt die Seite neu"
}

// wayLabel is the short mark the buffer list shows next to a buffer.
func wayLabel(way string) string {
	if way == "cdp" {
		return "cdp"
	}
	return "engine"
}

// wayForNewBuffer is the way a freshly opened buffer reads: the run's default,
// unless the visitor said otherwise for this buffer before.
func (a *app) wayForNewBuffer() string {
	if a.defaultWay != "" {
		return a.defaultWay
	}
	return "engine"
}

// waySummary names both ways for the help page.
func waySummary() string { return strings.Join([]string{wayName("engine"), wayName("cdp")}, ", ") }
