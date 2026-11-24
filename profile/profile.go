// Package profile keeps what a browsing session should remember between runs:
// cookies, the visited pages and the page-visible storage (localStorage) per
// origin.
//
// The storage part is a workaround around the engine, not a feature of it:
// measured 2026-11-19, the engine's localStorage lives inside one document's
// JS session and is gone by the next document, and nothing of it is exported
// to the host. So the values are read out with an eval after a page settles
// and put back with a script at the top of the page before its own scripts
// run - both measured working.
package profile

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// Entry is one visited page.
type Entry struct {
	Time  time.Time `json:"time"`
	URL   string    `json:"url"`
	Title string    `json:"title"`
}

// Profile is one named profile on disk.
type Profile struct {
	dir     string
	history []Entry
	storage map[string]map[string]string // origin -> key -> value

	mu    sync.Mutex
	jar   *Jar
	dirty bool
}

// historyLimit bounds what is kept on disk; the browser's own back/forward
// list is separate and lives in memory.
const historyLimit = 500

// AppName is the directory the browser keeps its profiles under.
const AppName = "suntoad"

// Dir returns the profile's directory, in the place the operating system
// expects application state: XDG_STATE_HOME under Linux, Application Support
// under macOS, LocalAppData under Windows. SUNTOAD_STATE_HOME overrides the
// base directory on every system, which is what tests and a portable install
// use.
func Dir(name string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("profile: empty name")
	}
	base, err := stateHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, name), nil
}

func stateHome() (string, error) {
	return stateHomeFor(runtime.GOOS, os.Getenv, os.UserHomeDir)
}

// StateHome is stateHome for callers outside the package: the OCR models live
// beside the profiles, in the same root, so a test with its own state home also
// gets its own models.
func StateHome() (string, error) { return stateHome() }

// stateHomeFor is the path decision on its own, so it can be checked for all
// three systems on one machine.
func stateHomeFor(goos string, getenv func(string) string, home func() (string, error)) (string, error) {
	if v := getenv("SUNTOAD_STATE_HOME"); v != "" {
		return filepath.Join(v, AppName), nil
	}
	switch goos {
	case "windows":
		if v := getenv("LOCALAPPDATA"); v != "" {
			return filepath.Join(v, AppName), nil
		}
		h, err := home()
		if err != nil {
			return "", err
		}
		return filepath.Join(h, "AppData", "Local", AppName), nil
	case "darwin":
		h, err := home()
		if err != nil {
			return "", err
		}
		return filepath.Join(h, "Library", "Application Support", AppName), nil
	}
	if v := getenv("XDG_STATE_HOME"); v != "" {
		return filepath.Join(v, AppName), nil
	}
	h, err := home()
	if err != nil {
		return "", err
	}
	return filepath.Join(h, ".local", "state", AppName), nil
}

// Open loads the profile name, creating its directory when it does not exist.
// A missing or unreadable file starts empty; a profile is a convenience, not
// something the browser refuses to start without.
func Open(name string) (*Profile, error) {
	dir, err := Dir(name)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	p := &Profile{dir: dir, storage: map[string]map[string]string{}, jar: newJar()}
	p.loadCookies()
	p.loadHistory()
	p.loadStorage()
	return p, nil
}

// Name is the profile's directory name.
func (p *Profile) Name() string { return filepath.Base(p.dir) }

// Dir is where the profile keeps its files.
func (p *Profile) Dir() string { return p.dir }

// Jar is the cookie jar to hand to the HTTP client.
func (p *Profile) Jar() *Jar { return p.jar }

func (p *Profile) path(file string) string { return filepath.Join(p.dir, file) }

func (p *Profile) loadCookies() {
	b, err := os.ReadFile(p.path("cookies.json"))
	if err != nil {
		return
	}
	var list []storedCookie
	if err := json.Unmarshal(b, &list); err != nil {
		return
	}
	p.jar.restore(list, time.Now())
}

func (p *Profile) loadHistory() {
	b, err := os.ReadFile(p.path("history.json"))
	if err != nil {
		return
	}
	var list []Entry
	if err := json.Unmarshal(b, &list); err != nil {
		return
	}
	p.history = list
}

