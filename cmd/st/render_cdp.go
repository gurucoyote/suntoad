package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gurucoyote/suntoad/internal/browser"
	"github.com/gurucoyote/suntoad/internal/render/cdp"
)

// cdpSession is one page read through the DevTools Protocol, together with the
// browser that read it: started by us unless the caller named one.
type cdpSession struct {
	page *cdp.Page
	svc  *cdp.Service
	note string
	// endpoint is where the browser answers: a buffer opened later goes there
	// too, so one run has one browser.
	endpoint string
	// extra are the tabs of later buffers; Close takes them with it.
	extra []*cdp.Page
}

// pageSource is what a reading screen needs from a page, in our words: the lines
// with their structure, the title, the address, and the ability to lay out
// again at another width. It is the first cut of the renderer interface
// (suntoad-6ao.5) and deliberately small.
type pageSource interface {
	Lines() []cdp.Line
	Title() string
	URL() string
	Relayout(ctx context.Context, cols int) error
	Navigate(ctx context.Context, url string) error
	Click(ctx context.Context, ref int) error
	SetText(ctx context.Context, ref int, text string) error
	SetChoices(ctx context.Context, ref int, texts []string) error
	SetFiles(ctx context.Context, ref int, paths []string) error
	SubmitField(ctx context.Context, ref int) error
	RefGen() int
	Browser() string
	// HTML is the page as it stands after its scripts ran: what a document is
	// built from.
	HTML(ctx context.Context) (string, error)
}

// Lines, Title, URL, Relayout and Browser make the session a pageSource.
func (s *cdpSession) Lines() []cdp.Line                            { return s.page.Lines() }
func (s *cdpSession) Title() string                                { return s.page.Title() }
func (s *cdpSession) URL() string                                  { return s.page.URL() }
func (s *cdpSession) Relayout(ctx context.Context, c int) error    { return s.page.Relayout(ctx, c) }
func (s *cdpSession) Browser() string                              { return s.svc.Browser }
func (s *cdpSession) Navigate(ctx context.Context, u string) error { return s.page.Navigate(ctx, u) }
func (s *cdpSession) Click(ctx context.Context, ref int) error     { return s.page.Click(ctx, ref) }
func (s *cdpSession) SetText(ctx context.Context, ref int, text string) error {
	return s.page.SetText(ctx, ref, text)
}
func (s *cdpSession) SetChoices(ctx context.Context, ref int, texts []string) error {
	return s.page.SetChoices(ctx, ref, texts)
}
func (s *cdpSession) SetFiles(ctx context.Context, ref int, paths []string) error {
	return s.page.SetFiles(ctx, ref, paths)
}
func (s *cdpSession) SubmitField(ctx context.Context, ref int) error {
	return s.page.SubmitField(ctx, ref)
}
func (s *cdpSession) RefGen() int { return s.page.RefGen() }
func (s *cdpSession) HTML(ctx context.Context) (string, error) {
	return s.page.HTML(ctx)
}

// cdpAddress turns a path on disk into a file:// address. The browser reads
// addresses, not paths: `st --cdp testdata/probe.html` showed nothing at all
// before this (measured 2026-11-27).
func cdpAddress(target string) string {
	if target == "" || strings.HasPrefix(target, "file://") || browser.IsURL(target) {
		return target
	}
	abs, err := filepath.Abs(target)
	if err != nil {
		return target
	}
	if _, err := os.Stat(abs); err != nil {
		return target
	}
	return "file://" + abs
}

// NewPage opens another buffer on the same browser and reads it.
func (s *cdpSession) NewPage(ctx context.Context, target string, cols int) (*cdp.Page, error) {
	page, err := cdp.Open(ctx, s.endpoint, target, cols)
	if err != nil {
		return nil, err
	}
	s.extra = append(s.extra, page)
	return page, nil
}

// Close ends the page, then the browser we started. A browser the caller named
// stays: it is not ours to stop.
func (s *cdpSession) Close() {
	if s == nil {
		return
	}
	for _, p := range s.extra {
		_ = p.Close()
	}
	s.extra = nil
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

	target = cdpAddress(target)
	statusLine("cdp: reading " + target)
	start := time.Now()
	session.endpoint = session.svc.Endpoint
	session.page, err = cdp.Open(ctx, session.svc.Endpoint, target, cols)
	if err != nil {
		session.Close()
		return nil, err
	}
	session.note = fmt.Sprintf("%s, %d lines in %.1f s", session.note, len(session.page.Lines()), time.Since(start).Seconds())
	return session, nil
}
