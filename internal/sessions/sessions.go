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
	"strconv"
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
	// Open says the harness never recorded an end for this session, so somebody
	// may still be working in it. OpenKnown separates "ended" from "this
	// harness does not say" - Claude Code keeps no end marker at all.
	Open      bool
	OpenKnown bool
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
type Claude struct {
	// Dest is an ssh destination (martin@localhost) when the sessions live on
	// another machine; empty means this one.
	Dest string
}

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
	if c.Dest != "" {
		return c.listRemote(cwd, all)
	}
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
	parseTail(e, raw, start > 0)
}

// parseTail reads title, cwd, branch and the last answer out of the end of a
// session file. cut says the first line is half a line and must be dropped.
func parseTail(e *Entry, raw []byte, cut bool) {
	lines := bytes.Split(raw, []byte("\n"))
	if cut && len(lines) > 0 {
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
                 ORDER BY m.id DESC LIMIT 1), ''),
       CASE WHEN s.ended_at IS NULL OR s.ended_at = 0 THEN 1 ELSE 0 END
FROM sessions s
%s
ORDER BY COALESCE(s.last_activity_at, s.started_at) DESC
LIMIT 50;`

func (h Hermes) List(cwd string, all bool) ([]Entry, error) {
	bin, err := exec.LookPath("sqlite3")
	if err != nil {
		return nil, fmt.Errorf("hermes: sqlite3 is missing in PATH, the sessions are in %s", h.db())
	}
	if _, err := os.Stat(h.db()); err != nil {
		return nil, fmt.Errorf("hermes: %s nicht gefunden", h.db())
	}
	// The directory filter belongs in the query: filtering the newest 50 rows
	// afterwards leaves nothing for an older project (found 2026-12-03, when
	// /root/messenger had no sessions left in that window).
	where := ""
	if !all && cwd != "" {
		where = "WHERE s.cwd = " + sqlString(cwd)
	}
	q := strings.Replace(hermesQuery, "%s", where, 1)
	cmd := exec.Command(bin, "-readonly", "-separator", "\x1f", h.db(), q)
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
		e := Entry{Harness: "hermes", ID: f[0], Title: f[1], Cwd: f[2], Branch: f[3], OpenKnown: true}
		e.Open = len(f) > 6 && strings.TrimSpace(f[6]) == "1"
		if secs, perr := parseFloat(f[4]); perr == nil {
			e.Last = time.Unix(int64(secs), 0)
		}
		e.LastText = clip(contentText(f[5]), 200)
		entries = append(entries, e)
	}
	return entries, nil
}

// Lait reads the session database lait keeps under its data directory.
type Lait struct{ Path string }

func (Lait) Name() string { return "lait" }

// db finds lait's session database the way lait itself resolves it: LAIT_HOME
// first, then the user config directory (lait keeps its data under
// <base>/data/state/search.db), then the old fallback. Guessing one path was
// wrong before: ~/.local/share/lait/sessions.db never existed here.
func (l Lait) db() string {
	if l.Path != "" {
		return l.Path
	}
	var cands []string
	if dir := strings.TrimSpace(os.Getenv("LAIT_HOME")); dir != "" {
		cands = append(cands, filepath.Join(dir, "data", "state", "search.db"))
	}
	if cfg, err := os.UserConfigDir(); err == nil {
		cands = append(cands, filepath.Join(cfg, "lait", "data", "state", "search.db"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		cands = append(cands,
			filepath.Join(home, ".lait", "data", "state", "search.db"),
			filepath.Join(home, ".config", "lait", "data", "state", "search.db"),
			filepath.Join(home, ".local", "share", "lait", "sessions.db"),
		)
	}
	for _, c := range cands {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	if len(cands) > 0 {
		return cands[0]
	}
	return ""
}

// LaitDB is lait's session database, for the transcript reader.
func LaitDB() string {
	return Lait{}.db()
}

const laitQuery = `
SELECT s.id AS id, COALESCE(s.title,'') AS title, '' AS cwd,
       COALESCE((SELECT MAX(m.ts) FROM messages m WHERE m.session_id = s.id), s.created_at) AS last,
       COALESCE((SELECT m.content FROM messages m
                 WHERE m.session_id = s.id AND length(trim(m.content)) > 0
                   AND m.role IN ('user','assistant')
                 ORDER BY m.id DESC LIMIT 1), '') AS last_text,
       COALESCE((SELECT CASE WHEN COUNT(m2.id) = 0 THEN 1 ELSE 0 END FROM messages m2
                 WHERE m2.session_id = s.id), 1) AS is_empty
