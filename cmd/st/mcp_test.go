package main

import (
	"context"
	"strings"
	"testing"
)

// TestMCPToolsNeedSharing: page_read and page_links refuse a buffer that is
// not shared, and serve a shared one with the numbers :linklist shows.
func TestMCPToolsNeedSharing(t *testing.T) {
	from := linkPage()
	a := newTestApp(t, from.Lines)
	a.page = from
	a.bufs = []*buffer{{page: from, name: "probe", way: "engine"}}
	a.cur = 0
	ctx := context.Background()

	if _, err := a.serveMCP("page_read", nil, ctx); err == nil {
		t.Fatal("page_read worked without :share")
	}
	if _, err := a.serveMCP("page_links", nil, ctx); err == nil {
		t.Fatal("page_links worked without :share")
	}

	if _, err := a.command(ctx, "share"); err != nil {
		t.Fatal(err)
	}
	if !a.bufs[0].shared {
		t.Fatal(":share did not share the buffer")
	}
	text, err := a.serveMCP("page_read", nil, ctx)
	if err != nil || !strings.Contains(text, "Start") {
		t.Errorf("page_read = %q, %v", text, err)
	}
	links, err := a.serveMCP("page_links", nil, ctx)
	if err != nil || !strings.Contains(links, "1 ") {
		t.Errorf("page_links = %q, %v", links, err)
	}
	if _, err := a.serveMCP("click", map[string]any{"number": float64(99)}, ctx); err == nil {
		t.Error("click 99 worked on a 3-link page")
	}
	if _, err := a.command(ctx, "share off"); err != nil {
		t.Fatal(err)
	}
	if a.bufs[0].shared {
		t.Error(":share off did not unshare")
	}
}
