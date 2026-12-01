package fetch

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// The acceptance of suntoad-ihr.2, kept on a local test server so no network
// and no live page is needed.

func TestRedirectIsFollowedAndURLIsFinal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/start":
			http.Redirect(w, r, "/ziel", http.StatusFound)
		case "/ziel":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write([]byte(`<html><head><title>Ziel</title></head><body><h1>Angekommen</h1></body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	doc, err := New().Get(context.Background(), srv.URL+"/start")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if want := srv.URL + "/ziel"; doc.URL != want {
		t.Errorf("URL after redirect: got %q, want %q", doc.URL, want)
	}
	if doc.Title != "Ziel" {
		t.Errorf("Title: got %q, want %q", doc.Title, "Ziel")
	}
	if !strings.Contains(doc.HTML, "Angekommen") {
		t.Error("body of the redirected page is missing")
	}
}

func TestCookieSurvivesTwoRequests(t *testing.T) {
	var sent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/setzen":
			http.SetCookie(w, &http.Cookie{Name: "sitzung", Value: "abc123", Path: "/"})
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte("<html><title>gesetzt</title></html>"))
		case "/pruefen":
			if c, err := r.Cookie("sitzung"); err == nil {
				sent = c.Value
			}
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte("<html><title>geprueft</title></html>"))
		}
	}))
	defer srv.Close()

	s := New()
	if _, err := s.Get(context.Background(), srv.URL+"/setzen"); err != nil {
		t.Fatalf("first Get: %v", err)
	}
	if _, err := s.Get(context.Background(), srv.URL+"/pruefen"); err != nil {
		t.Fatalf("second Get: %v", err)
	}
	if sent != "abc123" {
		t.Errorf("cookie on the second request: got %q, want %q", sent, "abc123")
	}
}

func TestAnotherSessionHasNoCookie(t *testing.T) {
	// A second session must not see the first one's cookie: if it did, the
	// test above would pass because of a package-level jar.
	var sent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/setzen":
			http.SetCookie(w, &http.Cookie{Name: "sitzung", Value: "abc123", Path: "/"})
		case "/pruefen":
			if c, err := r.Cookie("sitzung"); err == nil {
				sent = c.Value
			}
		}
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte("<html><title>t</title></html>"))
	}))
	defer srv.Close()

	if _, err := New().Get(context.Background(), srv.URL+"/setzen"); err != nil {
		t.Fatalf("first session: %v", err)
	}
	if _, err := New().Get(context.Background(), srv.URL+"/pruefen"); err != nil {
		t.Fatalf("second session: %v", err)
	}
	if sent != "" {
		t.Errorf("second session sent cookie %q; sessions share a jar", sent)
	}
}

func TestFormPostSendsValuesAndItsCookieStays(t *testing.T) {
	var method, query, cookie string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		switch r.URL.Path {
		case "/suche":
			method = r.Method
			_ = r.ParseForm()
			query = r.PostForm.Get("q")
			http.SetCookie(w, &http.Cookie{Name: "suchsitzung", Value: "s1", Path: "/"})
			http.Redirect(w, r, "/ergebnis", http.StatusSeeOther) // 303: POST wird GET
		case "/ergebnis":
			if c, err := r.Cookie("suchsitzung"); err == nil {
				cookie = c.Value
			}
			w.Write([]byte(`<html><head><title>Ergebnis</title></head><body><p>Treffer fuer hallo</p></body></html>`))
		}
	}))
	defer srv.Close()

	doc, err := New().Post(context.Background(), srv.URL+"/suche", url.Values{"q": {"hallo"}})
	if err != nil {
		t.Fatalf("Post: %v", err)
	}
	if method != http.MethodPost {
		t.Errorf("method: got %q, want POST", method)
	}
	if query != "hallo" {
		t.Errorf("q: got %q, want %q", query, "hallo")
	}
	if cookie != "s1" {
		t.Errorf("cookie after the POST redirect: got %q, want %q", cookie, "s1")
	}
	if want := srv.URL + "/ergebnis"; doc.URL != want {
		t.Errorf("URL after 303: got %q, want %q", doc.URL, want)
	}
	if doc.Title != "Ergebnis" || !strings.Contains(doc.HTML, "Treffer fuer hallo") {
		t.Errorf("answer not parsed: title=%q html=%q", doc.Title, doc.HTML)
	}
}

func TestErrorStatusIsStillADocument(t *testing.T) {
	// A browser shows the 404 page; refusing to parse it would leave the
	// visitor staring at nothing.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(`<html><head><title>Nicht gefunden</title></head><body>weg</body></html>`))
	}))
	defer srv.Close()

	doc, err := New().Get(context.Background(), srv.URL+"/fehlt")
	if err != nil {
		t.Fatalf("Get on 404 returned an error: %v", err)
	}
	if doc.Title != "Nicht gefunden" {
		t.Errorf("Title: got %q, want %q", doc.Title, "Nicht gefunden")
	}
}

// TestPostMultipartCarriesAFile: a form with a file input goes as multipart, the
// file arrives with its own name and bytes, and the other fields arrive as
// ordinary parts (suntoad-p39).
func TestPostMultipartCarriesAFile(t *testing.T) {
	var gotField, gotName, gotText string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("no multipart body: %v", err)
			return
		}
		gotText = r.FormValue("notiz")
		f, hdr, err := r.FormFile("datei")
		if err != nil {
			t.Errorf("no file: %v", err)
			return
		}
		defer f.Close()
		gotName = hdr.Filename
		b, _ := io.ReadAll(f)
		gotField = string(b)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, "<html><head><title>angenommen</title></head><body><p>danke</p></body></html>")
	}))
	defer srv.Close()

	s := New()
	doc, err := s.PostMultipart(context.Background(), srv.URL+"/upload",
		url.Values{"notiz": {"hallo"}},
		[]File{{Field: "datei", Name: "bericht.txt", Data: []byte("Inhalt der Datei")}})
	if err != nil {
		t.Fatal(err)
	}
	if gotText != "hallo" {
		t.Fatalf("the text field arrived as %q", gotText)
	}
	if gotName != "bericht.txt" || gotField != "Inhalt der Datei" {
		t.Fatalf("the file arrived as %q / %q", gotName, gotField)
	}
	if doc.Title != "angenommen" {
		t.Fatalf("the answer was not read: %q", doc.Title)
	}
}
