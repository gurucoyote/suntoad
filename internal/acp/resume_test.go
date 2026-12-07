package acp

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"testing"
)

// fakeRefusingAgent plays a hermes that refuses an editor MCP policy on a
// session it did not open from ACP: the wire error carries only "Internal
// error", the reason sits in data.details.
func fakeRefusingAgent() {
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 1<<20), 1<<20)
	out := os.Stdout
	for in.Scan() {
		var req struct {
			ID     *int64          `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if json.Unmarshal(in.Bytes(), &req) != nil || req.ID == nil {
			continue
		}
		var answer string
		switch req.Method {
		case "initialize":
			answer = `{"jsonrpc":"2.0","id":` + itoa(*req.ID) + `,"result":{"protocolVersion":1,"agentCapabilities":{}}}`
		case "session/resume", "session/load":
			var p struct {
				SessionID  string           `json:"sessionId"`
				MCPServers []map[string]any `json:"mcpServers"`
			}
			json.Unmarshal(req.Params, &p)
			if len(p.MCPServers) > 0 {
				answer = `{"jsonrpc":"2.0","id":` + itoa(*req.ID) + `,"error":{"code":-32603,"message":"Internal error","data":{"details":"invalid_params"}}}`
			} else {
				answer = `{"jsonrpc":"2.0","id":` + itoa(*req.ID) + `,"result":{"sessionId":"` + p.SessionID + `"}}`
			}
		default:
			answer = `{"jsonrpc":"2.0","id":` + itoa(*req.ID) + `,"result":{}}`
		}
		os.Stdout.WriteString(answer + "\n")
		_ = out
	}
}

func itoa(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}

// TestResumeRefusalIsInvalidParams: the refusal looks like a bare internal
// error, and st only learns why from data.details. Without that, a store
// session that did not start in st could never be continued (Martin, 07.12.).
func TestResumeRefusalIsInvalidParams(t *testing.T) {
	if os.Getenv("SUNTOAD_TEST_REFUSING_AGENT") == "1" {
		fakeRefusingAgent()
		return
	}
	t.Setenv("SUNTOAD_TEST_REFUSING_AGENT", "1")
	ctx := context.Background()
	cl, err := Start(ctx, Handler{}, os.Args[0], "-test.run=TestResumeRefusalIsInvalidParams")
	if err != nil {
		t.Fatal(err)
	}
	defer cl.Close()
	if err := cl.Initialize(ctx); err != nil {
		t.Fatal(err)
	}
	servers := []any{map[string]any{"name": "suntoad", "type": "http", "url": "http://127.0.0.1:9/mcp"}}
	if _, err := cl.Resume(ctx, "local-abc", "/tmp", servers); err == nil {
		t.Fatal("resume with servers should be refused")
	} else if !InvalidParams(err) {
		t.Fatalf("refusal reads as %v, not as invalid params", err)
	}
	if _, err := cl.Resume(ctx, "local-abc", "/tmp", nil); err != nil {
		t.Fatalf("resume without servers: %v", err)
	}
}
