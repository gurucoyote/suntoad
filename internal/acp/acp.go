// Package acp talks to an agent over the Agent Client Protocol: JSON-RPC 2.0,
// one message per line, over stdin and stdout of a child process.
//
// Measured against hermes acp 0.22.5 on 2026-12-02: initialize, session/new,
// session/prompt, and session/update notifications carrying
// agent_message_chunk, agent_thought_chunk, tool_call and usage_update. The
// prompt call returns when the turn ends, so streaming arrives as notifications
// while the call is still open.
package acp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
)

// Update is one session/update notification, in the agent's own words.
type Update struct {
	SessionID string
	Kind      string // agent_message_chunk, agent_thought_chunk, tool_call, ...
	Raw       json.RawMessage
	// Text is the chunk text for the two message kinds.
	Text string
	// Title, Status and CallID belong to tool_call updates.
	Title  string
	Status string
	CallID string
	// Image is set when the chunk carries a picture instead of text.
	Image *Image
}

// Image is one picture the agent sent: either the bytes themselves (base64 in
// Data) or a file the agent points at (URI). An agent may send both; Data wins
// when st has to store it.
type Image struct {
	Data     string
	MimeType string
	URI      string
}

// Permission is one request to allow something. Answer says whether to allow
// it and whether that allowance lasts.
type Permission struct {
	SessionID string
	Title     string
	Command   string
	// Tool is the tool's own name (write_file, bash, ...), Kind its class
	// (edit, execute, read), Target what it touches: a path or a command.
	Tool   string
	Kind   string
	Target string
	// Options are the agent's own answers, in its order. st shows them and
	// sends one back; it does not invent scopes the agent never offered.
	Options []Option
}

// Option is one answer the agent offers for a request.
type Option struct {
	ID   string
	Name string
	Kind string
}

// Handler is what the browser gives the client: where to put updates and how
// to answer a permission request.
type Handler struct {
	Update     func(Update)
	Permission func(Permission) string // returns an option id, e.g. allow_once
}

// Client is one running agent.
type Client struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	mu     sync.Mutex
	nextID int64
	waits  map[int64]chan response
	closed chan struct{}
	once   sync.Once
	h      Handler
}

type response struct {
	Result json.RawMessage
	Err    *rpcError
}

type rpcError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func (e *rpcError) Error() string { return fmt.Sprintf("acp: %s (%d)", e.Message, e.Code) }

// InvalidParams says whether the agent turned the call down because of its
// parameters. The message alone does not tell: the server wraps it as
// "Internal error", the reason only travels in data.details.
func InvalidParams(err error) bool {
	var e *rpcError
	if !errors.As(err, &e) {
		return false
	}
	return bytes.Contains(e.Data, []byte(`"invalid_params"`))
}

// Start runs the agent and begins reading its messages.
func Start(ctx context.Context, h Handler, name string, args ...string) (*Client, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	// The agent's own logging goes to stderr; it must not pollute the stream.
	cmd.Stderr = nil
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	c := &Client{cmd: cmd, stdin: stdin, waits: map[int64]chan response{}, closed: make(chan struct{}), h: h}
	go c.read(stdout)
	go func() {
		cmd.Wait()
		c.close()
	}()
	return c, nil
}

// close ends every waiting call.
func (c *Client) close() {
	c.once.Do(func() {
		close(c.closed)
		c.mu.Lock()
		for id, ch := range c.waits {
			ch <- response{Err: &rpcError{Message: "agent beendet"}}
			delete(c.waits, id)
		}
		c.mu.Unlock()
	})
}

// Closed is done when the agent process is gone.
func (c *Client) Closed() <-chan struct{} { return c.closed }

