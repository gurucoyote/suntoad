package viewer

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/term"

	uiwidth "github.com/gurucoyote/suntoad/internal/ui/width"
)

type SelMode int

const (
	SelNone SelMode = iota
	SelChar
	SelLine
)

type Viewer struct {
	Lines           [][]rune
	CursorRow       int
	CursorCol       int
	TopRow          int
	LeftCol         int
	SelectMode      SelMode
	SelectAnchorRow int
	SelectAnchorCol int
	Status          string
	StatusLine      string
	StatusLineDirty bool
	// ReservedRows are the rows at the bottom that the caller draws itself -
	// the input line, which grows to several rows. The page must leave them
	// alone: writing them from both sides makes tcell see every cell as changed
	// and write the whole input again after each keystroke, so a screenreader
	// reads it from the first character (Martin, 04.12.; same in lait).
	ReservedRows   int
	Messages       []string
	LastSearch     string
	LastDir        int
	LastSearchMode SearchMode
	BaseURL        string
	BasePath       string
	Document       *Document
	EditingFile    string
	EditingDirty   bool
}

const messageHistoryLimit = 50

func (v *Viewer) SetStatus(msg string) {
	if v == nil {
		return
	}
	v.Status = msg
	if msg != "" {
		v.appendMessage(msg)
	}
}

func (v *Viewer) ClearStatus() {
	if v == nil {
		return
	}
	v.Status = ""
}

func (v *Viewer) ClearStatusOnInteraction() {
	if v == nil {
		return
	}
	if v.Status != "" {
		v.Status = ""
	}
}

func (v *Viewer) MarkStatusLineDirty() {
	if v == nil {
		return
	}
	v.StatusLineDirty = true
}

func (v *Viewer) MessagesSnapshot() []string {
	if v == nil || len(v.Messages) == 0 {
		return nil
	}
	out := make([]string, len(v.Messages))
	copy(out, v.Messages)
	return out
}

func (v *Viewer) PositionStatus(width int) string {
	snippet := v.currentLineSnippet(width)
	return fmt.Sprintf("L%d/%d C%d: %s", v.CursorRow+1, max(1, len(v.Lines)), v.CursorCol+1, snippet)
}

func (v *Viewer) SelectionStatus() string {
	if v.SelectMode == SelNone {
		return ""
	}
	sr, sc, er, ec, ok := v.SelectionRange()
	if !ok {
		return ""
	}
	if v.SelectMode == SelLine {
		return fmt.Sprintf("VISUAL LINE %d-%d", sr+1, er+1)
	}
	// SelChar
	if sr == er {
		return fmt.Sprintf("VISUAL %d:%d-%d:%d", sr+1, sc+1, er+1, ec+1)
	}
	return fmt.Sprintf("VISUAL %d:%d-%d:%d", sr+1, sc+1, er+1, ec+1)
}

func (v *Viewer) statusLineText(width int) string {
	if v.StatusLineDirty {
		v.StatusLine = v.PositionStatus(width)
		v.StatusLineDirty = false
	}
	if v.EditingFile != "" {
		s := "EDITING " + v.EditingFile
		if v.EditingDirty {
			s += " (modified)"
		}
		return s
	}
	if v.Status != "" {
		return v.Status
	}
	if v.SelectMode != SelNone {
		if s := v.SelectionStatus(); s != "" {
			return s
		}
	}
	return v.StatusLine
}

func (v *Viewer) appendMessage(msg string) {
	if msg == "" {
		return
	}
	v.Messages = append(v.Messages, msg)
	if len(v.Messages) > messageHistoryLimit {
		excess := len(v.Messages) - messageHistoryLimit
		v.Messages = append([]string{}, v.Messages[excess:]...)
	}
}

type SearchMode int

const (
	SearchLiteral SearchMode = iota
	SearchRegex
	SearchFuzzy
)

var (
	urlPattern      = regexp.MustCompile(`https?://[^\s\]\[\)\}\>\"']+`)
	mdInlinePattern = regexp.MustCompile(`\[[^\]]+\]\(([^)\s]+)\)`)
	mdRefPattern    = regexp.MustCompile(`^\s*\[[^\]]+\]:\s*(\S+)`)
	mdAnglePattern  = regexp.MustCompile(`<\s*([^\s>]+)\s*>`)
)

