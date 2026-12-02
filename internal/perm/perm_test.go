package perm

import (
	"path/filepath"
	"testing"
)

// TestGrantsOutliveTheRun: "immer" goes to disk, "Sitzung" does not.
func TestGrantsOutliveTheRun(t *testing.T) {
	path := filepath.Join(t.TempDir(), "permissions.json")
	s := &Store{Path: path}
	key := Key("hermes", "write_file", "/tmp/a.txt")

	if s.Allowed(key) {
		t.Fatal("nothing granted yet, but it was allowed")
	}
	s.Grant(key, Session)
	if !s.Allowed(key) {
		t.Fatal("a session grant was not remembered")
	}

	s2 := &Store{Path: path}
	if s2.Allowed(key) {
		t.Fatal("a session grant survived the run")
	}
	s2.Grant(key, Always)
	s3 := &Store{Path: path}
	if !s3.Allowed(key) {
		t.Fatal("an always grant did not survive the run")
	}
	if len(s3.Keys()) != 1 {
		t.Fatalf("keys = %v", s3.Keys())
	}
}

// TestAnotherTargetIsNotCovered: a grant names one file, not all of them.
func TestAnotherTargetIsNotCovered(t *testing.T) {
	s := &Store{Path: filepath.Join(t.TempDir(), "p.json")}
	s.Grant(Key("hermes", "write_file", "/tmp/a.txt"), Always)
	if s.Allowed(Key("hermes", "write_file", "/tmp/b.txt")) {
		t.Fatal("a grant for one file covered another")
	}
}
