package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/gurucoyote/suntoad/internal/browser"
	"github.com/gurucoyote/suntoad/internal/mcp"
)

// eventMCP carries one MCP tool call to the display loop. The screen belongs
// to that loop, so the HTTP handler never touches a page directly.
type eventMCP struct {
	tcell.EventTime
	req *mcpRequest
}

type mcpRequest struct {
	tool  string
	args  map[string]any
	reply chan mcpReply
}

type mcpReply struct {
	text string
	err  error
}

// postMCP wakes the display loop with one tool call.
func (a *app) postMCP(req *mcpRequest) {
	if a.scr == nil {
		return
	}
	a.scr.PostEvent(&eventMCP{EventTime: tcell.EventTime{}, req: req})
}

// callMCP runs one tool: inline when there is no screen (tests), otherwise on
// the display loop with a generous wait - opening a page may take seconds.
func (a *app) callMCP(tool string, args map[string]any) (string, error) {
	if a.scr == nil {
		return a.serveMCP(tool, args, a.curCtx)
	}
	req := &mcpRequest{tool: tool, args: args, reply: make(chan mcpReply, 1)}
	a.postMCP(req)
	select {
	case r := <-req.reply:
		return r.text, r.err
	case <-time.After(2 * time.Minute):
		return "", fmt.Errorf("the browser did not answer in time")
	}
}

// serveMCP executes one tool on the display loop.
func (a *app) serveMCP(tool string, args map[string]any, ctx context.Context) (string, error) {
	switch tool {
	case "buffer_list":
		var b strings.Builder
		for i, buf := range a.bufs {
			mark := ""
			if i == a.cur {
				mark = " (current)"
			}
			title, url := "", ""
			if buf.page != nil {
				title, url = buf.page.Title, buf.page.URL
			}
			shared := ""
			if buf.shared {
				shared = " (shared)"
			}
			fmt.Fprintf(&b, "%d %s: %s - %s%s%s\n", i+1, buf.name, title, url, mark, shared)
		}
		if b.Len() == 0 {
			return "no buffers", nil
		}
		return b.String(), nil
	case "page_read":
		buf, err := a.sharedBuffer(args)
		if err != nil {
			return "", err
		}
		if buf.page == nil {
			return "", fmt.Errorf("buffer %s is empty", buf.name)
		}
		return joinLines(buf.page), nil
	case "page_links":
		buf, err := a.sharedBuffer(args)
		if err != nil {
			return "", err
		}
		if buf.page == nil {
			return "", fmt.Errorf("buffer %s is empty", buf.name)
		}
		links := pageLinks(buf.page)
		if len(links) == 0 {
			return "no links on this page", nil
		}
		var b strings.Builder
		for _, lk := range links {
			fmt.Fprintf(&b, "%d %s -> %s\n", lk.Number, lk.Text, lk.Href)
		}
		return b.String(), nil
	case "open":
		addr, _ := args["address"].(string)
		if addr == "" {
			return "", fmt.Errorf("address missing")
		}
		buf, err := a.sharedBuffer(args)
		if err != nil {
			return "", err
		}
		if err := a.openInBuffer(ctx, buf, addr); err != nil {
			return "", err
		}
		return pageHead(buf.page), nil
	case "click":
		n, ok := asInt(args["number"])
		if !ok {
			return "", fmt.Errorf("number missing")
		}
		buf, err := a.sharedBuffer(args)
		if err != nil {
			return "", err
		}
		links := pageLinks(buf.page)
		if n < 1 || n > len(links) {
			return "", fmt.Errorf("link %d does not exist - there are %d", n, len(links))
		}
		if err := a.openInBuffer(ctx, buf, links[n-1].Href); err != nil {
			return "", err
		}
		return pageHead(buf.page), nil
	case "back":
		buf, err := a.sharedBuffer(args)
		if err != nil {
			return "", err
		}
		if err := a.backInBuffer(buf); err != nil {
			return "", err
		}
		return pageHead(buf.page), nil
	}
	return "", fmt.Errorf("unknown tool: %s", tool)
}