func LoadLines(path string) ([][]rune, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	parts := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	lines := make([][]rune, len(parts))
	for i, line := range parts {
		lines[i] = []rune(line)
	}
	return lines, nil
}

func (v *Viewer) EnsureBounds() {
	if v.CursorRow < 0 {
		v.CursorRow = 0
	}
	if v.CursorRow >= len(v.Lines) {
		v.CursorRow = len(v.Lines) - 1
	}
	if v.CursorRow < 0 {
		v.CursorRow = 0
	}
	lineLen := v.lineLen(v.CursorRow)
	if v.CursorCol < 0 {
		v.CursorCol = 0
	}
	if v.CursorCol > lineLen {
		v.CursorCol = lineLen
	}
	if v.TopRow < 0 {
		v.TopRow = 0
	}
	if v.LeftCol < 0 {
		v.LeftCol = 0
	}
}

func (v *Viewer) MoveLeft() {
	if v.CursorCol > 0 {
		v.CursorCol--
		return
	}
	if v.CursorRow > 0 {
		v.CursorRow--
		v.CursorCol = v.lineLen(v.CursorRow)
	}
}

func (v *Viewer) MoveRight() {
	if v.CursorRow < 0 || v.CursorRow >= len(v.Lines) {
		return
	}
	lineLen := v.lineLen(v.CursorRow)
	if v.CursorCol < lineLen {
		v.CursorCol++
		return
	}
	if v.CursorRow < len(v.Lines)-1 {
		v.CursorRow++
		v.CursorCol = 0
	}
}

func (v *Viewer) MoveUp() {
	if v.CursorRow > 0 {
		v.CursorRow--
		v.CursorCol = min(v.CursorCol, v.lineLen(v.CursorRow))
	}
}

func (v *Viewer) MoveDown() {
	if v.CursorRow < len(v.Lines)-1 {
		v.CursorRow++
		v.CursorCol = min(v.CursorCol, v.lineLen(v.CursorRow))
	}
}

func (v *Viewer) MoveLineStart() {
	if v.CursorRow < 0 || v.CursorRow >= len(v.Lines) {
		return
	}
	v.CursorCol = 0
}

func (v *Viewer) MoveLineEnd() {
	if v.CursorRow < 0 || v.CursorRow >= len(v.Lines) {
		return
	}
	v.CursorCol = v.lineLen(v.CursorRow)
}

func (v *Viewer) BeginSelection(mode SelMode) {
	v.SelectMode = mode
	v.SelectAnchorRow = v.CursorRow
	v.SelectAnchorCol = v.CursorCol
}

func (v *Viewer) ClearSelection() {
	v.SelectMode = SelNone
}

func (v *Viewer) ToggleLineSelection() {
	if v.SelectMode == SelLine {
		v.SelectMode = SelNone
		return
	}
	v.BeginSelection(SelLine)
}

func (v *Viewer) SelectedLineRange() (int, int, bool) {
	if v.SelectMode == SelNone {
		return 0, 0, false
	}
	start := v.SelectAnchorRow
	end := v.CursorRow
	if start > end {
		start, end = end, start
	}
	if start < 0 {
		start = 0
	}
	if end >= len(v.Lines) {
		end = len(v.Lines) - 1
	}
	return start, end, true
}

// SelectionRange returns normalized (startRow, startCol, endRow, endCol, ok)
// for the current character-level selection (anchor → cursor).
// SelNone → ok=false.  SelChar and SelLine are treated as continuous text.
// Row bounds are clamped to [0, len(Lines)-1]; column bounds are clamped to line length.
// Empty Lines → ok=false.
func (v *Viewer) SelectionRange() (sr, sc, er, ec int, ok bool) {
	if v.SelectMode == SelNone {
		return 0, 0, 0, 0, false
	}
	if len(v.Lines) == 0 {
		return 0, 0, 0, 0, false
	}

	anchorRow := v.SelectAnchorRow
	anchorCol := v.SelectAnchorCol
	cursorRow := v.CursorRow
	cursorCol := v.CursorCol

	// Clamp rows to valid range.
	nLines := len(v.Lines)
	if anchorRow < 0 {
		anchorRow = 0
	}
	if anchorRow >= nLines {
		anchorRow = nLines - 1
	}
	if cursorRow < 0 {
		cursorRow = 0
	}
	if cursorRow >= nLines {
		cursorRow = nLines - 1
	}

	// Normalize: start = min row (ties broken by min col).
	if cursorRow < anchorRow || (cursorRow == anchorRow && cursorCol < anchorCol) {
		sr, sc = cursorRow, cursorCol
		er, ec = anchorRow, anchorCol
	} else {
		sr, sc = anchorRow, anchorCol
		er, ec = cursorRow, cursorCol
	}

	// Clamp columns to line lengths.
	if sc > v.lineLen(sr) {
		sc = v.lineLen(sr)
	}
	if ec > v.lineLen(er) {
		ec = v.lineLen(er)
	}

	return sr, sc, er, ec, true
}

