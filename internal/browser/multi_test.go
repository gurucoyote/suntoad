package browser

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gurucoyote/suntoad/fetch"
)

// The two rare form cases, end to end: a select that takes several choices and an
// input of type file. Both are read from a real page in the engine and sent to a
// real server, because the whole point is what the server receives (suntoad-p39).

const multiPage = `<!DOCTYPE html>
<html lang="de"><head><meta charset="utf-8"><title>Anmeldung</title></head>
<body>
<h1>Anmeldung</h1>
<form method="post" action="/upload" enctype="multipart/form-data">
  <label for="fach">Fächer</label>
  <select id="fach" name="fach" multiple>
    <option value="m" selected>Mathe</option>
    <option value="d">Deutsch</option>
    <option value="p">Physik</option>
  </select>
  <label for="datei">Anhang</label>
  <input type="file" id="datei" name="datei">
  <input type="text" name="notiz" value="">
  <button type="submit" name="go" value="1">Senden</button>
</form>
</body></html>`

func TestMultiSelectAndFileGoOutTogether(t *testing.T) {
	var gotFach []string
	var gotFile, gotNote, gotType string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			ct := r.Header.Get("Content-Type")
			gotType = ct
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Errorf("no multipart body: %v", err)
				return
			}
			gotFach = r.MultipartForm.Value["fach"]
			gotNote = r.FormValue("notiz")
			f, hdr, err := r.FormFile("datei")
			if err != nil {
				t.Errorf("no file: %v", err)
				return
			}
			defer f.Close()
			b, _ := io.ReadAll(f)
			gotFile = hdr.Filename + ":" + string(b)
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, multiPage)
	}))
	defer srv.Close()

	ctx := context.Background()
	sess := fetch.New()
	page, err := Load(ctx, sess, srv.URL+"/", 80)
	if err != nil {
		t.Fatal(err)
	}

	var multi, file, submit *Field
	for i := range page.Fields {
		f := &page.Fields[i]
		switch f.Type {
		case "multiselect":
			multi = f
		case "file":
			file = f
		case "submit":
			submit = f
		}
	}
	if multi == nil || file == nil || submit == nil {
		t.Fatalf("fields: multi %v, file %v, submit %v", multi != nil, file != nil, submit != nil)
	}
	if !multi.Multi {
		t.Fatalf("the select is not marked as a multi select")
	}
	if len(multi.Options) != 3 {
		t.Fatalf("options = %v", multi.Options)
	}
	if len(multi.Chosen) != 1 || multi.Chosen[0] != 0 {
		t.Fatalf("the page's own selection was lost: %v", multi.Chosen)
	}
	if !strings.Contains(page.Lines[multi.Line].Text, "Mathe") {
		t.Fatalf("the line does not show the choice: %q", page.Lines[multi.Line].Text)
	}

	// Two of three, in the order the reader picked them.
	page.SetChoices(multi, []int{0, 2})
	if got := page.Lines[multi.Line].Text; !strings.Contains(got, "Mathe") || !strings.Contains(got, "Physik") {
		t.Fatalf("the line does not show both: %q", got)
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "anhang.txt")
	if err := os.WriteFile(path, []byte("Inhalt"), 0o600); err != nil {
		t.Fatal(err)
	}
	page.SetFile(file, path)
	if !strings.Contains(page.Lines[file.Line].Text, "anhang.txt") {
		t.Fatalf("the file line does not name the file: %q", page.Lines[file.Line].Text)
	}

	if _, err := page.Submit(ctx, sess, submit); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(gotType, "multipart/form-data") {
		t.Fatalf("the form went as %q", gotType)
	}
	if strings.Join(gotFach, ",") != "m,p" {
		t.Fatalf("the select sent %v, want m,p", gotFach)
	}
	if gotFile != "anhang.txt:Inhalt" {
		t.Fatalf("the file arrived as %q", gotFile)
	}
	if gotNote != "" {
		t.Fatalf("the text field sent %q", gotNote)
	}
}
