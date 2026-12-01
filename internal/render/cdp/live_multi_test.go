package cdp

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestLiveMultiSelectAndFileInput is the proof probe for suntoad-p39 in the CDP
// way: a multi select takes several options, a file input takes a path from this
// machine, and the lines say both.
//
// It needs a real browser: set SUNTOAD_LIVE_URL to testdata/multi.html (a file://
// address works) and optionally SUNTOAD_CDP_URL.
func TestLiveMultiSelectAndFileInput(t *testing.T) {
	target := os.Getenv("SUNTOAD_LIVE_URL")
	if target == "" {
		t.Skip("SUNTOAD_LIVE_URL not set")
	}
	ep := os.Getenv("SUNTOAD_CDP_URL")
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	if ep == "" {
		svc, err := Launch(ctx)
		if err != nil {
			t.Fatal(err)
		}
		ep = svc.Endpoint
		defer svc.Stop()
	}
	page, err := Open(ctx, ep, target, 80)
	if err != nil {
		t.Fatal(err)
	}
	defer page.Close()

	var multi, file *Line
	for _, l := range page.Lines() {
		line := l
		if l.Field == nil {
			continue
		}
		switch l.Field.Kind {
		case FieldMulti:
			multi = &line
		case FieldFile:
			file = &line
		}
	}
	if multi == nil || file == nil {
		t.Fatalf("fields: multi %v, file %v", multi != nil, file != nil)
	}
	if len(multi.Field.Options) != 3 {
		t.Fatalf("options = %v", multi.Field.Options)
	}

	if err := page.SetChoices(ctx, multi.Ref, []string{"Mathe", "Physik"}); err != nil {
		t.Fatal(err)
	}
	var chosen *Line
	for _, l := range page.Lines() {
		if l.Field != nil && l.Field.Kind == FieldMulti {
			line := l
			chosen = &line
		}
	}
	if chosen == nil {
		t.Fatal("the multi select left the page")
	}
	if !strings.Contains(chosen.Field.Value, "Mathe") || !strings.Contains(chosen.Field.Value, "Physik") {
		t.Fatalf("the choice did not take: %q", chosen.Field.Value)
	}
	if strings.Contains(chosen.Field.Value, "Deutsch") {
		t.Fatalf("an option nobody picked is chosen: %q", chosen.Field.Value)
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "anhang.txt")
	if err := os.WriteFile(path, []byte("Inhalt"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := page.SetFiles(ctx, file.Ref, []string{path}); err != nil {
		t.Fatal(err)
	}
	var withFile *Line
	for _, l := range page.Lines() {
		if l.Field != nil && l.Field.Kind == FieldFile {
			line := l
			withFile = &line
		}
	}
	if withFile == nil {
		t.Fatal("the file input left the page")
	}
	if !strings.Contains(withFile.Field.Value, "anhang.txt") {
		t.Fatalf("the file did not take: %q", withFile.Field.Value)
	}
}
