// Package fetch is the browser's way to a page: one session, one cookie jar,
// redirects followed, GET and form POST.
//
// It does not fetch by itself: the engine's own client does, and the session
// wraps it. That is the point - the cookies a POST receives are the ones the
// next GET carries, because both go through the same jar. A session needs no
// change in the engine, and the day the engine grows its own session type,
// this package is where it gets swapped.
package fetch

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/go-webengine/engine"
	"github.com/go-webengine/engine/dom"
)

// maxBodyBytes is the most this package reads of any answer; the engine uses
// the same bound for a page.
const maxBodyBytes = 32 << 20

// Session is one browsing session: an engine, its HTTP client and the cookie
// jar that client keeps.
type Session struct {
	eng   *engine.Engine
	store Store
}

// Store is where a host keeps what a page's own scripts write into
// localStorage, so it survives between runs. The engine keeps that area
// inside one document's JS session and exports nothing of it (measured
// 2026-11-19), so the values are read out with an eval and put back with a
// script at the top of the page.
type Store interface {
	// Prelude is a script to run before the page's own scripts, empty when
	// nothing is stored for the origin.
	Prelude(origin string) string
	// SetStorage replaces the values stored for an origin.
	SetStorage(origin string, values map[string]string)
}

// New returns a session with the engine's defaults: a browser-like client
// (TLS fingerprint, cookie jar, at most ten redirects) and the engine's
// User-Agent.
func New() *Session {
	return &Session{eng: engine.New()}
}

// NewWith wraps an engine a host has configured itself, for its UserAgent,
// its limits or a client of its own. The session does not copy the engine.
func NewWith(e *engine.Engine) *Session {
	return &Session{eng: e}
}

// SetStore hands the session the place to keep page storage.
func (s *Session) SetStore(st Store) { s.store = st }

// Store is the configured store, nil when the session keeps nothing.
func (s *Session) Store() Store { return s.store }

// Engine exposes the engine, for layout and rendering.
func (s *Session) Engine() *engine.Engine { return s.eng }

// Client exposes the HTTP client, so a host can set its timeout or replace
// the transport. The cookie jar must stay.
func (s *Session) Client() *http.Client { return s.eng.Client }

// SetUserAgent sets the User-Agent every request carries. Without a call the
// engine's own default stays in place. Two places keep their own value and are
// not affected, by design: the retry after a bot refusal sends a fallback
// agent, and scripts that read navigator.userAgent see the set value.
func (s *Session) SetUserAgent(ua string) {
	if ua != "" {
		s.eng.UserAgent = ua
	}
}

// UserAgent is what the next request will carry.
func (s *Session) UserAgent() string { return s.eng.UserAgent }

// SetFileRoot tells the engine where a local document lives, so that relative
// references in it - an image, a stylesheet - resolve against that directory
// instead of being dropped. Measured 2026-11-19: without it an <img src="bild.png">
// in a local file never loaded, so the text layer had no picture and the PDF had
// no image either.
func (s *Session) SetFileRoot(dir string) { s.eng.FileRoot = dir }

// Get fetches a page. Redirects are followed and the document's URL is the
// one after them; cookies from the answer stay in the session's jar. A 404 or
// a 500 is NOT an error: the body is parsed as a document, as a browser
// would. Only a transport failure or an unparsable body is.
func (s *Session) Get(ctx context.Context, rawurl string) (*engine.Document, error) {
	return s.eng.Fetch(ctx, rawurl)
}

// Post submits a form the visitor filled: the values are sent as
// application/x-www-form-urlencoded, redirects are followed (including the
// 303 that turns a POST into a GET), and the answer becomes the document.
//
// The body is taken as UTF-8. A page answered in another charset is still
// readable after a GET - the engine decodes it - but a POST answer is not
// decoded here; that is a known gap, not a silent one.
func (s *Session) Post(ctx context.Context, rawurl string, form url.Values) (*engine.Document, error) {
	if form == nil {
		form = url.Values{}
	}
	body := form.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawurl, strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", s.eng.UserAgent)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")

	resp, err := s.eng.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return nil, err
	}
	final := rawurl
	if resp.Request != nil && resp.Request.URL != nil {
		final = resp.Request.URL.String()
	}
	html := string(raw)
	root, err := dom.Parse(html)
	if err != nil {
		return nil, fmt.Errorf("parse answer of %s: %w", final, err)
	}
	return &engine.Document{
		URL:   final,
		Title: dom.Title(root),
		Root:  root,
		HTML:  html,
	}, nil
}