// cellInSelection reports whether the display cell (row,col) is inside the
// active selection. SelLine highlights whole rows; SelChar highlights the
// exact [sc,ec) column range on the first/last/middle rows.
func (v *Viewer) cellInSelection(row, col int) bool {
	sr, sc, er, ec, ok := v.SelectionRange()
	if !ok || row < sr || row > er {
		return false
	}
	if v.SelectMode == SelLine {
		return true // whole row
	}
	// SelChar
	if row == sr && row == er {
		return col >= sc && col < ec
	}
	if row == sr {
		return col >= sc
	}
	if row == er {
		return col < ec
	}
	return true
}

// SelectionText returns the selected text as a string.
// For PostProcess documents this extracts from display lines (v.Lines),
// i.e. "what the user sees" rather than the pre-wrap source.
func (v *Viewer) SelectionText() string {
	sr, sc, er, ec, ok := v.SelectionRange()
	if !ok {
		return ""
	}

	// SelLine: all selected rows are full lines, regardless of columns.
	if v.SelectMode == SelLine {
		sc = 0
	}

	if sr == er {
		// Single row: substring [sc, ec).
		line := v.Lines[sr]
		ll := len(line)
		if v.SelectMode == SelLine {
			ec = ll
		}
		if sc >= ll {
			return ""
		}
		ec = min(ec, ll)
		return string(line[sc:ec])
	}

	// Multi-row: first row partial, middle rows full, last row partial.
	parts := make([]string, 0, er-sr+1)

	// First row: from sc to end
	firstLine := v.Lines[sr]
	firstLen := len(firstLine)
	if sc < firstLen {
		parts = append(parts, string(firstLine[sc:]))
	} else {
		parts = append(parts, "")
	}

	// Middle rows: full lines
	for r := sr + 1; r < er; r++ {
		parts = append(parts, string(v.Lines[r]))
	}

	// Last row: from start to ec
	lastLine := v.Lines[er]
	lastLen := len(lastLine)
	lastEc := ec
	if v.SelectMode == SelLine {
		lastEc = lastLen
	}
	lastEc = min(lastEc, lastLen)
	if lastEc > 0 {
		parts = append(parts, string(lastLine[:lastEc]))
	} else {
		parts = append(parts, "")
	}

	return strings.Join(parts, "\n")
}

func (v *Viewer) MoveTop() {
	v.CursorRow = 0
	v.CursorCol = min(v.CursorCol, v.lineLen(v.CursorRow))
}

func (v *Viewer) MoveBottom() {
	if len(v.Lines) == 0 {
		v.CursorRow = 0
		v.CursorCol = 0
		return
	}
	v.CursorRow = len(v.Lines) - 1
	v.CursorCol = min(v.CursorCol, v.lineLen(v.CursorRow))
}

func (v *Viewer) Activate() {
	if v.CursorRow < 0 || v.CursorRow >= len(v.Lines) {
		v.ClearStatus()
		return
	}
	line := strings.TrimSpace(string(v.Lines[v.CursorRow]))
	if line == "" {
		v.SetStatus(fmt.Sprintf("Words: 0 (line %d)", v.CursorRow+1))
		return
	}
	count := len(strings.Fields(line))
	v.SetStatus(fmt.Sprintf("Words: %d (line %d)", count, v.CursorRow+1))
}

func (v *Viewer) CurrentLineText() string {
	if v.CursorRow < 0 || v.CursorRow >= len(v.Lines) {
		return ""
	}
	return string(v.Lines[v.CursorRow])
}

