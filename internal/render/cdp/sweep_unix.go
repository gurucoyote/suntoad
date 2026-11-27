//go:build !windows

package cdp

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
)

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

// killGroup ends a browser and the workers it started.
func killGroup(pid int) {
	_ = syscall.Kill(-pid, syscall.SIGKILL)
	_ = syscall.Kill(pid, syscall.SIGKILL)
}