FROM sessions s
ORDER BY 4 DESC
LIMIT 50;`

func (l Lait) List(cwd string, all bool) ([]Entry, error) {
	bin, err := exec.LookPath("sqlite3")
	if err != nil {
		return nil, fmt.Errorf("lait: sqlite3 is missing in PATH, the sessions are in %s", l.db())
	}
	if _, err := os.Stat(l.db()); err != nil {
		return nil, fmt.Errorf("lait: %s nicht gefunden", l.db())
	}
	out, err := exec.Command(bin, "-readonly", "-json", l.db(), laitQuery).Output()
	if err != nil {
		return nil, fmt.Errorf("lait: %s: %w", l.db(), err)
	}
	// JSON because a message is a paragraph, not a line.
	var rows []struct {
		ID       string  `json:"id"`
		Title    string  `json:"title"`
		Cwd      string  `json:"cwd"`
		Last     float64 `json:"last"`
		LastText string  `json:"last_text"`
		Empty    int     `json:"is_empty"`
	}
	raw := strings.TrimSpace(string(out))
	if raw == "" {
		return nil, nil
	}
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		return nil, fmt.Errorf("lait: %s: %w", l.db(), err)
	}
	var entries []Entry
	for _, r := range rows {
		e := Entry{Harness: "lait", ID: r.ID, Title: r.Title, Cwd: r.Cwd, OpenKnown: true, Open: r.Empty == 0}
		if r.Last > 0 {
			secs := r.Last
			if secs > 1e12 {
				secs /= 1000
			}
			e.Last = time.Unix(int64(secs), 0)
		}
		e.LastText = clip(contentText(r.LastText), 200)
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

// NewRemote returns a source for sessions that live on another machine, reached
// over ssh. For Claude that is the only way: the dayjob account keeps its
// sessions in its own home, and st runs here.
func NewRemote(name, dest string) (Source, error) {
	if dest == "" {
		return New(name)
	}
	switch strings.ToLower(name) {
	case "", "claude":
		return Claude{Dest: dest}, nil
	}
	return nil, fmt.Errorf("%s auf einer anderen Maschine: das Lesen fehlt noch", name)
}

// sshOpts share one connection: a list reads a directory and then up to thirty
// files, and a new handshake per file would make the picker crawl.
func sshOpts() []string {
	return []string{
		"-T", "-o", "BatchMode=yes",
		"-o", "ControlMaster=auto",
		"-o", "ControlPath=/tmp/suntoad-ssh-%C",
		"-o", "ControlPersist=120",
	}
}

// run executes a shell snippet on the other side and returns its output.
func (c Claude) run(script string) (string, error) {
	argv := append(sshOpts(), c.Dest, "bash -lc "+shQuote(script))
	out, err := exec.Command("ssh", argv...).Output()
	if err != nil {
		return "", fmt.Errorf("%s: %w", c.Dest, err)
	}
	return string(out), nil
}

// shQuote makes a string safe as one shell word.
func shQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// listRemote lists the sessions in the other machine's ~/.claude/projects.
// When the directory for cwd is not there - the other machine has its own paths -
// it lists everything rather than claim there is nothing.
func (c Claude) listRemote(cwd string, all bool) ([]Entry, error) {
	const root = `$HOME/.claude/projects`
	if !all && cwd != "" {
		entries, err := c.dump(root + "/" + ProjectDir(cwd))
		if err == nil && len(entries) > 0 {
			sort.Slice(entries, func(i, j int) bool { return entries[i].Last.After(entries[j].Last) })
			return entries, nil
		}
	}
	out, err := c.run("ls -d " + root + "/*/ 2>/dev/null")
	if err != nil {
		return nil, err
	}
	var dirs []string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSuffix(strings.TrimSpace(line), "/")
		if line != "" {
			dirs = append(dirs, line)
		}
	}
	if len(dirs) > 15 {
		dirs = dirs[:15]
	}
	var entries []Entry
	for _, dir := range dirs {
		got, err := c.dump(dir)
		if err != nil {
			continue
		}
		entries = append(entries, got...)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Last.After(entries[j].Last) })
	return entries, nil
}

// dump reads one project directory in a single ssh call: a header line per file
// with its size and time, then the end of the file. One round trip instead of
// thirty.
func (c Claude) dump(dir string) ([]Entry, error) {
	script := "cd " + shQuote(dir) + " || exit 3\n" +
		"ls -t *.jsonl 2>/dev/null | head -30 | while read -r f; do\n" +
		"  printf '@@F %s %s %s\\n' \"$f\" \"$(stat -c %s -- \"$f\")\" \"$(stat -c %Y -- \"$f\")\"\n" +
		"  tail -c " + fmt.Sprint(tailBytes) + " -- \"$f\"\n" +
		"  printf '\\n'\n" +
		"done"
	out, err := c.run(script)
	if err != nil {
		return nil, err
	}
	return parseDump(out, dir), nil
}

// dumpMarker starts the header line of one file in a dump.
const dumpMarker = "@@F "

// parseDump splits a dump into entries. The tail of a session is JSON lines, so
// a line starting with the marker is a header; everything else belongs to the
// file above it.
func parseDump(dump, dir string) []Entry {
	var out []Entry
	var cur *Entry
	var body bytes.Buffer
	flush := func() {
		if cur == nil {
			return
		}
		parseTail(cur, body.Bytes(), true)
		out = append(out, *cur)
		body.Reset()
		cur = nil
	}
	for _, line := range strings.Split(dump, "\n") {
		if strings.HasPrefix(line, dumpMarker) {
			flush()
			fields := strings.Fields(strings.TrimPrefix(line, dumpMarker))
			if len(fields) < 3 {
				continue
			}
			size, _ := strconv.ParseInt(fields[1], 10, 64)
			sec, _ := strconv.ParseInt(fields[2], 10, 64)
			cur = &Entry{
				Harness: "claude",
				ID:      strings.TrimSuffix(fields[0], ".jsonl"),
				Path:    dir + "/" + fields[0],
				Size:    size,
				Last:    time.Unix(sec, 0),
			}
			continue
		}
		if cur != nil {
			body.WriteString(line)
			body.WriteByte('\n')
		}
	}
	flush()
	return out
}

// RemoteRead returns a file from the other machine, cut at max bytes. A session
// can be four megabytes and this is a screen, not an archive.
func RemoteRead(dest, path string, max int64) ([]byte, error) {
	script := fmt.Sprintf("head -c %d -- %s", max, shQuote(path))
	argv := append(sshOpts(), dest, "bash -lc "+shQuote(script))
	out, err := exec.Command("ssh", argv...).Output()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", dest, err)
	}
	return out, nil
}

// HermesDB is where hermes keeps its sessions; the transcript reader needs the
// path, and two places guessing it would drift apart.
func HermesDB() string {
	return Hermes{}.db()
}

// sqlString quotes a value for the queries above, which are built as text
// because sqlite3 is called as a program.
func sqlString(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}