func ExtractURL(line string) string {
	if line == "" {
		return ""
	}
	if m := mdInlinePattern.FindStringSubmatch(line); len(m) > 1 {
		if isHTTPURL(m[1]) {
			return cleanURL(m[1])
		}
	}
	if m := mdRefPattern.FindStringSubmatch(line); len(m) > 1 {
		if isHTTPURL(m[1]) {
			return cleanURL(m[1])
		}
	}
	if m := mdAnglePattern.FindStringSubmatch(line); len(m) > 1 {
		if isHTTPURL(m[1]) {
			return cleanURL(m[1])
		}
	}
	if idx := urlPattern.FindStringIndex(line); idx != nil {
		match := line[idx[0]:idx[1]]
		match = extendBalancedParens(match, line[idx[1]:])
		return cleanURL(match)
	}
	return ""
}

func ExtractLinkTarget(line string) string {
	if line == "" {
		return ""
	}
	if m := mdInlinePattern.FindStringSubmatch(line); len(m) > 1 {
		return cleanURL(m[1])
	}
	if m := mdRefPattern.FindStringSubmatch(line); len(m) > 1 {
		return cleanURL(m[1])
	}
	if m := mdAnglePattern.FindStringSubmatch(line); len(m) > 1 {
		return cleanURL(m[1])
	}
	return ""
}

func cleanURL(raw string) string {
	if raw == "" {
		return ""
	}
	trimmed := strings.TrimSpace(raw)
	// Remove trailing punctuation that often follows URLs in markdown.
	for {
		last := trimmed
		trimmed = strings.TrimRight(trimmed, ",.;:]>}\"'")
		if strings.HasSuffix(trimmed, ")") {
			open := strings.Count(trimmed, "(")
			close := strings.Count(trimmed, ")")
			for close > open && strings.HasSuffix(trimmed, ")") {
				trimmed = strings.TrimRight(trimmed, ")")
				open = strings.Count(trimmed, "(")
				close = strings.Count(trimmed, ")")
			}
		}
		if trimmed == last {
			break
		}
	}
	return trimmed
}

func extendBalancedParens(match string, suffix string) string {
	if match == "" || suffix == "" {
		return match
	}
	open := strings.Count(match, "(")
	close := strings.Count(match, ")")
	if open <= close {
		return match
	}
	for len(suffix) > 0 && open > close {
		if suffix[0] != ')' {
			break
		}
		match += ")"
		suffix = suffix[1:]
		close++
	}
	return match
}

func isHTTPURL(raw string) bool {
	lower := strings.ToLower(raw)
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}

func (v *Viewer) Search(term string, dir int) bool {
	return v.SearchLiteral(term, dir)
}

func compileSearchRegex(term string) (*regexp.Regexp, error) {
	if strings.HasPrefix(term, "(?i") || strings.HasPrefix(term, "(?-i") {
		return regexp.Compile(term)
	}
	return regexp.Compile("(?i)" + term)
}

func (v *Viewer) SearchRegex(term string, dir int) (bool, error) {
	if term == "" {
		return false, nil
	}
	re, err := compileSearchRegex(term)
	if err != nil {
		return false, fmt.Errorf("invalid regex: %w", err)
	}
	if dir == 0 {
		dir = 1
	}
	startRow := v.CursorRow
	startCol := v.CursorCol
	if dir > 0 {
		startCol++
	} else {
		startCol--
	}
	row := startRow
	col := startCol
	for {
		if row < 0 || row >= len(v.Lines) {
			return false, nil
		}
		line := string(v.Lines[row])
		matchIdx := -1
		if dir > 0 {
			if col < 0 {
				col = 0
			}
			if col <= len(line) {
				if idx := re.FindStringIndex(line[col:]); idx != nil {
					matchIdx = col + idx[0]
				}
			}
		} else {
			if col < 0 {
				col = len(line) - 1
			}
			if col >= 0 {
				slice := line
				if col+1 < len(line) {
					slice = line[:col+1]
				}
				matches := re.FindAllStringIndex(slice, -1)
				if len(matches) > 0 {
					matchIdx = matches[len(matches)-1][0]
				}
			}
		}
		if matchIdx >= 0 {
			if firstIdx := firstRegexIndex(re, line); firstIdx >= 0 {
				matchIdx = firstIdx
			}
			v.CursorRow = row
			v.CursorCol = matchIdx
			v.LastSearch = term
			v.LastDir = dir
			v.LastSearchMode = SearchRegex
			return true, nil
		}
		if dir > 0 {
			row++
			col = 0
			if row >= len(v.Lines) {
				return false, nil
			}
		} else {
			row--
			if row < 0 {
				return false, nil
			}
			col = len(v.Lines[row]) - 1
		}
	}
}

