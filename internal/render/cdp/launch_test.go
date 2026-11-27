package cdp

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeObscuraBinary builds a tiny program that behaves like "obscura serve":
// it answers /json/version and then sleeps until it is killed. Building it keeps
// the test free of a real browser.
func fakeObscuraBinary(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join(dir, "main.go")
	code := `package main

import (
	"fmt"
	"net/http"
	"os"
)

func main() {
	port := ""
	args := os.Args[1:]
	for i, a := range args {
		if a == "--port" && i+1 < len(args) {
			port = args[i+1]
		}
	}
	http.HandleFunc("/json/version", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, ` + "`" + `{"Browser":"Fake/1.0","webSocketDebuggerUrl":"ws://127.0.0.1:%s/devtools/browser/x"}` + "`" + `, port)
	})
	http.ListenAndServe("127.0.0.1:"+port, nil)
	select {}
}
`
	if err := os.WriteFile(src, []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "fakeobscura")
	build := exec.Command("go", "build", "-o", bin, src)
	build.Env = os.Environ()
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("could not build the fake browser: %v\n%s", err, out)
	}
	return bin
}

// TestLaunchAndStop: starting names the browser, stopping really ends it.
func TestLaunchAndStop(t *testing.T) {
	bin := fakeObscuraBinary(t)
	t.Setenv("OBSCURA_PATH", bin)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	svc, err := Launch(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(svc.Browser, "Fake") {
		t.Fatalf("the browser calls itself %q", svc.Browser)
	}
	pid := svc.cmd.Process.Pid
	svc.Stop()
	svc.Stop() // a second stop must not panic
	if processAlive(pid) {
		t.Fatalf("the browser (%d) survived Stop", pid)
	}
}

// TestAttachRefusesSilence: an endpoint that says nothing is reported, and
// quickly.
func TestAttachRefusesSilence(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	start := time.Now()
	_, err := Attach(ctx, "http://127.0.0.1:1")
	if err == nil {
		t.Fatal("an empty endpoint was accepted")
	}
	if !strings.Contains(err.Error(), "does not answer CDP") {
		t.Fatalf("the error is %q", err)
	}
	if took := time.Since(start); took > 6*time.Second {
		t.Fatalf("the refusal took %s", took)
	}
}

// TestFindObscuraPrefersTheSetting: OBSCURA_PATH wins over PATH.
func TestFindObscuraPrefersTheSetting(t *testing.T) {
	t.Setenv("OBSCURA_PATH", "/nonexistent/custom-obscura")
	if got := FindObscura(); got != "/nonexistent/custom-obscura" {
		t.Fatalf("FindObscura gave %q", got)
	}
	t.Setenv("OBSCURA_PATH", "")
	t.Setenv("PATH", t.TempDir())
	if got := FindObscura(); got != "" {
		t.Fatalf("an empty PATH still found %q", got)
	}
}

// processAlive reports whether a pid exists (zombies count, that is enough
// here: the test asks whether the process is gone).
func processAlive(pid int) bool {
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	return p.Signal(os.Signal(nil)) == nil
}

// contextWithTimeout keeps the test readable.
func contextWithTimeout(t *testing.T, d time.Duration) (context.Context, context.CancelFunc) {
	t.Helper()
	return context.WithTimeout(context.Background(), d)
}
