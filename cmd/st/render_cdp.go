package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"time"

	"suntoad/internal/render/cdp"
)

// readWithCDP reads a page through the Chrome DevTools Protocol. Without an
// endpoint it starts obscura itself and stops it again: obscura is the headless
// default, Chrome is the exception the caller names (suntoad-6ao.6).
func readWithCDP(ctx context.Context, endpoint, target string, cols int) (*cdp.Page, string, error) {
	note := ""
	stop := func() {}
	if endpoint == "" {
		if env := os.Getenv("SUNTOAD_CDP_URL"); env != "" {
			endpoint = env
		}
	}
	if endpoint == "" {
		start := time.Now()
		statusLine("cdp: starting obscura")
		started, stopper, err := cdp.Launch(ctx)
		if err != nil {
			return nil, "", err
		}
		endpoint, stop = started, stopper
		note = fmt.Sprintf("obscura in %.1f s", time.Since(start).Seconds())
	} else {
		note = "an existing CDP endpoint"
	}
	defer stop()

	statusLine("cdp: reading " + target)
	start := time.Now()
	page, err := cdp.Open(ctx, endpoint, target, cols)
	if err != nil {
		return nil, note, err
	}
	note = fmt.Sprintf("%s, %d lines in %.1f s", note, len(page.Lines()), time.Since(start).Seconds())
	return page, note, nil
}

// endpointReachable tells whether an address answers like CDP, for a clearer
// message than a dial error.
func endpointReachable(ctx context.Context, endpoint string) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"/json/version", nil)
	if err != nil {
		return false
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}
