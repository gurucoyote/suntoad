// Package mcp is the small Model Context Protocol server st offers to the
// agent: JSON-RPC 2.0 over HTTP (streamable transport) on loopback, with a
// random bearer token. The tools are the browser's own actions; the server
// only speaks the protocol, the handlers live in the caller.
package mcp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"sync"
)

// Tool is one action the agent can call.
type Tool struct {
	Name        string
	Description string
	// InputSchema is a JSON Schema object for the arguments; nil means no
	// arguments.
	InputSchema any
	Call        func(ctx context.Context, args map[string]any) (string, error)
}

// Server is one MCP endpoint on 127.0.0.1 with a random token.
type Server struct {
	token string
	tools []Tool
	mu    sync.Mutex
	ln    net.Listener
	http  *http.Server
}

// New builds a server with the given tools and a fresh token.
func New(tools []Tool) *Server {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return &Server{token: hex.EncodeToString(b), tools: tools}
}

// Token is the bearer token the agent must present.
func (s *Server) Token() string { return s.token }

// URL is the endpoint the agent connects to.
func (s *Server) URL() string {
	if s.ln == nil {
		return ""
	}
	return "http://" + s.ln.Addr().String() + "/mcp"
}

// Start listens on loopback and serves in the background.
func (s *Server) Start() error {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.ln = ln
	s.http = &http.Server{Handler: s.handler()}
	s.mu.Unlock()
	go s.http.Serve(ln)
	return nil
}

// Close stops the server.
func (s *Server) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.http != nil {
		s.http.Close()
	}
}

// Entry is the mcpServers entry for session/new, as the ACP client sends it.
func (s *Server) Entry() map[string]any {
	return map[string]any{
		"name":    "suntoad",
		"type":    "http",
		"url":     s.URL(),
		"headers": []any{map[string]any{"name": "Authorization", "value": "Bearer " + s.token}},
	}
}

func (s *Server) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/mcp" || r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+s.token {
			http.NotFound(w, r)
			return
		}
		var msg struct {
			JSONRPC string          `json:"jsonrpc"`
			ID      json.RawMessage `json:"id"`
			Method  string          `json:"method"`
			Params  json.RawMessage `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&msg); err != nil {
			writeErr(w, nil, -32700, "parse error")
			return
		}
		switch msg.Method {
		case "initialize":
			writeResult(w, msg.ID, map[string]any{
				"protocolVersion": "2024-11-05",
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo":      map[string]any{"name": "suntoad", "version": "0.1"},
			})
		case "notifications/initialized", "notifications/cancelled":
			w.WriteHeader(http.StatusAccepted)
		case "tools/list":
			tools := make([]any, 0, len(s.tools))
			for _, t := range s.tools {
				schema := t.InputSchema
				if schema == nil {
					schema = map[string]any{"type": "object", "properties": map[string]any{}}
				}
				tools = append(tools, map[string]any{
					"name":        t.Name,
					"description": t.Description,
					"inputSchema": schema,
				})
			}
			writeResult(w, msg.ID, map[string]any{"tools": tools})
		case "tools/call":
			var p struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			}
			if err := json.Unmarshal(msg.Params, &p); err != nil {
				writeErr(w, msg.ID, -32602, "bad params")
				return
			}
			var tool *Tool
			for i := range s.tools {
				if s.tools[i].Name == p.Name {
					tool = &s.tools[i]
					break
				}
			}
			if tool == nil {
				writeErr(w, msg.ID, -32602, "unknown tool: "+p.Name)
				return
			}
			text, err := tool.Call(r.Context(), p.Arguments)
			if err != nil {
				writeResult(w, msg.ID, map[string]any{
					"content": []any{map[string]any{"type": "text", "text": err.Error()}},
					"isError": true,
				})
				return
			}
			writeResult(w, msg.ID, map[string]any{
				"content": []any{map[string]any{"type": "text", "text": text}},
			})
		case "ping":
			writeResult(w, msg.ID, map[string]any{})
		default:
			writeErr(w, msg.ID, -32601, "method not found: "+msg.Method)
		}
	})
}

func writeResult(w http.ResponseWriter, id json.RawMessage, result any) {
	if id == nil {
		id = json.RawMessage("null")
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
}

func writeErr(w http.ResponseWriter, id json.RawMessage, code int, message string) {
	if id == nil {
		id = json.RawMessage("null")
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"jsonrpc": "2.0", "id": id,
		"error": map[string]any{"code": code, "message": message},
	})
}
