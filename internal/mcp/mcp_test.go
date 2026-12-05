package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

// TestEntryCarriesUrlAndToken: the session/new entry points at the live
// server with the bearer header the server demands.
func TestEntryCarriesUrlAndToken(t *testing.T) {
	s := New(nil)
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	e := s.Entry()
	if e["name"] != "suntoad" || e["type"] != "http" || e["url"] != s.URL() {
		t.Errorf("entry = %v", e)
	}
	hdr := e["headers"].([]any)[0].(map[string]any)
	if hdr["name"] != "Authorization" || hdr["value"] != "Bearer "+s.Token() {
		t.Errorf("header = %v", hdr)
	}
}

// TestInitializeAndToolsList: the endpoint answers the three calls the agent
// makes first, and a wrong token gets 404.
func TestInitializeAndToolsList(t *testing.T) {
	s := New([]Tool{{
		Name:        "buffer_list",
		Description: "list the buffers",
		Call: func(ctx context.Context, args map[string]any) (string, error) {
			return "1 buffer: probe", nil
		},
	}})
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	call := func(token, method string, params any) (int, map[string]any) {
		body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
		req, _ := http.NewRequest(http.MethodPost, s.URL(), bytes.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		var out map[string]any
		json.Unmarshal(raw, &out)
		return resp.StatusCode, out
	}

	if code, _ := call("wrong", "initialize", nil); code != http.StatusNotFound {
		t.Errorf("wrong token: status %d, want 404", code)
	}
	code, out := call(s.Token(), "initialize", nil)
	if code != http.StatusOK {
		t.Fatalf("initialize: status %d", code)
	}
	result, ok := out["result"].(map[string]any)
	if !ok {
		t.Fatalf("initialize: no result in %v", out)
	}
	if result["protocolVersion"] != "2024-11-05" {
		t.Errorf("protocolVersion = %v", result["protocolVersion"])
	}
	code, out = call(s.Token(), "tools/list", nil)
	if code != http.StatusOK {
		t.Fatalf("tools/list: status %d", code)
	}
	tools := out["result"].(map[string]any)["tools"].([]any)
	if len(tools) != 1 {
		t.Fatalf("%d tools, want 1", len(tools))
	}
	name := tools[0].(map[string]any)["name"]
	if name != "buffer_list" {
		t.Errorf("tool name = %v, want buffer_list", name)
	}
	code, out = call(s.Token(), "tools/call", map[string]any{"name": "buffer_list", "arguments": map[string]any{}})
	if code != http.StatusOK {
		t.Fatalf("tools/call: status %d", code)
	}
	content := out["result"].(map[string]any)["content"].([]any)
	text := content[0].(map[string]any)["text"]
	if text != "1 buffer: probe" {
		t.Errorf("tool answer = %v", text)
	}
	// An unknown tool is a JSON-RPC error, not a crash.
	_, out = call(s.Token(), "tools/call", map[string]any{"name": "nope", "arguments": map[string]any{}})
	if out["error"] == nil {
		t.Errorf("unknown tool gave no error: %v", out)
	}
}
