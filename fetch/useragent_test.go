package fetch

// joshua-ihr.15: the User-Agent is the caller's to set. Sites refuse a browser
// they do not recognise, and a session that can only send one fixed string is
// useless on those. The flag -ua in cmd/joshua sits on top of these two methods.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestSetUserAgentReachesTheRequest is the acceptance: the header the server
// reads is the one that was set.
func TestSetUserAgentReachesTheRequest(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("User-Agent")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(`<html><head><title>UA</title></head><body><p>da</p></body></html>`))
	}))
	defer srv.Close()

	s := New()
	s.SetUserAgent("Probe-Agent/1.0")
	if _, err := s.Get(context.Background(), srv.URL); err != nil {
		t.Fatalf("get: %v", err)
	}
	if got != "Probe-Agent/1.0" {
		t.Errorf("server saw User-Agent %q, want the one that was set", got)
	}
	if s.UserAgent() != "Probe-Agent/1.0" {
		t.Errorf("session reports %q", s.UserAgent())
	}
}

// TestDefaultUserAgentStaysWhenNoOneSets: without a call, the engine's own agent
// is what goes out, and it is not empty. This is the negative control for the
// test above.
func TestDefaultUserAgentStaysWhenNoOneSets(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("User-Agent")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(`<html><head><title>UA</title></head><body><p>da</p></body></html>`))
	}))
	defer srv.Close()

	s := New()
	if s.UserAgent() == "" {
		t.Fatal("a fresh session has no User-Agent")
	}
	if _, err := s.Get(context.Background(), srv.URL); err != nil {
		t.Fatalf("get: %v", err)
	}
	if got == "" || got == "Probe-Agent/1.0" {
		t.Errorf("server saw %q, want the engine's default", got)
	}
}

// TestEmptyUserAgentChangesNothing: a host that passes an empty flag value - the
// common case, flag.String's zero value - must not wipe the default.
func TestEmptyUserAgentChangesNothing(t *testing.T) {
	s := New()
	before := s.UserAgent()
	s.SetUserAgent("")
	if s.UserAgent() != before {
		t.Errorf("empty value replaced %q with %q", before, s.UserAgent())
	}
}
