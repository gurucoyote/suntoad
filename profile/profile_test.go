package profile

import (
	"net/http"
	"net/url"
	"sort"
	"strings"
	"testing"
	"time"
)

func mustURL(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatalf("url %q: %v", s, err)
	}
	return u
}

// TestJarRoundTrip is the acceptance of the cookie half: what one run stores
// is there in the next, with domain, path, secure and expiry respected.
func TestJarRoundTrip(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("SUNTOAD_STATE_HOME", t.TempDir()) // it wins over XDG, and a set value would leak real history in
	p, err := Open("test")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	shop := mustURL(t, "https://shop.example.de/warenkorb")
	p.Jar().SetCookies(shop, []*http.Cookie{
		{Name: "sitzung", Value: "abc123", Path: "/"},
		{Name: "nurpfad", Value: "x", Path: "/konto"},
		{Name: "alt", Value: "weg", Path: "/", MaxAge: -1},
		{Name: "nurhttps", Value: "y", Path: "/", Secure: true},
	})
	p.Visit("https://shop.example.de/warenkorb", "Warenkorb")
	if err := p.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	again, err := Open("test")
	if err != nil {
		t.Fatalf("Open again: %v", err)
	}
	got := again.Jar().Cookies(mustURL(t, "https://shop.example.de/"))
	var names []string
	for _, c := range got {
		names = append(names, c.Name)
	}
	if strings.Join(names, ",") != "nurhttps,sitzung" && strings.Join(names, ",") != "sitzung,nurhttps" {
		t.Errorf("cookies for /: %v, want only sitzung", names)
	}
	inKonto := again.Jar().Cookies(mustURL(t, "https://shop.example.de/konto/uebersicht"))
	var names2 []string
	for _, c := range inKonto {
		names2 = append(names2, c.Name)
	}
	want := []string{"nurpfad", "nurhttps", "sitzung"}
	sort.Strings(want)
	sort.Strings(names2)
	if strings.Join(names2, ",") != strings.Join(want, ",") {
		t.Errorf("cookies under /konto: %v, want %v", names2, want)
	}
	// Secure must not travel over plain http, the others may.
	var plainNames []string
	for _, c := range again.Jar().Cookies(mustURL(t, "http://shop.example.de/")) {
		plainNames = append(plainNames, c.Name)
	}
	if strings.Join(plainNames, ",") != "sitzung" {
		t.Errorf("cookies over http: %v, want only sitzung (nurhttps is Secure)", plainNames)
	}
	if h := again.History(); len(h) != 1 || h[0].URL != "https://shop.example.de/warenkorb" {
		t.Errorf("history after reload: %+v", h)
	}
}

// TestStorageRoundTripAndPrelude checks the localStorage half: stored values
// come back as a script that a page can run, and clearing removes the origin.
func TestStorageRoundTripAndPrelude(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("SUNTOAD_STATE_HOME", t.TempDir()) // it wins over XDG, and a set value would leak real history in
	p, err := Open("storage")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	origin := OriginOf("https://laden.example/x?a=1")
	if origin != "https://laden.example" {
		t.Fatalf("origin: %q", origin)
	}
	p.SetStorage(origin, map[string]string{"korb": `3 "Artikel"`, "zeile": "mit\numbruch"})
	if err := p.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	again, err := Open("storage")
	if err != nil {
		t.Fatalf("Open again: %v", err)
	}
	vals := again.Storage(origin)
	if vals["korb"] != `3 "Artikel"` || vals["zeile"] != "mit\numbruch" {
		t.Errorf("values after reload: %#v", vals)
	}
	pre := again.Prelude(origin)
	if !strings.Contains(pre, `localStorage.setItem("korb","3 \"Artikel\"")`) {
		t.Errorf("prelude does not quote the value: %s", pre)
	}
	if !strings.Contains(pre, `\n`) {
		t.Errorf("prelude does not escape a newline: %s", pre)
	}
	if again.Prelude("https://anders.example") != "" {
		t.Errorf("prelude for an origin without storage is not empty")
	}

	again.SetStorage(origin, nil)
	if len(again.Storage(origin)) != 0 || again.Prelude(origin) != "" {
		t.Errorf("clearing the storage did not remove the origin")
	}
}

// TestExpiredCookiesAreDropped keeps a dead cookie off the disk.
func TestExpiredCookiesAreDropped(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("SUNTOAD_STATE_HOME", t.TempDir()) // it wins over XDG, and a set value would leak real history in
	p, err := Open("alt")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	u := mustURL(t, "https://alt.example/")
	p.Jar().SetCookies(u, []*http.Cookie{{Name: "tot", Value: "x", Path: "/", Expires: time.Now().Add(-time.Hour)}})
	if p.Jar().Len() != 0 {
		t.Errorf("an expired cookie was kept")
	}
	if err := p.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	again, err := Open("alt")
	if err != nil {
		t.Fatalf("Open again: %v", err)
	}
	if again.Jar().Len() != 0 {
		t.Errorf("an expired cookie came back from disk")
	}
}

// TestHistoryIsBoundedAndDeduped keeps the file from growing without end.
func TestHistoryIsBoundedAndDeduped(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("SUNTOAD_STATE_HOME", t.TempDir()) // it wins over XDG, and a set value would leak real history in
	p, err := Open("verlauf")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	p.Visit("https://a.example/", "A")
	p.Visit("https://a.example/", "A neu")
	if h := p.History(); len(h) != 1 || h[0].Title != "A neu" {
		t.Errorf("the same page twice: %+v", h)
	}
	for i := 0; i < historyLimit+20; i++ {
		p.Visit("https://b.example/"+string(rune('a'+i%26)), "B")
	}
	if n := len(p.History()); n > historyLimit {
		t.Errorf("history grew to %d, limit is %d", n, historyLimit)
	}
	if err := p.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
}

// TestRemoveVisit drops one entry and keeps the rest in order.
func TestRemoveVisit(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("SUNTOAD_STATE_HOME", t.TempDir()) // it wins over XDG, and a set value would leak real history in
	p, err := Open("loeschen")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	p.Visit("https://a.example/", "A")
	p.Visit("https://b.example/", "B")
	p.Visit("https://c.example/", "C")
	if !p.RemoveVisit(1) {
		t.Fatalf("RemoveVisit(1) reported nothing to remove")
	}
	h := p.History()
	if len(h) != 2 || h[0].URL != "https://a.example/" || h[1].URL != "https://c.example/" {
		t.Errorf("after removing B: %+v", h)
	}
	if p.RemoveVisit(5) {
		t.Errorf("RemoveVisit accepted an index that does not exist")
	}
	if err := p.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	again, err := Open("loeschen")
	if err != nil {
		t.Fatalf("Open again: %v", err)
	}
	if n := len(again.History()); n != 2 {
		t.Errorf("after reload the deleted entry came back: %d entries", n)
	}
}