// mcpTools is the tool table the server offers.
func (a *app) mcpTools() []mcp.Tool {
	call := func(name string) func(context.Context, map[string]any) (string, error) {
		return func(ctx context.Context, args map[string]any) (string, error) {
			return a.callMCP(name, args)
		}
	}
	bufArg := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"buffer": map[string]any{"type": "string", "description": "buffer name or number; default is the current buffer"},
		},
	}
	return []mcp.Tool{
		{Name: "buffer_list", Description: "List the buffers: number, name, title, address, shared marker.", InputSchema: bufArg, Call: call("buffer_list")},
		{Name: "page_read", Description: "Read the text of a shared buffer's page.", InputSchema: bufArg, Call: call("page_read")},
		{Name: "page_links", Description: "List the links of a shared buffer's page with the numbers :linklist shows.", InputSchema: bufArg, Call: call("page_links")},
		{Name: "open", Description: "Open an address in a shared buffer and say where it landed.", InputSchema: map[string]any{"type": "object", "required": []any{"address"}, "properties": map[string]any{"address": map[string]any{"type": "string"}, "buffer": map[string]any{"type": "string"}}}, Call: call("open")},
		{Name: "click", Description: "Follow link number from :linklist in a shared buffer.", InputSchema: map[string]any{"type": "object", "required": []any{"number"}, "properties": map[string]any{"number": map[string]any{"type": "integer"}, "buffer": map[string]any{"type": "string"}}}, Call: call("click")},
		{Name: "back", Description: "Go one step back in a shared buffer.", InputSchema: bufArg, Call: call("back")},
	}
}

// sharedBuffer resolves the buffer argument and demands sharing.
func (a *app) sharedBuffer(args map[string]any) (*buffer, error) {
	name, _ := args["buffer"].(string)
	i := a.cur
	if name != "" {
		n, ok := a.bufferByName(name)
		if !ok {
			return nil, fmt.Errorf("no buffer %s", name)
		}
		i = n
	}
	if i < 0 || i >= len(a.bufs) {
		return nil, fmt.Errorf("no buffer here")
	}
	buf := a.bufs[i]
	if !buf.shared {
		return nil, fmt.Errorf("buffer %s is not shared - :share in st shares it", buf.name)
	}
	return buf, nil
}

func joinLines(p *browser.Page) string {
	var b strings.Builder
	for _, l := range p.Lines {
		b.WriteString(l.Text)
		b.WriteByte('\n')
	}
	return b.String()
}

func pageHead(p *browser.Page) string {
	if p == nil {
		return "no page"
	}
	return p.Title + " - " + p.URL
}

func asInt(v any) (int, bool) {
	switch n := v.(type) {
	case float64:
		return int(n), true
	case int:
		return n, true
	case jsonNumber:
		i, err := n.Int64()
		return int(i), err == nil
	}
	return 0, false
}

type jsonNumber interface {
	Int64() (int64, error)
}

// openInBuffer loads target with buf in front, then puts the visitor's buffer
// back in front. The shared buffer keeps the new page.
func (a *app) openInBuffer(ctx context.Context, buf *buffer, target string) error {
	front := a.cur
	a.saveBuffer()
	i := a.bufferIndex(buf)
	a.switchTo(i)
	err := a.open(ctx, target)
	if err == nil {
		a.saveBuffer()
	}
	a.switchTo(front)
	return err
}

func (a *app) bufferIndex(buf *buffer) int {
	for i, b := range a.bufs {
		if b == buf {
			return i
		}
	}
	return a.cur
}

// backInBuffer is back() for one buffer, without moving the visitor.
func (a *app) backInBuffer(buf *buffer) error {
	if len(buf.hist) == 0 {
		return fmt.Errorf("no page before in buffer %s", buf.name)
	}
	e := buf.hist[len(buf.hist)-1]
	buf.hist = buf.hist[:len(buf.hist)-1]
	buf.fwd = append(buf.fwd, entry{page: buf.page, row: buf.row})
	buf.page = e.page
	buf.row = e.row
	return nil
}
