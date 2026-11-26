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
	"time"
)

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

// Launch starts obscura serve on a free port and waits until it answers CDP. It
// returns the endpoint and the function that stops it again.
//
// This is the small version: start, wait, stop. A shutdown that survives a
// killed parent is the next ticket (suntoad-6ao.1).
func Launch(ctx context.Context) (string, func(), error) {
	bin := FindObscura()
	if bin == "" {
		return "", nil, fmt.Errorf("obscura is not installed: set OBSCURA_PATH or put it in PATH")
	}
	port, err := freePort()
	if err != nil {
		return "", nil, err
	}
	cmd := exec.Command(bin, "serve", "--host", "127.0.0.1", "--port", fmt.Sprint(port))
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Start(); err != nil {
		return "", nil, fmt.Errorf("could not start obscura: %w", err)
	}
	stop := func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
			_, _ = cmd.Process.Wait()
		}
	}
	endpoint := fmt.Sprintf("http://127.0.0.1:%d", port)
	if err := waitCDP(ctx, endpoint); err != nil {
		stop()
		return "", nil, err
	}
	return endpoint, stop, nil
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

// waitCDP polls /json/version until the browser answers.
func waitCDP(ctx context.Context, endpoint string) error {
	deadline := time.Now().Add(15 * time.Second)
	client := &http.Client{Timeout: 2 * time.Second}
	for time.Now().Before(deadline) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"/json/version", nil)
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
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	return fmt.Errorf("obscura did not answer CDP on %s within 15 s", endpoint)
}
