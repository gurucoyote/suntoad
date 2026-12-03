package transcript

// lait keeps its sessions in one SQLite database too, but in its own shape:
// messages carry ts (seconds) and a tool_use_id; the tool result is its own row
// with role tool, the call itself is not stored as text. Big results may live
// in ccr_blocks, reachable over tool_use_id. A reader of its own is therefore
// cheaper than bending the hermes one (checked against the real database,
// 2026-12-03: 457 user, 2391 assistant, 3373 tool rows).

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

const laitRows = `
SELECT id, role, COALESCE(content,'') AS content,
       COALESCE(tool_use_id,'') AS tool_use_id, ts
FROM messages
WHERE session_id = '%s'
ORDER BY id;`

// LaitRow is one message of a lait session.
type LaitRow struct {
	ID        int64  `json:"id"`
	Role      string `json:"role"`
	Content   string `json:"content"`
	ToolUseID string `json:"tool_use_id"`
	TS        int64  `json:"ts"`
}

// ParseLait reads one session out of a lait database.
func ParseLait(dbPath, sessionID string) (*Session, error) {
	if strings.Contains(sessionID, "'") {
		return nil, fmt.Errorf("lait: unerwartete Sitzungskennung %q", sessionID)
	}
	bin, err := exec.LookPath("sqlite3")
	if err != nil {
		return nil, fmt.Errorf("lait: sqlite3 fehlt im PATH")
	}
	out, err := exec.Command(bin, "-readonly", "-json", dbPath, fmt.Sprintf(laitRows, sessionID)).Output()
	if err != nil {
		return nil, fmt.Errorf("lait: %s: %w", dbPath, err)
	}
	s := &Session{ID: sessionID}
	if err := s.readLait(string(out)); err != nil {
		return nil, err
	}
	// The title is often empty in lait; the session row still gives us the time.
	meta := fmt.Sprintf(`SELECT COALESCE(title,'') AS title, COALESCE(created_at,0) AS created
FROM sessions WHERE id = '%s';`, sessionID)
	if mo, err := exec.Command(bin, "-readonly", "-json", dbPath, meta).Output(); err == nil {
		var rows []struct {
			Title   string `json:"title"`
			Created int64  `json:"created"`
		}
		if json.Unmarshal([]byte(strings.TrimSpace(string(mo))), &rows) == nil && len(rows) > 0 {
			s.Title = rows[0].Title
			if s.Start.IsZero() && rows[0].Created > 0 {
				s.Start = time.Unix(rows[0].Created, 0)
			}
		}
	}
	return s, nil
}

// isLaitBookkeeping drops the injections lait feeds itself: the memory block and
// the ACP backend preamble are not things a reader wants in the conversation.
func isLaitBookkeeping(text string) bool {
	t := strings.TrimSpace(text)
	return strings.HasPrefix(t, "<memory stand=") ||
		strings.HasPrefix(t, "You are being used as the active ACP agent backend")
}

func (s *Session) readLait(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var rows []LaitRow
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		return fmt.Errorf("lait: Sitzung nicht lesbar: %w", err)
	}
	for _, r := range rows {
		at := time.Time{}
		if r.TS > 0 {
			at = time.Unix(r.TS, 0)
		}
		text := strings.TrimSpace(r.Content)
		switch r.Role {
		case "user":
			if text == "" || isLaitBookkeeping(text) {
				continue
			}
			s.blocks(KindUser, text, at, "", "", 0)
		case "assistant":
			if text == "" {
				continue
			}
			s.blocks(KindAssistant, text, at, "", "", 0)
		case "tool":
			// The call is not stored as text; the result is what a reader can
			// see, so it becomes a tool block of its own.
			if text == "" {
				continue
			}
			s.blocks(KindToolCall, "", at, "", r.ToolUseID, 0)
			b := &s.Blocks[len(s.Blocks)-1]
			b.Result = text
			b.Failed = strings.HasPrefix(text, "TOOL_ERROR")
		}
	}
	return nil
}
