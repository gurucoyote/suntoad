// Package transcript reads the stored conversation of an agent harness into
// blocks a reader can show.
//
// The first harness is Claude Code, whose sessions live as one .jsonl per
// session under ~/.claude/projects/<project>/<session-id>.jsonl. Each line is
// a JSON object; only a few of the types matter for reading a conversation
// (user, assistant, system) - the rest is bookkeeping the program writes for
// itself (api-request blobs, mode changes, title guesses, file-history
// snapshots) and is skipped.
//
// The blocks keep the shape the display needs later: a tool call carries its
// result, so a display can fold the result away and keep the call (folding is
// not built yet, but the data for it is here).
package transcript

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
)

// Kind is what a block is in the conversation.
type Kind int

const (
	// KindUser is what the person wrote.
	KindUser Kind = iota
	// KindAssistant is prose of the agent.
	KindAssistant
	// KindThinking is the reasoning of the agent, often empty.
	KindThinking
	// KindToolCall is one call of a tool; its result sits in Block.Result.
	KindToolCall
)

// KindName is the kind in a word, for tests and messages.
func (k Kind) Name() string {
	switch k {
	case KindUser:
		return "user"
	case KindAssistant:
		return "assistant"
	case KindThinking:
		return "thinking"
	case KindToolCall:
		return "tool"
	}
	return "unknown"
}

// Block is one piece of the conversation, in reading order.
type Block struct {
	Kind Kind
	Text string
	Time time.Time
	// Tool is the name of a tool call (Bash, Read, Edit ...).
	Tool string
	// ToolID pairs a call with its result.
	ToolID string
	// Result is the text the tool returned, empty when it never did.
	Result string
	// Failed is true when the tool reported an error.
	Failed bool
}

// Session is one stored conversation.
type Session struct {
	ID     string
	Title  string
	Cwd    string
	Branch string
	Start  time.Time
	Last   time.Time
	Blocks []Block
	// Skipped counts the lines that carried no readable content, so a caller
	// can say how much of the file was bookkeeping instead of guessing.
	Skipped int

	// results collects tool results until their call appears.
	results map[string]contentBlock
}

// entry is the part of a transcript line this package reads.
type entry struct {
	Type        string        `json:"type"`
	Subtype     string        `json:"subtype"`
	Timestamp   string        `json:"timestamp"`
	SessionID   string        `json:"sessionId"`
	Cwd         string        `json:"cwd"`
	GitBranch   string        `json:"gitBranch"`
	IsSidechain bool          `json:"isSidechain"`
	AiTitle     string        `json:"aiTitle"`
	Message     *entryMessage `json:"message"`
}

type entryMessage struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
}

// contentBlock is one block inside message.content. Only the fields that carry
// text are read; the rest of the line is bookkeeping.
type contentBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	Thinking  string          `json:"thinking"`
	Name      string          `json:"name"`
	ID        string          `json:"id"`
	ToolUseID string          `json:"tool_use_id"`
	IsError   bool            `json:"is_error"`
	Input     json.RawMessage `json:"input"`
	Content   json.RawMessage `json:"content"`
}

// Parse reads a Claude Code transcript. Lines that cannot be parsed are
// counted, not fatal: a half-written last line must not lose the session.
func Parse(r io.Reader) (*Session, error) {
	s := &Session{results: map[string]contentBlock{}}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 32*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var e entry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			s.Skipped++
			continue
		}
		if e.SessionID != "" && s.ID == "" {
			s.ID = e.SessionID
		}
		if e.Cwd != "" && s.Cwd == "" {
			s.Cwd = e.Cwd
		}
		if e.GitBranch != "" && s.Branch == "" {
			s.Branch = e.GitBranch
		}
		if e.AiTitle != "" {
			s.Title = e.AiTitle
		}
		switch e.Type {
		case "user", "assistant":
			if e.Message == nil || e.IsSidechain {
				s.Skipped++
				continue
			}
			s.readMessage(e)
		default:
			// system, attachment, api-request*, mode, ai-title, file-history*:
			// nothing the reader needs.
			s.Skipped++
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("reading the transcript: %w", err)
	}
	s.pairResults()
	return s, nil
}

