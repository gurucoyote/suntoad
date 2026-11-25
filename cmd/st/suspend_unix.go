//go:build unix

package main

import "syscall"

// suspend is Ctrl-Z: the terminal goes back to the shell, the process stops,
// and fg brings it back with a fresh picture. The keys are readable while the
// process is stopped, so the shell prompt has to be too - hence Fini first and
// Init afterwards, not just a signal.
func (a *app) suspend() error {
	a.suspending.Store(true)
	a.scr.Fini()
	err := syscall.Kill(syscall.Getpid(), syscall.SIGTSTP)
	a.suspending.Store(false)
	if err := a.scr.Init(); err != nil {
		return err
	}
	a.scr.Sync()
	return err
}