func (v *Viewer) SearchLiteral(term string, dir int) bool {
	if term == "" {
		return false
	}
	needle := strings.ToLower(term)
	if dir == 0 {
		dir = 1
	}
	startRow := v.CursorRow
	startCol := v.CursorCol
	if dir > 0 {
		startCol++
	} else {
		startCol--
	}
	row := startRow
	col := startCol
	for {
		if row < 0 || row >= len(v.Lines) {
			return false
		}
		line := strings.ToLower(string(v.Lines[row]))
		idx := -1
		if dir > 0 {
			if col < 0 {
				col = 0
			}
			if col <= len(line) {
				idx = strings.Index(line[col:], needle)
				if idx >= 0 {
					idx += col
				}
			}
		} else {
			if col < 0 {
				col = len(line) - 1
			}
			if col >= 0 {
				slice := line
				if col+1 < len(line) {
					slice = line[:col+1]
				}
				idx = strings.LastIndex(slice, needle)
			}
		}
		if idx >= 0 {
			if firstIdx := strings.Index(line, needle); firstIdx >= 0 {
				idx = firstIdx
			}
			v.CursorRow = row
			v.CursorCol = idx
			v.LastSearch = term
			v.LastDir = dir
			v.LastSearchMode = SearchLiteral
			return true
		}
		if dir > 0 {
			row++
			col = 0
			if row >= len(v.Lines) {
				return false
			}
		} else {
			row--
			if row < 0 {
				return false
			}
			col = len(v.Lines[row]) - 1
		}
	}
}

func (v *Viewer) SearchFuzzy(term string, dir int) bool {
	if term == "" {
		return false
	}
	alts := splitFuzzyAlternates(term)
	if dir == 0 {
		dir = 1
	}
	startRow := v.CursorRow
	startCol := v.CursorCol
	if dir > 0 {
		startCol++
	} else {
		startCol--
	}
	row := startRow
	col := startCol
	for {
		if row < 0 || row >= len(v.Lines) {
			return false
		}
		line := string(v.Lines[row])
		matchIdx := -1
		if dir > 0 {
			if col < 0 {
				col = 0
			}
			if col <= len(line) {
				idx := fuzzyMatchFoldIndexAny(line[col:], alts)
				if idx >= 0 {
					matchIdx = idx + col
				}
			}
		} else {
			if col < 0 {
				col = len(line) - 1
			}
			if col >= 0 {
				slice := line
				if col+1 < len(line) {
					slice = line[:col+1]
				}
				matchIdx = fuzzyMatchFoldLastIndexAny(slice, alts)
			}
		}
		if matchIdx >= 0 {
			if firstIdx := fuzzyMatchFoldIndexAny(line, alts); firstIdx >= 0 {
				matchIdx = firstIdx
			}
			v.CursorRow = row
			v.CursorCol = matchIdx
			v.LastSearch = term
			v.LastDir = dir
			v.LastSearchMode = SearchFuzzy
			return true
		}
		if dir > 0 {
			row++
			col = 0
			if row >= len(v.Lines) {
				return false
			}
		} else {
			row--
			if row < 0 {
				return false
			}
			col = len(v.Lines[row]) - 1
		}
	}
}

func (v *Viewer) RepeatSearch(dir int) bool {
	if v.LastSearch == "" {
		return false
	}
	if dir == 0 {
		dir = v.LastDir
	}
	switch v.LastSearchMode {
	case SearchRegex:
		ok, _ := v.searchRegexByLine(v.LastSearch, dir)
		return ok
	case SearchFuzzy:
		return v.searchFuzzyByLine(v.LastSearch, dir)
	default:
		return v.searchLiteralByLine(v.LastSearch, dir)
	}
}

func firstRegexIndex(re *regexp.Regexp, line string) int {
	idx := re.FindStringIndex(line)
	if idx == nil {
		return -1
	}
	return idx[0]
}