// readMessage turns one message into blocks.
func (s *Session) readMessage(e entry) {
	when := parseTime(e.Timestamp)
	role := e.Message.Role
	content := e.Message.Content

	// A prompt can be a plain string.
	var plain string
	if json.Unmarshal(content, &plain) == nil {
		if t := strings.TrimSpace(plain); t != "" && !isNoise(t) {
			s.blocks(KindUser, t, when, "", "", 0)
		}
		return
	}

	var blocks []contentBlock
	if json.Unmarshal(content, &blocks) != nil {
		s.Skipped++
		return
	}
	for _, b := range blocks {
		switch b.Type {
		case "text":
			text := strings.TrimSpace(b.Text)
			switch {
			case text == "":
				s.Skipped++
			case isNoise(text):
				s.Skipped++
			case role == "user":
				s.blocks(KindUser, text, when, "", "", 0)
			default:
				s.blocks(KindAssistant, text, when, "", "", 0)
			}
		case "thinking":
			text := strings.TrimSpace(b.Thinking)
			if text == "" {
				s.Skipped++
				continue
			}
			s.blocks(KindThinking, text, when, "", "", 0)
		case "tool_use":
			s.blocks(KindToolCall, toolSummary(b), when, b.Name, b.ID, 0)
		case "tool_result":
			// The result belongs to the call above; remember it by id and
			// attach it in pairResults, in the same file order.
			s.pendingResult(b)
		default:
			s.Skipped++
		}
	}
}

// pendingResult stores the result of one call until pairResults hands it over.
func (s *Session) pendingResult(b contentBlock) {
	s.results[b.ToolUseID] = b
}

// pairResults hangs every collected result on its call.
func (s *Session) pairResults() {
	if len(s.results) == 0 {
		return
	}
	for i := range s.Blocks {
		b := &s.Blocks[i]
		if b.Kind != KindToolCall || b.ToolID == "" {
			continue
		}
		r, ok := s.results[b.ToolID]
		if !ok {
			continue
		}
		b.Result = resultText(r)
		b.Failed = r.IsError
	}
	s.results = nil
}

// resultText pulls the text out of a tool result, which is either a string or
// a list of content blocks.
func resultText(b contentBlock) string {
	var plain string
	if json.Unmarshal(b.Content, &plain) == nil {
		return strings.TrimRight(plain, "\n")
	}
	var blocks []contentBlock
	if json.Unmarshal(b.Content, &blocks) == nil {
		var parts []string
		for _, x := range blocks {
			if x.Type == "text" && strings.TrimSpace(x.Text) != "" {
				parts = append(parts, strings.TrimRight(x.Text, "\n"))
			}
		}
		return strings.Join(parts, "\n")
	}
	return ""
}

// toolSummary is the one line that names what a tool call was about. The full
// input is not shown: for reading, the command or the file is the fact.
func toolSummary(b contentBlock) string {
	var in map[string]any
	if json.Unmarshal(b.Input, &in) != nil {
		return b.Name
	}
	for _, key := range []string{"command", "file_path", "pattern", "query", "url", "description", "prompt"} {
		if v, ok := in[key]; ok {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				return clip(firstLine(s), 200)
			}
		}
	}
	return ""
}

// isNoise reports whether text is injected context rather than something a
// person or the agent said. Claude Code writes its reminders as XML-ish
// blocks inside ordinary text blocks.
func isNoise(text string) bool {
	t := strings.TrimSpace(text)
	return strings.HasPrefix(t, "<system-reminder>") ||
		strings.HasPrefix(t, "<command-name>") ||
		strings.HasPrefix(t, "<local-command-stdout>")
}

func parseTime(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// clip shortens s to at most n runes without cutting a rune in half.
func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "..."
}

// blocks appends one block and keeps the session's time window.
func (s *Session) blocks(k Kind, text string, when time.Time, tool, id string, _ int) {
	b := Block{Kind: k, Text: text, Time: when, Tool: tool, ToolID: id}
	s.Blocks = append(s.Blocks, b)
	if !when.IsZero() {
		if s.Start.IsZero() || when.Before(s.Start) {
			s.Start = when
		}
		if when.After(s.Last) {
			s.Last = when
		}
	}
}
