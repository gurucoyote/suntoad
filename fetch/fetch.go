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
	"bytes"
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"
	"sync"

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

	// mu guards what the transport records and the language the session asks
	// for: a page fetched in one goroutine must not be read by another.
	mu       sync.Mutex
	lastLang string // Content-Language of the most recent answer
	wantLang string // what Accept-Language carries, when the host set one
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
	s := &Session{eng: engine.New()}
	s.installTransport()
	return s
}

// NewWith wraps an engine a host has configured itself, for its UserAgent,
// its limits or a client of its own. The session does not copy the engine.
func NewWith(e *engine.Engine) *Session {
	s := &Session{eng: e}
	s.installTransport()
	return s
}

// installTransport puts a wrapper under the engine's client. The engine keeps
// its headers and its cookie jar; the wrapper does two things the engine does
// not: it sends the language the host asked for, and it remembers the language
// the server answered in. Content-Language never reaches the Document (the
// engine only passes Cross-Origin-Isolation through), and a PDF without a
// language cannot be read aloud in the right voice.
func (s *Session) installTransport() {
	base := http.DefaultTransport
	if s.eng.Client != nil && s.eng.Client.Transport != nil {
		base = s.eng.Client.Transport
	}
	if s.eng.Client == nil {
		s.eng.Client = &http.Client{}
	}
	s.eng.Client.Transport = &recorder{session: s, base: base}
}

// recorder is the transport wrapper: one request, two headers.
type recorder struct {
	session *Session
	base    http.RoundTripper
}

func (r *recorder) RoundTrip(req *http.Request) (*http.Response, error) {
	r.session.mu.Lock()
	lang := r.session.wantLang
	r.session.mu.Unlock()
	if lang != "" && req.Header.Get("Accept-Language") == "" {
		req = req.Clone(req.Context())
		req.Header.Set("Accept-Language", lang)
	}
	res, err := r.base.RoundTrip(req)
	if err == nil && res != nil {
		if got := res.Header.Get("Content-Language"); got != "" {
			r.session.mu.Lock()
			r.session.lastLang = got
			r.session.mu.Unlock()
		}
	}
	return res, err
}

// SetLanguage is the language the session asks pages for: it goes out as
// Accept-Language on every request, and it is the last answer when a page names
// no language of its own (empty clears it).
func (s *Session) SetLanguage(tag string) {
	s.mu.Lock()
	s.wantLang = strings.TrimSpace(tag)
	s.mu.Unlock()
}

// Language is what SetLanguage set.
func (s *Session) Language() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.wantLang
}

// AnswerLanguage is the Content-Language of the most recent answer, empty when
// the server named none. It is cleared before every Get, so it always belongs
// to the page that was just fetched.
func (s *Session) AnswerLanguage() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastLang
}

// forgetLanguage clears the recorded header, so a page that names no language
// cannot inherit the previous page's.
func (s *Session) forgetLanguage() {
	s.mu.Lock()
	s.lastLang = ""
	s.mu.Unlock()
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
	s.forgetLanguage()
	return s.eng.Fetch(ctx, rawurl)
}

// GetRaw fetches an address without reading the answer as a page. It is there
// for formats that are not HTML - a PDF today, docx and EPUB next -, whose bytes
// have to reach their own reader unchanged. Cookies and redirects work as in
// Get, and the URL returned is the one after them.
//
// An answer larger than maxBodyBytes is refused rather than cut: half a PDF is
// not a PDF, and a reader that silently gets the first 32 MB would report a
// damaged document instead of a big one.
func (s *Session) GetRaw(ctx context.Context, rawurl string) ([]byte, string, error) {
	s.forgetLanguage()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawurl, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", s.eng.UserAgent)
	req.Header.Set("Accept", "*/*")

	resp, err := s.eng.Client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes+1))
	if err != nil {
		return nil, "", err
	}
	if len(raw) > maxBodyBytes {
		return nil, "", fmt.Errorf("%s: answer larger than %d bytes", rawurl, maxBodyBytes)
	}
	final := rawurl
	if resp.Request != nil && resp.Request.URL != nil {
		final = resp.Request.URL.String()
	}
	return raw, final, nil
}

// Post submits a form the visitor filled: the values are sent as
// application/x-www-form-urlencoded, redirects are followed (including the
// 303 that turns a POST into a GET), and the answer becomes the document.
//
// The body is taken as UTF-8. A page answered in another charset is still
// readable after a GET - the engine decodes it - but a POST answer is not
// decoded here; that is a known gap, not a silent one.
func (s *Session) Post(ctx context.Context, rawurl string, form url.Values) (*engine.Document, error) {
	s.forgetLanguage()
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
	return s.answer(req, rawurl)
}

// File is one file a form sends: the name of the input, the name of the file and
// its bytes.
type File struct {
	Field string // the input's name attribute
	Name  string // the file's own name, as the server sees it
	Data  []byte
	// Type is the media type; empty means sniffed from the bytes.
	Type string
}

// PostMultipart submits a form that carries a file. The rest of the form goes
// with it as ordinary parts, and the answer is read the way Post reads it.
//
// Why not urlencoded: a file cannot travel in a query string. An input of type
// file is the one control that makes a form multipart on its own (measured
// 2026-12-01, suntoad-p39).
func (s *Session) PostMultipart(ctx context.Context, rawurl string, form url.Values, files []File) (*engine.Document, error) {
	s.forgetLanguage()
	if form == nil {
		form = url.Values{}
	}
	var body bytes.Buffer
	mp := multipart.NewWriter(&body)
	for k, vs := range form {
		for _, v := range vs {
			if err := mp.WriteField(k, v); err != nil {
				return nil, err
			}
		}
	}
	for _, f := range files {
		if f.Field == "" || f.Name == "" {
			continue
		}
		h := make(textproto.MIMEHeader)
		h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="%s"`, escapeQuotes(f.Field), escapeQuotes(f.Name)))
		typ := f.Type
		if typ == "" {
			typ = http.DetectContentType(f.Data)
		}
		h.Set("Content-Type", typ)
		part, err := mp.CreatePart(h)
		if err != nil {
			return nil, err
		}
		if _, err := part.Write(f.Data); err != nil {
			return nil, err
		}
	}
	if err := mp.Close(); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawurl, &body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", s.eng.UserAgent)
	req.Header.Set("Content-Type", mp.FormDataContentType())
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	return s.answer(req, rawurl)
}

// escapeQuotes protects a name that carries a quote or a line break, which a
// Content-Disposition header cannot hold raw.
func escapeQuotes(s string) string {
	r := strings.NewReplacer("\\", "\\\\", `"`, "\\\"", "\n", " ", "\r", " ")
	return r.Replace(s)
}

// answer sends a built request and reads the answer as a document.
func (s *Session) answer(req *http.Request, rawurl string) (*engine.Document, error) {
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