func (v *Viewer) searchRegexByLine(term string, dir int) (bool, error) {
	if term == "" {
		return false, nil
	}
	re, err := compileSearchRegex(term)
	if err != nil {
		return false, fmt.Errorf("invalid regex: %w", err)
	}
	if dir == 0 {
		dir = 1
	}
	row := v.CursorRow
	if dir > 0 {
		row++
	} else {
		row--
	}
	for {
		if row < 0 || row >= len(v.Lines) {
			return false, nil
		}
		line := string(v.Lines[row])
		matchIdx := firstRegexIndex(re, line)
		if matchIdx >= 0 {
			v.CursorRow = row
			v.CursorCol = matchIdx
			v.LastSearch = term
			v.LastDir = dir
			v.LastSearchMode = SearchRegex
			return true, nil
		}
		if dir > 0 {
			row++
		} else {
			row--
		}
	}
}

func (v *Viewer) searchLiteralByLine(term string, dir int) bool {
	if term == "" {
		return false
	}
	needle := strings.ToLower(term)
	if dir == 0 {
		dir = 1
	}
	row := v.CursorRow
	if dir > 0 {
		row++
	} else {
		row--
	}
	for {
		if row < 0 || row >= len(v.Lines) {
			return false
		}
		line := strings.ToLower(string(v.Lines[row]))
		idx := strings.Index(line, needle)
		if idx >= 0 {
			v.CursorRow = row
			v.CursorCol = idx
			v.LastSearch = term
			v.LastDir = dir
			v.LastSearchMode = SearchLiteral
			return true
		}
		if dir > 0 {
			row++
		} else {
			row--
		}
	}
}

func (v *Viewer) searchFuzzyByLine(term string, dir int) bool {
	if term == "" {
		return false
	}
	alts := splitFuzzyAlternates(term)
	if dir == 0 {
		dir = 1
	}
	row := v.CursorRow
	if dir > 0 {
		row++
	} else {
		row--
	}
	for {
		if row < 0 || row >= len(v.Lines) {
			return false
		}
		line := string(v.Lines[row])
		matchIdx := fuzzyMatchFoldIndexAny(line, alts)
		if matchIdx >= 0 {
			v.CursorRow = row
			v.CursorCol = matchIdx
			v.LastSearch = term
			v.LastDir = dir
			v.LastSearchMode = SearchFuzzy
			return true
		}
		if dir > 0 {
			row++
		} else {
			row--
		}
	}
}

func fuzzyMatchFoldIndex(haystack string, needle string) int {
	if needle == "" {
		return -1
	}
	hay := []rune(strings.ToLower(haystack))
	need := []rune(strings.ToLower(needle))
	for start := range hay {
		if hay[start] != need[0] {
			continue
		}
		hi := start + 1
		ni := 1
		for hi < len(hay) && ni < len(need) {
			if hay[hi] == need[ni] {
				ni++
			}
			hi++
		}
		if ni == len(need) {
			return start
		}
	}
	return -1
}

func fuzzyMatchFoldLastIndex(haystack string, needle string) int {
	if needle == "" {
		return -1
	}
	hay := []rune(strings.ToLower(haystack))
	need := []rune(strings.ToLower(needle))
	for start, h := range slices.Backward(hay) {
		if h != need[0] {
			continue
		}
		hi := start + 1
		ni := 1
		for hi < len(hay) && ni < len(need) {
			if hay[hi] == need[ni] {
				ni++
			}
			hi++
		}
		if ni == len(need) {
			return start
		}
	}
	return -1
}

func splitFuzzyAlternates(term string) []string {
	parts := strings.Split(term, "|")
	alts := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		alts = append(alts, part)
	}
	return alts
}

func fuzzyMatchFoldIndexAny(haystack string, alts []string) int {
	best := -1
	for _, alt := range alts {
		idx := fuzzyMatchFoldIndex(haystack, alt)
		if idx >= 0 && (best < 0 || idx < best) {
			best = idx
		}
	}
	return best
}

func fuzzyMatchFoldLastIndexAny(haystack string, alts []string) int {
	best := -1
	for _, alt := range alts {
		idx := fuzzyMatchFoldLastIndex(haystack, alt)
		if idx > best {
			best = idx
		}
	}
	return best
}

func (v *Viewer) Render(out io.Writer) error {
	return v.RenderWithOptions(out, RenderOptions{})
}

type RenderOptions struct {
	Plain bool
}