func (p *Profile) loadStorage() {
	b, err := os.ReadFile(p.path("storage.json"))
	if err != nil {
		return
	}
	var m map[string]map[string]string
	if err := json.Unmarshal(b, &m); err != nil {
		return
	}
	if m != nil {
		p.storage = m
	}
}

// Save writes everything that changed. It writes each file through a
// temporary name and a rename, so an interrupted run leaves the old file
// intact rather than half a new one. Files are readable by the owner only.
func (p *Profile) Save() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.writeJSON("cookies.json", p.jar.dump(time.Now())); err != nil {
		return err
	}
	hist := p.history
	if len(hist) > historyLimit {
		hist = hist[len(hist)-historyLimit:]
	}
	if err := p.writeJSON("history.json", hist); err != nil {
		return err
	}
	if err := p.writeJSON("storage.json", p.storage); err != nil {
		return err
	}
	p.dirty = false
	return nil
}

func (p *Profile) writeJSON(file string, v interface{}) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := p.path(file + ".tmp")
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p.path(file))
}

// Visit records a page in the history.
func (p *Profile) Visit(pageURL, title string) {
	if pageURL == "" || strings.HasPrefix(pageURL, "about:") {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if n := len(p.history); n > 0 && p.history[n-1].URL == pageURL {
		p.history[n-1].Time = time.Now()
		p.history[n-1].Title = title
		p.dirty = true
		return
	}
	p.history = append(p.history, Entry{Time: time.Now(), URL: pageURL, Title: title})
	if len(p.history) > historyLimit {
		p.history = p.history[len(p.history)-historyLimit:]
	}
	p.dirty = true
}

// History returns the visited pages, oldest first.
func (p *Profile) History() []Entry {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]Entry, len(p.history))
	copy(out, p.history)
	return out
}

// ClearHistory drops every visited page.
func (p *Profile) ClearHistory() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.history = nil
	p.dirty = true
}

// RemoveVisit drops one entry from the history by its index in History().
// It reports whether the index existed.
func (p *Profile) RemoveVisit(i int) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if i < 0 || i >= len(p.history) {
		return false
	}
	p.history = append(p.history[:i], p.history[i+1:]...)
	p.dirty = true
	return true
}

// OriginOf reduces a URL to scheme://host[:port], the key the storage uses.
func OriginOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// Storage returns the values stored for an origin.
func (p *Profile) Storage(origin string) map[string]string {
	p.mu.Lock()
	defer p.mu.Unlock()
	m := p.storage[origin]
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// SetStorage replaces the values stored for an origin. An empty map removes
// the origin entirely, so a page that cleared its storage stays cleared.
func (p *Profile) SetStorage(origin string, values map[string]string) {
	if origin == "" {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(values) == 0 {
		if _, ok := p.storage[origin]; ok {
			delete(p.storage, origin)
			p.dirty = true
		}
		return
	}
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	p.storage[origin] = values
	p.dirty = true
	_ = keys
}

// Prelude is a script that puts the origin's stored values back before the
// page's own scripts run. Empty when the origin has nothing stored.
func (p *Profile) Prelude(origin string) string {
	if origin == "" {
		p.mu.Lock()
		defer p.mu.Unlock()
		return ""
	}
	p.mu.Lock()
	values := p.storage[origin]
	p.mu.Unlock()
	if len(values) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(`(function(){try{`)
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		b.WriteString("localStorage.setItem(" + jsString(k) + "," + jsString(values[k]) + ");")
	}
	b.WriteString(`}catch(e){}})();`)
	return b.String()
}

// jsString quotes s as a JavaScript string literal.
func jsString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case 0x2028, 0x2029:
			b.WriteString(fmt.Sprintf(`\u%04x`, r))
		default:
			if r < 0x20 {
				b.WriteString(fmt.Sprintf(`\u%04x`, r))
				continue
			}
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// DumpScript reads the page's localStorage back as a JSON object.
const DumpScript = `(function(){var o={};try{for(var i=0;i<localStorage.length;i++){var k=localStorage.key(i);o[k]=localStorage.getItem(k)}}catch(e){}return JSON.stringify(o)})()`
