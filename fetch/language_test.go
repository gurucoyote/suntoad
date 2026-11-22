package fetch

// The answer's Content-Language never reaches the Document (the engine passes
// only Cross-Origin-Isolation through), so the session's transport records it.
// Without it a PDF from a page that names no language would have none, and a
// screen reader would have to guess its voice.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAnswerLanguageIsRecordedAndForgotten(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			w.Header().Set("Content-Language", "fr-FR")
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte("<!doctype html><html><body><p>bonjour</p></body></html>"))
	}))
	defer srv.Close()

	s := New()
	if _, err := s.Get(context.Background(), srv.URL+"/"); err != nil {
		t.Fatalf("get: %v", err)
	}
	if got := s.AnswerLanguage(); got != "fr-FR" {
		t.Errorf("AnswerLanguage = %q, want fr-FR", got)
	}
	// The next answer names no language: the session must not carry the old one
	// over, or a German page would be reported as French.
	if _, err := s.Get(context.Background(), srv.URL+"/zwei"); err != nil {
		t.Fatalf("get two: %v", err)
	}
	if got := s.AnswerLanguage(); got != "" {
		t.Errorf("AnswerLanguage = %q after an answer without the header, want empty", got)
	}
}

func TestSessionLanguageIsSentAndKept(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("Accept-Language")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte("<!doctype html><html><body><p>hallo</p></body></html>"))
	}))
	defer srv.Close()

	s := New()
	s.SetLanguage("de-DE")
	if _, err := s.Get(context.Background(), srv.URL+"/"); err != nil {
		t.Fatalf("get: %v", err)
	}
	if got != "de-DE" {
		t.Errorf("Accept-Language = %q, want de-DE", got)
	}
	if s.Language() != "de-DE" {
		t.Errorf("Language() = %q, want de-DE", s.Language())
	}
	// Clearing it stops the header, without touching the rest of the session.
	s.SetLanguage("")
	if _, err := s.Get(context.Background(), srv.URL+"/"); err != nil {
		t.Fatalf("get two: %v", err)
	}
	if got != "" {
		t.Errorf("Accept-Language = %q after clearing, want none", got)
	}
}