// read is the only reader of the stream: it separates answers from requests and
// notifications, and it never blocks on a handler.
func (c *Client) read(r io.Reader) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64<<10), 8<<20)
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var msg struct {
			ID     *int64          `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
			Result json.RawMessage `json:"result"`
			Error  *rpcError       `json:"error"`
		}
		if err := json.Unmarshal(line, &msg); err != nil {
			continue
		}
		switch {
		case msg.Method != "" && msg.ID != nil:
			go c.answer(msg.ID, msg.Method, msg.Params)
		case msg.Method != "":
			c.notify(msg.Method, msg.Params)
		case msg.ID != nil:
			c.mu.Lock()
			ch, ok := c.waits[*msg.ID]
			delete(c.waits, *msg.ID)
			c.mu.Unlock()
			if ok {
				ch <- response{Result: msg.Result, Err: msg.Error}
			}
		}
	}
	c.close()
}

// notify hands a notification to the handler; session/update is the one that
// carries the conversation.
func (c *Client) notify(method string, params json.RawMessage) {
	if method != "session/update" || c.h.Update == nil {
		return
	}
	var p struct {
		SessionID string `json:"sessionId"`
		Update    struct {
			Kind       string          `json:"sessionUpdate"`
			Content    json.RawMessage `json:"content"`
			Title      string          `json:"title"`
			Status     string          `json:"status"`
			ToolCallID string          `json:"toolCallId"`
		} `json:"update"`
	}
	if json.Unmarshal(params, &p) != nil {
		return
	}
	u := Update{SessionID: p.SessionID, Kind: p.Update.Kind, Raw: params}
	u.Text, u.Image = decodeContent(p.Update.Content)
	u.Title, u.Status, u.CallID = p.Update.Title, p.Update.Status, p.Update.ToolCallID
	c.h.Update(u)
}

// decodeContent reads one content block, or the first picture out of a list of
// them: the protocol says one block, and an agent that sends a list must still
// be read. Text stays text; a picture becomes an Image and is not shown as
// characters.
func decodeContent(raw json.RawMessage) (string, *Image) {
	type block struct {
		Type     string `json:"type"`
		Text     string `json:"text"`
		Data     string `json:"data"`
		MimeType string `json:"mimeType"`
		URI      string `json:"uri"`
	}
	asImage := func(b block) *Image {
		if b.Data == "" && b.URI == "" {
			return nil
		}
		return &Image{Data: b.Data, MimeType: b.MimeType, URI: b.URI}
	}
	if len(raw) == 0 {
		return "", nil
	}
	var one block
	if err := json.Unmarshal(raw, &one); err == nil && one.Type != "" {
		if one.Type == "image" {
			return "", asImage(one)
		}
		return one.Text, nil
	}
	var many []block
	if err := json.Unmarshal(raw, &many); err == nil {
		var text strings.Builder
		var img *Image
		for _, b := range many {
			switch b.Type {
			case "image":
				if img == nil {
					img = asImage(b)
				}
			case "text":
				text.WriteString(b.Text)
			}
		}
		return text.String(), img
	}
	return "", nil
}

// answer replies to a request from the agent - today only a permission.
func (c *Client) answer(id *int64, method string, params json.RawMessage) {
	if method != "session/request_permission" || c.h.Permission == nil {
		c.reply(id, nil, &rpcError{Code: -32601, Message: "nicht unterstützt: " + method})
		return
	}
	var p struct {
		SessionID string `json:"sessionId"`
		ToolCall  struct {
			Title    string `json:"title"`
			Kind     string `json:"kind"`
			RawInput struct {
				Tool      string          `json:"tool"`
				Command   string          `json:"command"`
				Arguments json.RawMessage `json:"arguments"`
			} `json:"rawInput"`
		} `json:"toolCall"`
		Options []struct {
			OptionID string `json:"optionId"`
			Name     string `json:"name"`
			Kind     string `json:"kind"`
		} `json:"options"`
	}
	json.Unmarshal(params, &p)
	perm := Permission{
		SessionID: p.SessionID,
		Title:     p.ToolCall.Title,
		Command:   p.ToolCall.RawInput.Command,
		Tool:      p.ToolCall.RawInput.Tool,
		Kind:      p.ToolCall.Kind,
	}
	if perm.Tool == "" {
		perm.Tool = perm.Kind
	}
	perm.Target = targetOf(perm.Command, decodeArgs(p.ToolCall.RawInput.Arguments))
	if perm.Target == "" {
		// Some agents name the target only in the title, after a colon.
		if i := strings.LastIndex(perm.Title, ": "); i >= 0 {
			if cand := strings.TrimSpace(perm.Title[i+2:]); strings.HasPrefix(cand, "/") {
				perm.Target = cand
			}
		}
	}
	for _, o := range p.Options {
		perm.Options = append(perm.Options, Option{ID: o.OptionID, Name: o.Name, Kind: o.Kind})
	}
	chosen := c.h.Permission(perm)
	if chosen == "" {
		chosen = "reject_once"
	}
	c.reply(id, map[string]any{
		"outcome": map[string]any{"outcome": "selected", "optionId": chosen},
	}, nil)
}

// decodeArgs reads the tool arguments, which arrive either as an object or as
// a JSON string holding one.
func decodeArgs(raw json.RawMessage) map[string]any {
	if len(raw) == 0 {
		return nil
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) == nil {
		return m
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		json.Unmarshal([]byte(s), &m)
	}
	return m
}

// targetOf finds what an action touches, so a grant can name it.
func targetOf(command string, args map[string]any) string {
	for _, k := range []string{"path", "file_path", "filename", "notebook_path"} {
		if v, ok := args[k].(string); ok && v != "" {
			return v
		}
	}
	if command != "" {
		return strings.Join(strings.Fields(command), " ")
	}
	return ""
}

func (c *Client) reply(id *int64, result any, errObj *rpcError) {
	msg := map[string]any{"jsonrpc": "2.0", "id": id}
	if errObj != nil {
		msg["error"] = errObj
	} else {
		msg["result"] = result
	}
	c.write(msg)
}

func (c *Client) write(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, err := c.stdin.Write(append(b, '\n')); err != nil {
		return err
	}
	return nil
}

// call sends a request and waits for its answer.
func (c *Client) call(ctx context.Context, method string, params any, out any) error {
	c.mu.Lock()
	c.nextID++
	id := c.nextID
	ch := make(chan response, 1)
	c.waits[id] = ch
	c.mu.Unlock()

	if err := c.write(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}); err != nil {
		return err
	}
	select {
	case r := <-ch:
		if r.Err != nil {
			return r.Err
		}
		if out != nil && len(r.Result) > 0 {
			return json.Unmarshal(r.Result, out)
		}
		return nil
	case <-c.closed:
		return fmt.Errorf("acp: der Agent hat den Lauf beendet")
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Initialize is the first call; the protocol version is 1.
func (c *Client) Initialize(ctx context.Context) error {
	return c.call(ctx, "initialize", map[string]any{
		"protocolVersion": 1,
		"clientCapabilities": map[string]any{
			"fs":       map[string]any{"readTextFile": false, "writeTextFile": false},
			"terminal": false,
		},
	}, nil)
}

// NewSession opens a conversation in a directory and returns its id. The mcp
// servers are bound for the lifetime of the conversation.
func (c *Client) NewSession(ctx context.Context, cwd string, mcpServers []any) (string, error) {
	var out struct {
		SessionID string `json:"sessionId"`
	}
	if mcpServers == nil {
		mcpServers = []any{}
	}
	err := c.call(ctx, "session/new", map[string]any{"cwd": cwd, "mcpServers": mcpServers}, &out)
	return out.SessionID, err
}

// Prompt sends a message and returns the stop reason once the turn is over.
// The answer itself arrives as notifications while this call is open.
func (c *Client) Prompt(ctx context.Context, sessionID, text string) (string, error) {
	var out struct {
		StopReason string `json:"stopReason"`
	}
	err := c.call(ctx, "session/prompt", map[string]any{
		"sessionId": sessionID,
		"prompt":    []any{map[string]any{"type": "text", "text": text}},
	}, &out)
	return out.StopReason, err
}

// Cancel asks the agent to stop the running turn. It is a notification, not a
// call: the answer to the prompt comes back with stopReason cancelled.
func (c *Client) Cancel(sessionID string) error {
	return c.write(map[string]any{
		"jsonrpc": "2.0", "method": "session/cancel",
		"params": map[string]any{"sessionId": sessionID},
	})
}

// Close ends the agent.
func (c *Client) Close() {
	if c.cmd != nil && c.cmd.Process != nil {
		c.cmd.Process.Kill()
	}
}

// Load attaches to a stored session, so the next prompt continues it instead of
// starting over. The agent may replay the old history; the caller ignores those
// updates because it already shows the transcript.
func (c *Client) Load(ctx context.Context, sessionID, cwd string, mcpServers []any) error {
	if mcpServers == nil {
		mcpServers = []any{}
	}
	return c.call(ctx, "session/load", map[string]any{
		"sessionId":  sessionID,
		"cwd":        cwd,
		"mcpServers": mcpServers,
	}, nil)
}

// SessionList asks the agent for the sessions it knows in cwd.
func (c *Client) SessionList(ctx context.Context, cwd string) ([]SessionInfo, error) {
	var out struct {
		Sessions []SessionInfo `json:"sessions"`
	}
	params := map[string]any{}
	if cwd != "" {
		params["cwd"] = cwd
	}
	if err := c.call(ctx, "session/list", params, &out); err != nil {
		return nil, err
	}
	return out.Sessions, nil
}

// SessionInfo is what an agent says about one stored session. It carries no
// text, which is why the picker reads the harness's files instead
// (suntoad-ai-waehler): a session is identified by what was said last.
type SessionInfo struct {
	ID        string `json:"sessionId"`
	Cwd       string `json:"cwd"`
	Title     string `json:"title"`
	UpdatedAt string `json:"updatedAt"`
}

// Resume continues a stored session and returns the id that is now live: an
// agent may answer with a different one, and a prompt to the old id would reach
// nothing (hermes creates a new session when it does not know the id).
func (c *Client) Resume(ctx context.Context, sessionID, cwd string, mcpServers []any) (string, error) {
	var out struct {
		SessionID string `json:"sessionId"`
	}
	if mcpServers == nil {
		mcpServers = []any{}
	}
	err := c.call(ctx, "session/resume", map[string]any{
		"sessionId":  sessionID,
		"cwd":        cwd,
		"mcpServers": mcpServers,
	}, &out)
	if err != nil {
		return "", err
	}
	if out.SessionID == "" {
		return sessionID, nil
	}
	return out.SessionID, nil
}
