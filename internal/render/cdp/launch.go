package cdp

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

// Service is a browser suntoad started itself. Stop ends it, however often it is
// called, and the kernel kills the child with its parent (Pdeathsig), so a
// crashed st leaves no obscura behind.
type Service struct {
	// Endpoint is the HTTP base the CDP client dials.
	Endpoint string
	// Browser is what /json/version called itself, for the status line.
	Browser string
	cmd     *exec.Cmd
	once    sync.Once
}

// Stop ends the browser: SIGTERM to the whole group, then SIGKILL after a short
// grace. The group matters because obscura keeps workers that hold the port.
func (s *Service) Stop() {
	if s == nil {
		return
	}
	s.once.Do(func() {
		if s.cmd == nil || s.cmd.Process == nil {
			return
		}
		pid := s.cmd.Process.Pid
		_ = syscall.Kill(-pid, syscall.SIGTERM)
		_ = s.cmd.Process.Signal(syscall.SIGTERM)
		done := make(chan struct{})
		go func() {
			_, _ = s.cmd.Process.Wait()
			close(done)
		}()
		dropRecord(pid)
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			_ = syscall.Kill(-pid, syscall.SIGKILL)
			_ = s.cmd.Process.Kill()
			<-done
		}
	})
}

// FindObscura looks for the obscura binary the way pandoc is looked for: an
// explicit setting first, then the places this host keeps it, then PATH.
func FindObscura() string {
	if p := os.Getenv("OBSCURA_PATH"); p != "" {
		return p
	}
	if home, err := os.UserHomeDir(); err == nil {
		p := filepath.Join(home, ".lait", "bin", "obscura")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if p, err := exec.LookPath("obscura"); err == nil {
		return p
	}
	return ""
}

// Launch starts obscura serve on a free port and waits until it answers CDP.
func Launch(ctx context.Context) (*Service, error) {
	// A browser from a run that crashed is in the way (port, memory): clear the
	// orphans before starting a new one.
	_ = Sweep()
	bin := FindObscura()
	if bin == "" {
		return nil, fmt.Errorf("obscura is not installed: set OBSCURA_PATH or put it in PATH")
	}
	port, err := freePort()
	if err != nil {
		return nil, err
	}
	// The two allowances are deliberate: this browser serves one local user, and
	// without them a local page (127.0.0.1) and a local file are refused, which
	// is not what a browser on the desktop should do. The port stays on
	// loopback, so nothing of that is reachable from outside.
	cmd := exec.Command(bin, "serve",
		"--host", "127.0.0.1", "--port", fmt.Sprint(port),
		"--allow-private-network", "--allow-file-access", "--quiet")
	// Its own process group, so a stop reaches any worker it started; and the
	// kernel kills it when we die, which is the case a defer cannot cover.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("could not start obscura: %w", err)
	}
	_ = writeRecord(cmd.Process.Pid, fmt.Sprintf("http://127.0.0.1:%d", port))
	svc := &Service{Endpoint: fmt.Sprintf("http://127.0.0.1:%d", port), cmd: cmd}
	if err := waitCDP(ctx, svc); err != nil {
		svc.Stop()
		return nil, err
	}
	return svc, nil
}

// Attach checks an endpoint the caller named and reports what answers there. A
// named endpoint that says nothing gets a short wait: the caller pointed at it,
// so a long silence is an answer of its own.
func Attach(ctx context.Context, endpoint string) (*Service, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	svc := &Service{Endpoint: endpoint}
	if err := waitCDP(ctx, svc); err != nil {
		return nil, fmt.Errorf("%s does not answer CDP - is a browser running with --remote-debugging-port there?", endpoint)
	}
	return svc, nil
}

// freePort asks the kernel for a port and gives it back: the small gap between
// asking and using is acceptable for a loopback service.
func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

// waitCDP polls /json/version until the browser answers, and keeps the name it
// gives itself.
func waitCDP(ctx context.Context, svc *Service) error {
	deadline := time.Now().Add(15 * time.Second)
	client := &http.Client{Timeout: 2 * time.Second}
	var lastErr error
	for time.Now().Before(deadline) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, svc.Endpoint+"/json/version", nil)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err == nil {
			var info struct {
				Browser string `json:"Browser"`
			}
			decodeErr := json.NewDecoder(resp.Body).Decode(&info)
			resp.Body.Close()
			if decodeErr == nil && info.Browser != "" {
				svc.Browser = info.Browser
				return nil
			}
			lastErr = decodeErr
		} else {
			lastErr = err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	if lastErr != nil {
		return fmt.Errorf("no CDP on %s within 15 s: %w", svc.Endpoint, lastErr)
	}
	return fmt.Errorf("no CDP on %s within 15 s", svc.Endpoint)
}
