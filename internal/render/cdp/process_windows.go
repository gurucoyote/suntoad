//go:build windows

package cdp

import "os/exec"

// processAttrs has nothing to set on Windows: there are no process groups and no
// Pdeathsig. The headless browser is started from Unix in practice; on Windows
// the service is only used with a browser the caller named (--cdp-url).
func processAttrs(cmd *exec.Cmd) {}

// askStop has no graceful signal on Windows, only Kill.
func askStop(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}
