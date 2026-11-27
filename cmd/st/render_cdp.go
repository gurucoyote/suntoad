package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"suntoad/internal/render/cdp"
)

// cdpSession is one page read through the DevTools Protocol, together with the
// browser that read it: started by us unless the caller named one.
type cdpSession struct {
	page *cdp.Page
	svc  *cdp.Service
	note string
}

// Close ends the page, then the browser we started. A browser the caller named
// stays: it is not ours to stop.
func (s *cdpSession) Close() {
	if s == nil {
		return
	}
	if s.page != nil {
		_ = s.page.Close()
	}
	s.svc.Stop()
}

// openCDP reads a page through CDP. Without an endpoint obscura is started and
// stopped again: obscura is the headless default, Chrome the exception the
// caller names (suntoad-6ao.1, suntoad-6ao.6).
func openCDP(ctx context.Context, endpoint, target string, cols int) (*cdpSession, error) {
	if endpoint == "" {
		endpoint = os.Getenv("SUNTOAD_CDP_URL")
	}
	session := &cdpSession{}
	var err error
	if endpoint == "" {
		start := time.Now()
		statusLine("cdp: starting obscura")
		session.svc, err = cdp.Launch(ctx)
		if err != nil {
			return nil, err
		}
		session.note = fmt.Sprintf("%s started in %.1f s", session.svc.Browser, time.Since(start).Seconds())
	} else {
		session.svc, err = cdp.Attach(ctx, endpoint)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", endpoint, err)
		}
		session.note = fmt.Sprintf("%s at %s", session.svc.Browser, endpoint)
	}

	statusLine("cdp: reading " + target)
	start := time.Now()
	session.page, err = cdp.Open(ctx, session.svc.Endpoint, target, cols)
	if err != nil {
		session.Close()
		return nil, err
	}
	session.note = fmt.Sprintf("%s, %d lines in %.1f s", session.note, len(session.page.Lines()), time.Since(start).Seconds())
	return session, nil
}
