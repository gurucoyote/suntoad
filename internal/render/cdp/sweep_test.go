package cdp

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// startSleeper starts a process that lives long enough to be swept.
func startSleeper(t *testing.T) *os.Process {
	t.Helper()
	cmd := exec.Command("sleep", "30")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	})
	return cmd.Process
}

// TestSweepKillsARecordedOrphan: a browser we recorded whose parent is gone is
// ended, and its record removed. Pdeathsig alone did not do it (four processes
// left behind on 2026-11-27).
func TestSweepKillsARecordedOrphan(t *testing.T) {
	t.Setenv("SUNTOAD_CDP_STATE", t.TempDir())
	proc := startSleeper(t)
	if err := writeRecord(proc.Pid, "http://127.0.0.1:1234"); err != nil {
		t.Fatal(err)
	}
	old := ppidOf
	ppidOf = func(int) int { return 1 }
	defer func() { ppidOf = old }()

	ended := Sweep()
	if len(ended) != 1 || ended[0] != proc.Pid {
		t.Fatalf("Sweep ended %v, want [%d]", ended, proc.Pid)
	}
	// A killed child stays a zombie until it is reaped: kill(pid, 0) still says
	// "there", so the proof is the wait.
	state, err := proc.Wait()
	if err != nil {
		t.Fatalf("the orphan was not reaped: %v", err)
	}
	if state.Success() {
		t.Fatal("the orphan ended without a signal")
	}
	if _, err := os.Stat(fmt.Sprintf("/proc/%d", proc.Pid)); err == nil {
		t.Fatal("the orphan is still there")
	}
	if _, err := os.Stat(recordPath(proc.Pid)); !os.IsNotExist(err) {
		t.Fatal("the record was not removed")
	}
}

// TestSweepKeepsALivingChild: a browser whose parent is still there belongs to a
// running st and must not be touched.
func TestSweepKeepsALivingChild(t *testing.T) {
	t.Setenv("SUNTOAD_CDP_STATE", t.TempDir())
	proc := startSleeper(t)
	if err := writeRecord(proc.Pid, "http://127.0.0.1:1235"); err != nil {
		t.Fatal(err)
	}
	old := ppidOf
	ppidOf = func(int) int { return os.Getpid() }
	defer func() { ppidOf = old }()

	if ended := Sweep(); len(ended) != 0 {
		t.Fatalf("Sweep ended %v", ended)
	}
	if !alive(proc.Pid) {
		t.Fatal("a living browser was killed")
	}
	if _, err := os.Stat(recordPath(proc.Pid)); err != nil {
		t.Fatal("the record of a living browser was removed")
	}
}

// TestSweepForgetsDeadPids: a record whose process is gone is just a file.
func TestSweepForgetsDeadPids(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SUNTOAD_CDP_STATE", dir)
	if err := writeRecord(999999, "http://127.0.0.1:1236"); err != nil {
		t.Fatal(err)
	}
	if ended := Sweep(); len(ended) != 0 {
		t.Fatalf("Sweep ended %v", ended)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("the record survived: %v", entries)
	}
}

// TestStopDropsTheRecord: an orderly stop leaves nothing to sweep.
func TestStopDropsTheRecord(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SUNTOAD_CDP_STATE", dir)
	bin := fakeObscuraBinary(t)
	t.Setenv("OBSCURA_PATH", bin)
	ctx, cancel := contextWithTimeout(t, 30*time.Second)
	defer cancel()
	svc, err := Launch(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(recordPath(svc.cmd.Process.Pid)); err != nil {
		t.Fatalf("no record while running: %v", err)
	}
	svc.Stop()
	entries, err := os.ReadDir(filepath.Clean(dir))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("a record was left behind: %v", entries)
	}
}
