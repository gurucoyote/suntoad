// Package sessions lists stored conversations of agent harnesses and says what
// the last thing was in each one.
//
// A harness is a source: it names its sessions, where they live and how to find
// the end of the last answer. The picker in the browser knows nothing about a
// harness beyond this interface, so another one is a new source, not a new
// view (suntoad-ai-waehler).
package sessions

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Entry is one stored conversation as the picker shows it.
type Entry struct {
	Harness string
	ID      string
	Title   string
	Cwd     string
	Branch  string
	// LastText is what was said last, clipped - it identifies a session better
	// than its first prompt: a session often begins somewhere else than where
	// it ended up.
	LastText string
	Last     time.Time
	Path     string
	Size     int64
}

// Source is one harness that keeps sessions on disk.
type Source interface {
	// Name is what the picker prints: claude, hermes, lait.
	Name() string
	// List returns the sessions for cwd, newest first. all ignores cwd.
	List(cwd string, all bool) ([]Entry, error)
}

// New returns the source for a harness name.
func New(name string) (Source, error) {
	switch strings.ToLower(name) {
	case "", "claude":
		return Claude{}, nil
	case "hermes":
		return Hermes{}, nil
	case "lait":
		return Lait{}, nil
	}
	return nil, fmt.Errorf("unbekannte Harness %q (claude, hermes, lait)", name)
}

// Names lists what New accepts.
func Names() []string { return []string{"claude", "hermes", "lait"} }

// Claude reads ~/.claude/projects: one directory per working directory, one
// .jsonl per session.
type Claude struct{}

func (Claude) Name() string { return "claude" }

// root is where Claude Code keeps its projects. SUNTOAD_CLAUDE_DIR exists so a
// test does not have to touch the real one.
func (Claude) root() string {
	if d := os.Getenv("SUNTOAD_CLAUDE_DIR"); d != "" {
		return d
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".claude", "projects")
}

// ProjectDir is how Claude Code turns a path into a directory name:
// /home/martin/dpl_server_dmvc becomes -home-martin-dpl-server-dmvc.
func ProjectDir(cwd string) string {
	s := strings.ReplaceAll(cwd, string(filepath.Separator), "-")
	s = strings.ReplaceAll(s, "_", "-")
	s = strings.ReplaceAll(s, ".", "-")
	if !strings.HasPrefix(s, "-") {
		s = "-" + s
	}
	return s
}

func (c Claude) List(cwd string, all bool) ([]Entry, error) {
	root := c.root()
	if root == "" {
		return nil, fmt.Errorf("kein Home-Verzeichnis")
	}
	var dirs []string
	if all || cwd == "" {
		entries, err := os.ReadDir(root)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", root, err)
		}
		for _, e := range entries {
			if e.IsDir() {
				dirs = append(dirs, filepath.Join(root, e.Name()))
			}
		}
	} else {
		dirs = []string{filepath.Join(root, ProjectDir(cwd))}
	}
	var out []Entry
	for _, dir := range dirs {
		files, err := os.ReadDir(dir)
		if err != nil {
			if !all && os.IsNotExist(err) {
				return nil, nil
			}
			continue
		}
		for _, f := range files {
			if f.IsDir() || !strings.HasSuffix(f.Name(), ".jsonl") {
				continue
			}
			path := filepath.Join(dir, f.Name())
			info, err := f.Info()
			if err != nil {
				continue
			}
			e := Entry{
				Harness: "claude",
				ID:      strings.TrimSuffix(f.Name(), ".jsonl"),
				Path:    path,
				Last:    info.ModTime(),
				Size:    info.Size(),
			}
			readClaudeTail(&e, path, info.Size())
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Last.After(out[j].Last) })
	return out, nil
}

// tailBytes is how much of the end of a session is read to find its last
// answer. A session can be four megabytes; reading all of them for a list of
// thirty would make the picker wait seconds.
const tailBytes = 256 << 10

// readClaudeTail fills title, cwd and the last answer from the end of the file.
func readClaudeTail(e *Entry, path string, size int64) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	start := int64(0)
	if size > tailBytes {
		start = size - tailBytes
	}
	if _, err := f.Seek(start, io.SeekStart); err != nil {
		return
	}
	raw, err := io.ReadAll(f)
	if err != nil {
		return
	}
	lines := bytes.Split(raw, []byte("\n"))
	// The first line of a cut tail is half a line: drop it.
	if start > 0 && len(lines) > 0 {
		lines = lines[1:]
	}
	for i := len(lines) - 1; i >= 0; i-- {
		if len(lines[i]) == 0 {
			continue
		}
		var o struct {
			Type      string `json:"type"`
			Cwd       string `json:"cwd"`
			GitBranch string `json:"gitBranch"`
			AiTitle   string `json:"aiTitle"`
			Message   *struct {
				Role    string          `json:"role"`
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(lines[i], &o) != nil {
			continue
		}
		if e.Cwd == "" && o.Cwd != "" {
			e.Cwd = o.Cwd
		}
		if e.Branch == "" && o.GitBranch != "" {
			e.Branch = o.GitBranch
		}
		if e.Title == "" && o.AiTitle != "" {
			e.Title = o.AiTitle
		}
		if e.LastText == "" && o.Type == "assistant" && o.Message != nil {
			if t := firstTextBlock(o.Message.Content); t != "" {
				e.LastText = clip(t, 200)
			}
		}
		if e.LastText != "" && e.Cwd != "" {
			return
		}
	}
}

// firstTextBlock is the first readable text of a message; injected context is
// skipped, it is not something a session said.
func firstTextBlock(raw json.RawMessage) string {
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &blocks) != nil {
		var plain string
		if json.Unmarshal(raw, &plain) == nil {
			return strings.TrimSpace(plain)
		}
		return ""
	}
	for _, b := range blocks {
		if b.Type != "text" {
			continue
		}
		t := strings.TrimSpace(b.Text)
		if t == "" || strings.HasPrefix(t, "<system-reminder>") {
			continue
		}
		return t
	}
	return ""
}

