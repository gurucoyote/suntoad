//go:build linux

package main

// The negative case needs a shell that really rejects "set -m", and the shell
// program can only be replaced where a terminal is built (pty_linux.go).

import (
	"os"
	"testing"
)

// TestShellWithoutJobControlIsRecognised: the real negative case. akmesh's shell
// (an in-process interpreter on mvdan.cc/sh) rejects "set -m"; st must notice
// that and must not assume job control.
func TestShellWithoutJobControlIsRecognised(t *testing.T) {
	const akmesh = "/root/akmesh/akmesh-shell"
	if _, err := os.Stat(akmesh); err != nil {
		t.Skip("akmesh-shell not here")
	}
	old := shellExe
	shellExe = akmesh
	t.Cleanup(func() { shellExe = old })
	s, err := startShell(t.TempDir(), 24, 80)
	if err != nil {
		t.Fatalf("startShell with akmesh's sh: %v", err)
	}
	defer s.Close()
	if s.JobControl() {
		t.Fatal("akmesh's sh reported job control, it has none")
	}
}
