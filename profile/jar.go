package profile

import (
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

// storedCookie is one cookie as it goes to disk.
type storedCookie struct {
	Name     string    `json:"name"`
	Value    string    `json:"value"`
	Domain   string    `json:"domain"`
	Path     string    `json:"path"`
	Secure   bool      `json:"secure,omitempty"`
	HTTPOnly bool      `json:"httpOnly,omitempty"`
	Expires  time.Time `json:"expires,omitempty"`
}

// Jar is an http.CookieJar that keeps cookies in memory and can write them to
// the profile. It matches the browser rules that matter here: host and domain
// cookies, path prefixes, Secure only over https, and an expiry that is
// dropped when it passes.
type Jar struct {
	mu      sync.Mutex
	cookies map[string]storedCookie // key: domain+"\x00"+path+"\x00"+name
}

func newJar() *Jar { return &Jar{cookies: map[string]storedCookie{}} }

func cookieKey(c storedCookie) string {
	return strings.ToLower(c.Domain) + "\x00" + c.Path + "\x00" + c.Name
}

// SetCookies implements http.CookieJar.
func (j *Jar) SetCookies(u *url.URL, cookies []*http.Cookie) {
	j.mu.Lock()
	defer j.mu.Unlock()
	now := time.Now()
	for _, c := range cookies {
		domain := c.Domain
		if domain == "" {
			domain = u.Hostname()
		}
		domain = strings.TrimPrefix(strings.ToLower(domain), ".")
		path := c.Path
		if path == "" {
			path = "/"
		}
		sc := storedCookie{
			Name:     c.Name,
			Value:    c.Value,
			Domain:   domain,
			Path:     path,
			Secure:   c.Secure,
			HTTPOnly: c.HttpOnly,
		}
		switch {
		case c.MaxAge < 0:
			delete(j.cookies, cookieKey(sc))
			continue
		case c.MaxAge > 0:
			sc.Expires = now.Add(time.Duration(c.MaxAge) * time.Second)
		case !c.Expires.IsZero():
			sc.Expires = c.Expires
		}
		if !sc.Expires.IsZero() && sc.Expires.Before(now) {
			delete(j.cookies, cookieKey(sc))
			continue
		}
		j.cookies[cookieKey(sc)] = sc
	}
}

// Cookies implements http.CookieJar.
func (j *Jar) Cookies(u *url.URL) []*http.Cookie {
	j.mu.Lock()
	defer j.mu.Unlock()
	now := time.Now()
	host := strings.ToLower(u.Hostname())
	var out []*http.Cookie
	for k, c := range j.cookies {
		if !c.Expires.IsZero() && c.Expires.Before(now) {
			delete(j.cookies, k)
			continue
		}
		if c.Secure && u.Scheme != "https" {
			continue
		}
		if !domainMatches(host, c.Domain) {
			continue
		}
		if !pathMatches(u.Path, c.Path) {
			continue
		}
		out = append(out, &http.Cookie{
			Name:     c.Name,
			Value:    c.Value,
			Domain:   c.Domain,
			Path:     c.Path,
			Secure:   c.Secure,
			HttpOnly: c.HTTPOnly,
			Expires:  c.Expires,
		})
	}
	// Longest path first, as browsers send them.
	sort.Slice(out, func(a, b int) bool { return len(out[a].Path) > len(out[b].Path) })
	return out
}

// domainMatches is a host-only or domain-suffix match.
func domainMatches(host, domain string) bool {
	if host == domain {
		return true
	}
	return strings.HasSuffix(host, "."+domain)
}

// pathMatches is the browser's path-prefix rule.
func pathMatches(reqPath, cookiePath string) bool {
	if cookiePath == "" || cookiePath == "/" {
		return true
	}
	if reqPath == cookiePath {
		return true
	}
	if strings.HasPrefix(reqPath, cookiePath) {
		rest := reqPath[len(cookiePath):]
		return strings.HasPrefix(rest, "/") || strings.HasSuffix(cookiePath, "/")
	}
	return false
}

// dump returns the cookies for disk, expired ones dropped.
func (j *Jar) dump(now time.Time) []storedCookie {
	j.mu.Lock()
	defer j.mu.Unlock()
	out := make([]storedCookie, 0, len(j.cookies))
	for k, c := range j.cookies {
		if !c.Expires.IsZero() && c.Expires.Before(now) {
			delete(j.cookies, k)
			continue
		}
		out = append(out, c)
	}
	sort.Slice(out, func(a, b int) bool {
		if out[a].Domain != out[b].Domain {
			return out[a].Domain < out[b].Domain
		}
		if out[a].Path != out[b].Path {
			return out[a].Path < out[b].Path
		}
		return out[a].Name < out[b].Name
	})
	return out
}

// restore loads cookies from disk, dropping the expired ones.
func (j *Jar) restore(list []storedCookie, now time.Time) {
	j.mu.Lock()
	defer j.mu.Unlock()
	for _, c := range list {
		if c.Name == "" || c.Domain == "" {
			continue
		}
		if !c.Expires.IsZero() && c.Expires.Before(now) {
			continue
		}
		if c.Path == "" {
			c.Path = "/"
		}
		j.cookies[cookieKey(c)] = c
	}
}

// Len is how many cookies the jar holds.
func (j *Jar) Len() int {
	j.mu.Lock()
	defer j.mu.Unlock()
	return len(j.cookies)
}
