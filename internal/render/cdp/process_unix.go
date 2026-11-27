//go:build !windows

package cdp

import (
	"os/exec"
	"syscall"
)

// processAttrs puts the browser in its own process group and asks the kernel to
// kill it when we die. Pdeathsig is tied to the thread that started the child and
// a Go runtime moves goroutines between threads, so it is a help, not a
// guarantee; the records in sweep.go are the real safety net.
func processAttrs(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
}

// askStop asks the browser and its group to end.
func askStop(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
	_ = cmd.Process.Signal(syscall.SIGTERM)
}
