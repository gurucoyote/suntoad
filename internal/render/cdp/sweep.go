package cdp

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// A browser we started must not outlive us. Stop does that on the way out, and
// Pdeathsig covers a crash - but Pdeathsig is tied to the thread that started
// the child, and a Go runtime moves goroutines between threads, so it cannot be
// relied on (measured 2026-11-27: four obscura processes left behind after tmux
// killed their st). So every started browser also leaves a record, and the next
// start sweeps what is orphaned.

// stateDir is where the records live.
func stateDir() string {
	if dir := os.Getenv("SUNTOAD_CDP_STATE"); dir != "" {
		return dir
	}
	if dir, err := os.UserCacheDir(); err == nil {
		return filepath.Join(dir, "suntoad-cdp")
	}
	return filepath.Join(os.TempDir(), "suntoad-cdp")
}

// recordPath is the record of one started browser.
func recordPath(pid int) string {
	return filepath.Join(stateDir(), fmt.Sprintf("%d.pid", pid))
}

// writeRecord notes a browser we started, so a later run can find it.
func writeRecord(pid int, endpoint string) error {
	if err := os.MkdirAll(stateDir(), 0o700); err != nil {
		return err
	}
	return os.WriteFile(recordPath(pid), []byte(fmt.Sprintf("%d\n%s\n", pid, endpoint)), 0o600)
}

// dropRecord forgets a browser that ended in an orderly way.
func dropRecord(pid int) { _ = os.Remove(recordPath(pid)) }

// ppidOf is a seam for the test: reading a parent from /proc.
var ppidOf = readPPID

// readPPID gives the parent of a process, 0 when it cannot be read.
func readPPID(pid int) int {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return 0
	}
	// The second field is the name in parentheses and may contain spaces: the
	// fields after the last ')' are the ones to count from.
	s := string(data)
	i := strings.LastIndex(s, ")")
	if i < 0 {
		return 0
	}
	fields := strings.Fields(s[i+1:])
	if len(fields) < 2 {
		return 0
	}
	ppid, err := strconv.Atoi(fields[1])
	if err != nil {
		return 0
	}
	return ppid
}

// alive says whether a process exists.
func alive(pid int) bool {
	return syscall.Kill(pid, 0) == nil
}

// Sweep kills browsers we started whose parent is gone, and forgets every
// record that no longer belongs to a running process. It returns the pids it
// ended, so a caller can say what it did.
func Sweep() []int {
	entries, err := os.ReadDir(stateDir())
	if err != nil {
		return nil
	}
	var ended []int
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".pid") {
			continue
		}
		path := filepath.Join(stateDir(), e.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		lines := strings.Split(strings.TrimSpace(string(data)), "\n")
		pid, err := strconv.Atoi(strings.TrimSpace(lines[0]))
		if err != nil || pid <= 1 {
			_ = os.Remove(path)
			continue
		}
		if !alive(pid) {
			_ = os.Remove(path)
			continue
		}
		// A living process that still has a parent is someone else's child, or
		// ours: leave it. An orphan with a record is one we left behind.
		if ppidOf(pid) != 1 {
			continue
		}
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		_ = syscall.Kill(pid, syscall.SIGKILL)
		_ = os.Remove(path)
		ended = append(ended, pid)
	}
	return ended
}
