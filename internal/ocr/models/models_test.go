package models

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestFetchWritesCheckedFiles: what arrives is checked before it is written, so
// the folder holds only files that are what their names promise.
func TestFetchWritesCheckedFiles(t *testing.T) {
	good := []byte("model bytes")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(good)
	}))
	defer srv.Close()

	dir := t.TempDir()
	files := []File{{Name: "det_small.onnx", URL: srv.URL, SHA: sha(good), Size: int64(len(good))}}
	if err := fetch(context.Background(), dir, files, nil); err != nil {
		t.Fatalf("fetch: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "det_small.onnx"))
	if err != nil {
		t.Fatalf("the file was not written: %v", err)
	}
	if string(got) != string(good) {
		t.Errorf("written bytes differ from the download")
	}
	// A second run reads and finds the file in order: no download, no write.
	if err := fetch(context.Background(), dir, files, nil); err != nil {
		t.Fatalf("second fetch: %v", err)
	}
}

// TestWrongChecksumIsRefused is the point of the whole check: a damaged or
// swapped download must stop with the two hashes named, and must not leave a
// file behind that later looks like a model.
func TestWrongChecksumIsRefused(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("not the model"))
	}))
	defer srv.Close()

	dir := t.TempDir()
	files := []File{{Name: "rec_small.onnx", URL: srv.URL, SHA: sha([]byte("something else"))}}
	err := fetch(context.Background(), dir, files, nil)
	if err == nil {
		t.Fatalf("a download with the wrong hash was accepted")
	}
	if !strings.Contains(err.Error(), "expected") {
		t.Errorf("the error does not name the expected hash: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "rec_small.onnx")); !os.IsNotExist(statErr) {
		t.Errorf("a file with a bad checksum was written anyway")
	}
}

// TestDictFromConfig: the dictionary is a section of the configuration, one
// character per entry. The entries that decide the rule are the ones with a
// quote, with a doubled quote, and with an escaped full width space.
func TestDictFromConfig(t *testing.T) {
	config := "PostProcess:\n  character_dict:\n  - '!'\n  - ''''\n  - '\\u3000'\n  - $\n  name: x\n"
	got, err := dictFromConfig([]byte(config))
	if err != nil {
		t.Fatalf("dict: %v", err)
	}
	want := "!\n''\n\u3000\n$\n"
	if string(got) != want {
		t.Errorf("dictionary = %q, want %q", string(got), want)
	}
}

// TestCheckNamesPathAndCommand: a missing model has to say where it looked and
// how to get it. The bare "no such file" of the operating system names neither.
func TestCheckNamesPathAndCommand(t *testing.T) {
	dir := t.TempDir()
	err := Check(dir)
	if err == nil {
		t.Fatalf("an empty folder passed the check")
	}
	msg := err.Error()
	if !strings.Contains(msg, dir) || !strings.Contains(msg, "--fetch-ocr-models") {
		t.Errorf("message names neither the folder nor the command: %s", msg)
	}
}

func sha(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
