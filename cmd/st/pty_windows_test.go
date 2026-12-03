//go:build windows

package main

// What the shell buffer does on Windows, proved on a real pseudoconsole
// (suntoad-59k). The report goes to %TEMP%\st-win-test.log as well, because a
// test run through scripts/winrun.sh has no screen to read.
//
//   GOOS=windows go test -c -o /tmp/st-win-test.exe ./cmd/st
//   scripts/winrun.sh /tmp/st-win-test.exe st-win-test.log -test.run TestWindowsShellSession

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

type winReport struct {
	t   *testing.T
	log *os.File
}

func newWinReport(t *testing.T) *winReport {
	path := filepath.Join(os.TempDir(), "st-win-test.log")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return &winReport{t: t}
	}
	r := &winReport{t: t, log: f}
	t.Cleanup(func() { f.Close() })
	r.printf("app: %s\n", path)
	return r
}

func (r *winReport) printf(format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	r.t.Log(strings.TrimRight(line, "\n"))
	if r.log != nil {
		fmt.Fprintln(r.log, strings.TrimRight(line, "\n"))
		r.log.Sync()
	}
}

func (r *winReport) check(ok bool, what string) {
	if ok {
		r.printf("OK   %s", what)
		return
	}
	r.printf("FEHL %s", what)
	r.t.Errorf("%s", what)
}

func TestWindowsShellSession(t *testing.T) {
	rep := newWinReport(t)
	dir := os.TempDir()
	sh, err := startShell(dir, 24, 80)
	if err != nil {
		rep.printf("startShell: %v", err)
		t.Fatalf("startShell: %v", err)
	}
	defer sh.Close()
	rep.printf("shell pid=%d dir=%q", sh.Pid(), sh.Dir())

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	res, err := sh.Run(ctx, "echo hallo")
	rep.printf("echo hallo -> output=%q dir=%q status=%d err=%v", res.Output, res.Dir, res.Status, err)
	rep.check(err == nil, "echo laeuft ohne Fehler")
	rep.check(strings.Contains(res.Output, "hallo"), "echo hallo gibt hallo zurueck")
	rep.check(res.Status == 0, "echo hat Rueckgabewert 0")

	// State stays: what one line sets, the next one still has.
	if _, err := sh.Run(ctx, "set MERKE=hallo"); err != nil {
		rep.printf("set MERKE: %v", err)
	}
	res, err = sh.Run(ctx, "echo %MERKE%")
	rep.printf("echo %%MERKE%% -> output=%q err=%v", res.Output, err)
	rep.check(strings.Contains(res.Output, "hallo"), "eine Variable haelt ueber zwei Zeilen")

	// cd changes the folder, and the marker reports it.
	res, err = sh.Run(ctx, `cd /d C:\Windows`)
	rep.printf("cd Windows -> dir=%q status=%d err=%v", res.Dir, res.Status, err)
	rep.check(err == nil && res.Status == 0, "cd Windows laeuft")
	rep.check(strings.HasSuffix(strings.TrimSpace(res.Dir), `Windows`), "der Ordner ist C:\\Windows")

	res, err = sh.Run(ctx, "cd ..")
	rep.printf("cd .. -> dir=%q err=%v", res.Dir, err)
	rep.check(strings.TrimSpace(res.Dir) == `C:\`, "cd .. geht nach C:\\")

	// The exit status comes back with the marker.
	res, err = sh.Run(ctx, `cmd /c exit 3`)
	rep.printf("cmd /c exit 3 -> status=%d err=%v", res.Status, err)
	rep.check(res.Status == 3, "der Rueckgabewert ist 3")

	// A screen is kept for programs that draw one.
	rep.printf("screen lines=%d", len(strings.Split(sh.Screen(), "\n")))
}

// TestAltScreenRule holds the rule that decides text against picture: a console
// repositions the cursor on almost every byte, so a cursor move alone must not
// mean "this is a program's screen".
func TestAltScreenRule(t *testing.T) {
	rep := newWinReport(t)
	for _, s := range []string{"\x1b[?1049h\x1b[H", "\x1b[?47h", "\x1b[?1047h"} {
		rep.check(takesAltScreen(s), "Alternativschirm erkannt: "+strconv.Quote(s))
	}
	for _, s := range []string{"hallo\r\nC:\\>", "\x1b[14;1Hhallo", "\x1b[?25h"} {
		rep.check(!takesAltScreen(s), "Text bleibt Text: "+strconv.Quote(s))
	}
}
