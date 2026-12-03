package transcript

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// The second harness is hermes, whose sessions live in one SQLite database
// (~/.hermes/state.db). Different shape, same conversation: a row per message
// with role user, assistant or tool; a tool call hangs off the assistant row in
// tool_calls, its answer is the row with role tool and the matching
// tool_call_id. Reading it needs no knowledge of the layout because the rows
// already come in order.

// hermesRows asks for one session's messages. The answer is read as JSON,
// because message text carries newlines and quotes of every kind: a separator
// of our own choosing would break on them (measured on a real session with
// 1426 rows).
const hermesRows = `
SELECT id, role, COALESCE(content,'') AS content, COALESCE(tool_calls,'') AS tool_calls,
       COALESCE(tool_call_id,'') AS tool_call_id, COALESCE(reasoning,'') AS reasoning,
       timestamp
FROM messages
WHERE session_id = '%s'
ORDER BY id;`

// ParseHermes reads one session out of a hermes database.
func ParseHermes(dbPath, sessionID string) (*Session, error) {
	if strings.Contains(sessionID, "'") {
		return nil, fmt.Errorf("hermes: unerwartete Sitzungskennung %q", sessionID)
	}
	bin, err := exec.LookPath("sqlite3")
	if err != nil {
		return nil, fmt.Errorf("hermes: sqlite3 fehlt im PATH")
	}
	q := fmt.Sprintf(hermesRows, sessionID)
	out, err := exec.Command(bin, "-readonly", "-json", dbPath, q).Output()
	if err != nil {
		return nil, fmt.Errorf("hermes: %s: %w", dbPath, err)
	}
	s := &Session{ID: sessionID}
	if err := s.readHermes(string(out)); err != nil {
		return nil, err
	}
	if t, err := hermesMeta(bin, dbPath, sessionID); err == nil {
		s.Title, s.Cwd, s.Branch = t.Title, t.Cwd, t.Branch
	}
	return s, nil
}

type hermesMetaRow struct {
	Title  string `json:"title"`
	Cwd    string `json:"cwd"`
	Branch string `json:"branch"`
}

func hermesMeta(bin, dbPath, sessionID string) (hermesMetaRow, error) {
	q := fmt.Sprintf(`
SELECT COALESCE(title,'') AS title, COALESCE(cwd,'') AS cwd, COALESCE(git_branch,'') AS branch
FROM sessions WHERE id = '%s';`, sessionID)
	out, err := exec.Command(bin, "-readonly", "-json", dbPath, q).Output()
	if err != nil {
		return hermesMetaRow{}, err
	}
	var rows []hermesMetaRow
	if err := json.Unmarshal([]byte(strings.TrimSpace(string(out))), &rows); err != nil || len(rows) == 0 {
		return hermesMetaRow{}, fmt.Errorf("hermes: keine Sitzungszeile")
	}
	return rows[0], nil
}

// HermesRow is one message of a hermes session as the database holds it.
type HermesRow struct {
	ID         int64   `json:"id"`
	Role       string  `json:"role"`
	Content    string  `json:"content"`
	ToolCalls  string  `json:"tool_calls"`
	ToolCallID string  `json:"tool_call_id"`
	Reasoning  string  `json:"reasoning"`
	Timestamp  float64 `json:"timestamp"`
}

// readHermes turns the rows into blocks. A tool result is attached to the call
// it answers; a call without an answer keeps an empty result, which the display
// already folds as "did not return".
func (s *Session) readHermes(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var rows []HermesRow
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		return fmt.Errorf("hermes: Sitzung nicht lesbar: %w", err)
	}
	calls := map[string]*Block{}
	for _, r := range rows {
		at := unixTime(r.Timestamp)
		switch r.Role {
		case "user":
			if t := strings.TrimSpace(r.Content); t != "" {
				s.blocks(KindUser, t, at, "", "", 0)
			}
		case "assistant":
			if t := strings.TrimSpace(r.Reasoning); t != "" {
				s.blocks(KindThinking, t, at, "", "", 0)
			}
			if t := strings.TrimSpace(r.Content); t != "" {
				s.blocks(KindAssistant, t, at, "", "", 0)
			}
			for _, c := range hermesCalls(r.ToolCalls) {
				s.blocks(KindToolCall, c.args, at, c.name, c.id, 0)
				if c.id != "" {
					calls[c.id] = &s.Blocks[len(s.Blocks)-1]
				}
			}
		case "tool":
			text := strings.TrimSpace(r.Content)
			if b, ok := calls[r.ToolCallID]; ok {
				b.Result = text
			} else if text != "" {
				s.blocks(KindToolCall, "", at, "", "", 0)
				s.Blocks[len(s.Blocks)-1].Result = text
			}
		}
	}
	return nil
}

type hermesCall struct{ id, name, args string }

// hermesCalls reads the OpenAI-shaped calls hermes stores: one object per call
// with an id and function.name/arguments (arguments is a JSON string).
func hermesCalls(raw string) []hermesCall {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return nil
	}
	var list []struct {
		ID       string `json:"id"`
		Function struct {
			Name      string `json:"name"`
			Arguments string `json:"arguments"`
		} `json:"function"`
	}
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return nil
	}
	out := make([]hermesCall, 0, len(list))
	for _, c := range list {
		out = append(out, hermesCall{id: c.ID, name: c.Function.Name, args: c.Function.Arguments})
	}
	return out
}

func unixTime(f float64) time.Time {
	if f <= 0 {
		return time.Time{}
	}
	return time.Unix(int64(f), 0)
}
