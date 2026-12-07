package browser

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gurucoyote/suntoad/fetch"
)

// TestFormFieldsAreFoundAndPlaced is the acceptance of suntoad-ihr.4 for the
// display half: every control of testdata/form.html is a field, and it shows
// on its own line right below its label.
func TestFormFieldsAreFoundAndPlaced(t *testing.T) {
	p := load(t, "../../testdata/form.html", 60)

	want := map[string]string{
		"q":        "Terminalemulator",
		"benutzer": "martin",
		"merken":   "on",
		"sprache":  "Deutsch",
	}
	got := map[string]string{}
	for i := range p.Fields {
		got[p.Fields[i].Name] = p.Fields[i].Value
	}
	for name, value := range want {
		if got[name] != value {
			t.Errorf("field %s: got %q, want %q", name, got[name], value)
		}
	}
	if _, ok := got["token"]; ok {
		t.Error("the hidden input is a field; it must not be reachable")
	}
	// A password shows its emptiness as stars-worth of nothing, a textarea its
	// text on one line: the display collapses what the value holds.
	for i := range p.Fields {
		switch p.Fields[i].Name {
		case "passwort":
			if line := p.Lines[p.Fields[i].Line].Text; line != "[Passwort: (leer)]" {
				t.Errorf("password line: %q", line)
			}
		case "notiz":
			if line := p.Lines[p.Fields[i].Line].Text; line != "[Notiz: Zeile eins Zeile zwei]" {
				t.Errorf("textarea line: %q", line)
			}
		}
	}

	// Each field sits on a line, and that line names its label.
	for i := range p.Fields {
		f := &p.Fields[i]
		if f.Line < 0 || f.Line >= len(p.Lines) {
			t.Errorf("field %s has no line (%d)", f.Name, f.Line)
			continue
		}
		if line := p.Lines[f.Line]; !strings.Contains(line.Text, f.Label) {
			t.Errorf("field %s sits on line %q, which does not name its label %q", f.Name, line.Text, f.Label)
		}
	}
	// The labels stay where they were, and the field follows its label.
	text := ""
	for _, l := range p.Lines {
		text += l.Text + "\n"
	}
	if !strings.Contains(text, "Suchbegriff\n[Suchbegriff: Terminalemulator]") {
		t.Errorf("the search field does not follow its label:\n%s", text)
	}
}

// TestSearchFormSubmitsWithGET is the promise: type a term, press submit, get
// the result page.
func TestSearchFormSubmitsWithGET(t *testing.T) {
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		switch r.URL.Path {
		case "/suche":
			w.Write([]byte(`<!doctype html><html><head><title>Suche</title></head><body>
<h1>Suche</h1>
<form action="/ergebnis" method="get">
  <label for="q">Suchbegriff</label>
  <input id="q" name="q" type="text" value="alt">
  <input type="hidden" name="start" value="0">
  <button type="submit">Suchen</button>
</form></body></html>`))
		case "/ergebnis":
			gotQuery = r.URL.RawQuery
			w.Write([]byte(`<!doctype html><html><head><title>Ergebnis</title></head><body>
<h1>Treffer</h1><p>Gefunden: ` + r.URL.Query().Get("q") + `</p></body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	s := fetch.New()
	p, err := Load(ctx, s, srv.URL+"/suche", 60)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	var q, button *Field
	for i := range p.Fields {
		switch p.Fields[i].Name {
		case "q":
			q = &p.Fields[i]
		case "":
			button = &p.Fields[i]
		}
	}
	if q == nil {
		t.Fatal("no field q")
	}
	p.SetField(q, "terminalemulator")

	// Submit through the button, as a visitor would.
	if button == nil {
		for i := range p.Fields {
			if p.Fields[i].Type == "submit" {
				button = &p.Fields[i]
			}
		}
	}
	if button == nil {
		t.Fatal("no submit button")
	}
	res, err := p.Submit(ctx, s, button)
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if !strings.Contains(gotQuery, "q=terminalemulator") {
		t.Errorf("query sent: %q, want q=terminalemulator", gotQuery)
	}
	if !strings.Contains(gotQuery, "start=0") {
		t.Errorf("hidden input not sent: %q", gotQuery)
	}
	if res.Title != "Ergebnis" {
		t.Errorf("answer title: got %q, want Ergebnis", res.Title)
	}
	if !strings.Contains(pageText(res), "Gefunden: terminalemulator") {
		t.Errorf("answer text:\n%s", pageText(res))
	}
}

// TestLoginFormSubmitsWithPOST covers the other method, and that an unchecked
// box is not sent.
func TestLoginFormSubmitsWithPOST(t *testing.T) {
	var gotValues map[string][]string
	var gotMethod string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		switch r.URL.Path {
		case "/anmelden":
			w.Write([]byte(`<!doctype html><html><head><title>Anmelden</title></head><body>
<form action="/pruefen" method="post">
  <label for="benutzer">Benutzer</label>
  <input id="benutzer" name="benutzer" type="text" value="">
  <label for="merken">Angemeldet bleiben</label>
  <input id="merken" name="merken" type="checkbox">
  <button type="submit">Anmelden</button>
</form></body></html>`))
		case "/pruefen":
			gotMethod = r.Method
			_ = r.ParseForm()
			gotValues = r.PostForm
			w.Write([]byte(`<!doctype html><html><head><title>Angemeldet</title></head><body>ok</body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	s := fetch.New()
	p, err := Load(ctx, s, srv.URL+"/anmelden", 60)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	for i := range p.Fields {
		if p.Fields[i].Name == "benutzer" {
			p.SetField(&p.Fields[i], "martin")
		}
	}
	var button *Field
	for i := range p.Fields {
		if p.Fields[i].Type == "submit" {
			button = &p.Fields[i]
		}
	}
	if button == nil {
		t.Fatal("no submit button")
	}
	if _, err := p.Submit(ctx, s, button); err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if gotMethod != "POST" {
		t.Errorf("method: got %q, want POST", gotMethod)
	}
	if got := gotValues["benutzer"]; len(got) != 1 || got[0] != "martin" {
		t.Errorf("benutzer sent: %v", got)
	}
	if _, ok := gotValues["merken"]; ok {
		t.Errorf("an unchecked box was sent: %v", gotValues["merken"])
	}
}

func pageText(p *Page) string {
	var b strings.Builder
	for _, l := range p.Lines {
		b.WriteString(l.Text + "\n")
	}
	return b.String()
}

// TestOnlyFieldLinesCarryAField guards a bug the status line showed: Line's
// zero value is Field 0, so every ordinary line claimed to be the first
// field and the status bar named a field while the cursor sat on a link.
func TestOnlyFieldLinesCarryAField(t *testing.T) {
	p := load(t, "../../testdata/form.html", 60)
	n := 0
	for i := range p.Lines {
		if p.FieldAt(i) != nil {
			n++
			if p.Lines[i].Field < 0 || p.Lines[i].Field >= len(p.Fields) {
				t.Errorf("line %d claims field %d, which does not exist", i, p.Lines[i].Field)
			}
		}
	}
	if n != len(p.Fields) {
		t.Errorf("%d lines carry a field, want %d (one per field)", n, len(p.Fields))
	}
	for _, l := range p.Lines {
		if l.Text == "" {
			continue
		}
		_ = l
	}
}
