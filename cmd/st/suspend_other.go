//go:build !unix

package main

// suspend is Ctrl-Z, and Ctrl-Z has no meaning without POSIX job control: on
// such a system the key says so instead of pretending.
func (a *app) suspend() error {
	a.msg = "Ctrl-Z gibt es hier nicht"
	return nil
}