// Hermes reads ~/.hermes/state.db. Go has no SQLite driver here, so the rows
// come from the sqlite3 program; without it the source says so instead of
// pretending there are no sessions.
type Hermes struct{ Path string }

func (Hermes) Name() string { return "hermes" }

func (h Hermes) db() string {
	if h.Path != "" {
		return h.Path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".hermes", "state.db")
}

const hermesQuery = `
SELECT s.id, COALESCE(s.title,''), COALESCE(s.cwd,''), COALESCE(s.git_branch,''),
       COALESCE(s.last_activity_at, s.started_at),
       COALESCE((SELECT m.content FROM messages m
                 WHERE m.session_id = s.id AND m.role = 'assistant'
                 ORDER BY m.id DESC LIMIT 1), '')
FROM sessions s
ORDER BY COALESCE(s.last_activity_at, s.started_at) DESC
LIMIT 50;`

func (h Hermes) List(cwd string, all bool) ([]Entry, error) {
	bin, err := exec.LookPath("sqlite3")
	if err != nil {
		return nil, fmt.Errorf("hermes: sqlite3 fehlt im PATH, die Sitzungen liegen in %s", h.db())
	}
	if _, err := os.Stat(h.db()); err != nil {
		return nil, fmt.Errorf("hermes: %s nicht gefunden", h.db())
	}
	cmd := exec.Command(bin, "-readonly", "-separator", "\x1f", h.db(), hermesQuery)
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("hermes: %s: %w", h.db(), err)
	}
	var entries []Entry
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line == "" {
			continue
		}
		f := strings.Split(line, "\x1f")
		if len(f) < 6 {
			continue
		}
		e := Entry{Harness: "hermes", ID: f[0], Title: f[1], Cwd: f[2], Branch: f[3]}
		if secs, perr := parseFloat(f[4]); perr == nil {
			e.Last = time.Unix(int64(secs), 0)
		}
		e.LastText = clip(contentText(f[5]), 200)
		if !all && cwd != "" && e.Cwd != cwd {
			continue
		}
		entries = append(entries, e)
	}
	return entries, nil
}

// Lait reads the session database lait keeps under its data directory.
type Lait struct{ Path string }

func (Lait) Name() string { return "lait" }

func (l Lait) db() string {
	if l.Path != "" {
		return l.Path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".local", "share", "lait", "sessions.db")
}

const laitQuery = `
SELECT s.id, COALESCE(s.title,''), '',
       COALESCE(s.created_at, 0),
       COALESCE((SELECT m.content FROM messages m
                 WHERE m.session_id = s.id AND m.role = 'assistant'
                 ORDER BY m.id DESC LIMIT 1), '')
FROM sessions s
ORDER BY s.created_at DESC
LIMIT 50;`

func (l Lait) List(cwd string, all bool) ([]Entry, error) {
	bin, err := exec.LookPath("sqlite3")
	if err != nil {
		return nil, fmt.Errorf("lait: sqlite3 fehlt im PATH, die Sitzungen liegen in %s", l.db())
	}
	if _, err := os.Stat(l.db()); err != nil {
		return nil, fmt.Errorf("lait: %s nicht gefunden", l.db())
	}
	cmd := exec.Command(bin, "-readonly", "-separator", "\x1f", l.db(), laitQuery)
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("lait: %s: %w", l.db(), err)
	}
	var entries []Entry
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line == "" {
			continue
		}
		f := strings.Split(line, "\x1f")
		if len(f) < 5 {
			continue
		}
		e := Entry{Harness: "lait", ID: f[0], Title: f[1], Cwd: f[2]}
		if secs, perr := parseFloat(f[3]); perr == nil && secs > 0 {
			if secs > 1e12 {
				secs /= 1000
			}
			e.Last = time.Unix(int64(secs), 0)
		}
		e.LastText = clip(contentText(f[4]), 200)
		entries = append(entries, e)
	}
	return entries, nil
}

// contentText is the readable part of a stored message: it is either plain
// text or JSON, and JSON is not something a picker should show.
func contentText(s string) string {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "{") && !strings.HasPrefix(s, "[") {
		return s
	}
	return firstTextBlock(json.RawMessage(s))
}

func parseFloat(s string) (float64, error) {
	var f float64
	_, err := fmt.Sscanf(strings.TrimSpace(s), "%g", &f)
	return f, err
}

func clip(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n]) + "..."
}