func (v *Viewer) RenderWithOptions(out io.Writer, opts RenderOptions) error {
	width, height, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil || width <= 0 || height <= 0 {
		width, height = 80, 24
	}
	contentHeight := max(height-1, 1)
	v.ensureVisible(width, contentHeight)
	v.EnsureBounds()

	buf := &bytes.Buffer{}
	if !opts.Plain {
		buf.WriteString("\x1b[2J\x1b[H")
	}

	endRow := min(v.TopRow+contentHeight, len(v.Lines))
	for row := v.TopRow; row < endRow; row++ {
		line := v.Lines[row]
		if opts.Plain {
			renderLine(buf, line, width, v.LeftCol)
		} else if row == v.CursorRow {
			renderCursorLine(buf, line, width, v.LeftCol, v.CursorCol)
		} else {
			renderLine(buf, line, width, v.LeftCol)
		}
		buf.WriteByte('\n')
	}

	for i := endRow; i < v.TopRow+contentHeight; i++ {
		buf.WriteString(strings.Repeat(" ", width))
		buf.WriteByte('\n')
	}

	status := v.statusLineText(width)
	status = uiwidth.PadOrTrim(status, width)
	if opts.Plain {
		buf.WriteString(status)
	} else {
		buf.WriteString("\x1b[7m")
		buf.WriteString(status)
		buf.WriteString("\x1b[0m")
	}

	if !opts.Plain {
		// Move the terminal cursor to the active cell so screen readers track position.
		cursorRow := v.CursorRow - v.TopRow
		cursorCol := v.CursorCol - v.LeftCol
		if cursorRow < 0 {
			cursorRow = 0
		}
		if cursorCol < 0 {
			cursorCol = 0
		}
		if cursorRow >= contentHeight {
			cursorRow = contentHeight - 1
		}
		if cursorCol >= width {
			cursorCol = width - 1
		}
		// 1-based for ANSI cursor positioning.
		buf.WriteString(fmt.Sprintf("\x1b[%d;%dH", cursorRow+1, cursorCol+1))
		// Ensure cursor is visible and blinking to aid screen reader focus.
		// CSI Ps SP q sets cursor style; 1 = blinking block (DECSCUSR).
		buf.WriteString("\x1b[?25h\x1b[1 q")
	}

	_, err = out.Write(buf.Bytes())
	return err
}

func (v *Viewer) ensureVisible(width, contentHeight int) {
	if v.CursorRow < v.TopRow {
		v.TopRow = v.CursorRow
	} else if v.CursorRow >= v.TopRow+contentHeight {
		v.TopRow = v.CursorRow - contentHeight + 1
	}
	if v.CursorCol < v.LeftCol {
		v.LeftCol = v.CursorCol
	} else if v.CursorCol >= v.LeftCol+width {
		v.LeftCol = v.CursorCol - width + 1
	}
}

func (v *Viewer) lineLen(row int) int {
	if row < 0 || row >= len(v.Lines) {
		return 0
	}
	return len(v.Lines[row])
}

func (v *Viewer) currentLineSnippet(width int) string {
	if v.CursorRow < 0 || v.CursorRow >= len(v.Lines) {
		return ""
	}
	line := strings.TrimSpace(string(v.Lines[v.CursorRow]))
	if line == "" {
		return "(blank)"
	}
	limit := max(width-12, 10)
	runes := []rune(line)
	if len(runes) > limit {
		return string(runes[:limit]) + "…"
	}
	return line
}

func renderLine(w *bytes.Buffer, line []rune, width, leftCol int) {
	for i := range width {
		idx := leftCol + i
		if idx >= 0 && idx < len(line) {
			w.WriteRune(line[idx])
		} else {
			w.WriteByte(' ')
		}
	}
	w.WriteString("\x1b[0m")
}

func renderCursorLine(w *bytes.Buffer, line []rune, width, leftCol, cursorCol int) {
	cursorIdx := cursorCol - leftCol
	for i := range width {
		idx := leftCol + i
		isCursor := i == cursorIdx
		var r rune
		if idx >= 0 && idx < len(line) {
			r = line[idx]
		} else {
			r = ' '
		}
		if isCursor {
			w.WriteString("\x1b[7m")
			w.WriteRune(r)
			w.WriteString("\x1b[0m")
		} else {
			w.WriteRune(r)
		}
	}
}

// Ensure bufio is used so callers can keep a single writer if desired.
func NewBufferedWriter(out io.Writer) *bufio.Writer {
	return bufio.NewWriter(out)
}
