// Package prompt is the input line at the bottom of the screen: editing with
// cursor movement, a history to walk with Up/Down, Ctrl-W to delete a word,
// and Tab completion for commands.
//
// It came from /root/vannevar (internal/ui/prompt) on 2026-11-25. The screen
// belongs to the caller: Render draws one row, the caller shows the screen.
package prompt

import (
	"strings"

	"github.com/gdamore/tcell/v2"

	"github.com/gurucoyote/suntoad/internal/ui/input"
	uiwidth "github.com/gurucoyote/suntoad/internal/ui/width"
	"github.com/gurucoyote/suntoad/internal/ui/wordbreak"
)

// Kind is what the line is asking for. It only matters to the caller: the
// prompt edits text and hands it back.
type Kind int

const (
	PromptCommand Kind = iota
	PromptSearchForward
	PromptSearchBackward
	PromptFuzzyForward
	PromptFuzzyBackward
	// PromptShell asks for one command in a shell buffer.
	PromptShell
)

// State is one open prompt. The zero value is closed.
type State struct {
	Active         bool
	Kind           Kind
	Prefix         string
	Buf            []rune
	Cursor         int
	ScrollOffset   int
	History        []string
	HistoryIndex   int
	HistoryScratch []rune
	CompleteFn     func(prefix string) []string
	completeBase   string
	completeIndex  int
	completeList   []string
	completeMode   int
	// Block is how many rows the input may use at the bottom of the screen.
	// The text is drawn from the block's first row downwards, so a line that
	// grows does not push the rows above it - otherwise the whole input is
	// written again at every wrap and a screenreader reads it from the start
	// (Martin, 04.12.).
	Block int
	// Multi turns the line into a small editor: Enter starts a new line and
	// Ctrl+D sends. That is what a prompt for an agent needs, where a message
	// is prose and not one word (suntoad-ai-multiline).
	Multi bool
}

// Result says what the key did: nothing, accept, cancel, or a bell (the key
// had no effect and the caller may ring the terminal bell).
type Result struct {
	Accepted bool
	Canceled bool
	Value    string
	Bell     bool
}

// Start opens the line with a prefix and the history to walk.
func (s *State) Start(kind Kind, prefix string, history []string) {
	s.Active = true
	s.Kind = kind
	// A prompt starts as one line and sends on Enter. The multi-line editor is
	// something the caller turns on, because it belongs to a particular line
	// (the command line), not to every prompt of that kind. Without the reset
	// the flag survived a command line and made search, field and shell prompts
	// insert newlines instead of sending (suntoad-u9k).
	s.Multi = false
	s.Prefix = prefix
	s.Buf = s.Buf[:0]
	s.Cursor = 0
	s.ScrollOffset = 0
	s.History = history
	s.HistoryIndex = -1
	s.HistoryScratch = nil
	s.resetCompletion()
}

// Reset closes the line and forgets everything but the completion function.
func (s *State) Reset() {
	s.Active = false
	s.Kind = 0
	s.Prefix = ""
	s.Buf = s.Buf[:0]
	s.Cursor = 0
	s.ScrollOffset = 0
	s.History = nil
	s.HistoryIndex = -1
	s.HistoryScratch = nil
	s.CompleteFn = nil
	s.resetCompletion()
}

// SetValue puts a starting value into the open line, cursor at its end. A
// form field opens with what it holds now, so the visitor edits instead of
// retyping.
func (s *State) SetValue(v string) {
	s.Buf = append(s.Buf[:0], []rune(v)...)
	s.Cursor = len(s.Buf)
	s.ScrollOffset = 0
	s.resetCompletion()
}

// SetCompletion installs the candidate list for Tab.
func (s *State) SetCompletion(fn func(prefix string) []string) {
	s.CompleteFn = fn
	s.resetCompletion()
}

// HandleEvent applies one key.
func (s *State) HandleEvent(ev input.Event) Result {
	if !s.Active {
		return Result{}
	}

	switch ev.Key {
	case input.KeyEscape:
		return Result{Canceled: true}
	case input.KeyEnter:
		if s.Multi {
			// Enter starts a new line; Ctrl+Enter (where the terminal reports
			// the modifier) sends like Ctrl+D.
			if ev.Mod&input.ModCtrl != 0 {
				return Result{Accepted: true, Value: string(s.Buf)}
			}
			s.insertRune('\n')
			s.resetCompletion()
			break
		}
		return Result{Accepted: true, Value: string(s.Buf)}
	case input.KeyLeft:
		if s.Cursor > 0 {
			s.Cursor--
		}
	case input.KeyRight:
		if s.Cursor < len(s.Buf) {
			s.Cursor++
		}
	case input.KeyHome:
		s.Cursor = 0
	case input.KeyEnd:
		s.Cursor = len(s.Buf)
	case input.KeyBackspace:
		if s.Cursor > 0 {
			s.Buf = append(s.Buf[:s.Cursor-1], s.Buf[s.Cursor:]...)
			s.Cursor--
		}
		s.resetCompletion()
	case input.KeyDelete:
		if s.Cursor < len(s.Buf) {
			s.Buf = append(s.Buf[:s.Cursor], s.Buf[s.Cursor+1:]...)
		}
		s.resetCompletion()
	case input.KeyUp:
		return s.handleHistoryUp()
	case input.KeyDown:
		return s.handleHistoryDown()
	case input.KeyTab:
		return s.handleCompletion()
	case input.KeyRune:
		// Ctrl-W deletes the word left of the cursor. Ctrl+Backspace arrives
		// here as Ctrl-W too, because tcell cannot tell the two backspaces
		// apart.
		if ev.Mod&input.ModCtrl != 0 && (ev.Rune == 'w' || ev.Rune == 'W') {
			s.deleteWordBack()
			s.resetCompletion()
			break
		}
		// Ctrl+Enter arrives as Ctrl+J, a line feed: in WSL and the Windows
		// Terminal Enter sends CR and Ctrl+Enter sends LF (measured on lait,
		// Martin 03.12.). It means "send" here, like Ctrl+D.
		if s.Multi && ev.Mod&input.ModCtrl != 0 && (ev.Rune == 'j' || ev.Rune == 'J') {
			return Result{Accepted: true, Value: string(s.Buf)}
		}
		// Ctrl+D sends in a multi-line prompt: it is a plain control
		// character and reaches the program in every terminal, unlike
		// Ctrl+Enter, which needs a protocol that reports modifiers.
		if s.Multi && ev.Mod&input.ModCtrl != 0 && (ev.Rune == 'd' || ev.Rune == 'D') {
			return Result{Accepted: true, Value: string(s.Buf)}
		}
		r := ev.Rune
		if r >= ' ' {
			s.insertRune(r)
			s.resetCompletion()
		}
	}

	return Result{}
}

// isWordRune reports whether r belongs to a word. The same rule holds in the
// buffer, so Ctrl-W splits the same way everywhere.
func isWordRune(r rune) bool {
	return wordbreak.IsWordRune(r)
}

// deleteWordBack deletes the word left of the cursor and the separators before
// it. At the start of the line, or behind separators only, nothing changes.
func (s *State) deleteWordBack() {
	i := s.Cursor
	for i > 0 && !isWordRune(s.Buf[i-1]) {
		i--
	}
	for i > 0 && isWordRune(s.Buf[i-1]) {
		i--
	}
	if i == s.Cursor {
		return
	}
	s.Buf = append(s.Buf[:i], s.Buf[s.Cursor:]...)
	s.Cursor = i
}

// Render draws the line on row and puts the cursor there.
func (s *State) Render(screen tcell.Screen, row int, width int) {
	if !s.Active || width <= 0 || row < 0 || screen == nil {
		return
	}
	if s.Multi {
		s.renderMulti(screen, row, width)
		return
	}
	s.ensureScroll(width)
	maxWidth := s.maxWidth(width)
	visible := s.visibleSlice(maxWidth)
	line := append([]rune(s.Prefix+" "), visible...)

	// The input line keeps the terminal's own colours: every style change makes
	// the terminal mark the row dirty and a screenreader reads the whole line
	// again (lait solved the same problem by writing only the delta).
	style := tcell.StyleDefault
	top := s.blockTop(row)
	for col := 0; col < width; col++ {
		ch := ' '
		if col < len(line) {
			ch = line[col]
		}
		screen.SetContent(col, top, ch, nil, style)
	}

	s.blockClear(screen, top+1, row, width)
	cursorCol := uiwidth.StringWidth(s.Prefix) + 1 + s.cursorCellOffset()
	if cursorCol < 0 {
		cursorCol = 0
	}
	if cursorCol >= width {
		cursorCol = width - 1
	}
	screen.ShowCursor(cursorCol, top)
}

// renderMulti draws the line as what it now is: a small editor. The text wraps
// at the width, the newest line sits on row, older lines stand above it.
func (s *State) renderMulti(screen tcell.Screen, row, width int) {
	lines, crow, ccol := s.multiLayout(width)
	// The input line keeps the terminal's own colours: every style change makes
	// the terminal mark the row dirty and a screenreader reads the whole line
	// again (lait solved the same problem by writing only the delta).
	style := tcell.StyleDefault
	top := s.blockTop(row)
	if top < 0 {
		top = 0
	}
	for i, line := range lines {
		r := top + i
		if r >= row+1 {
			break
		}
		for col := 0; col < width; col++ {
			ch := ' '
			if col < len(line) {
				ch = rune(line[col])
			}
			screen.SetContent(col, r, ch, nil, style)
		}
	}
	s.blockClear(screen, top+len(lines), row, width)
	r := top + crow
	if r > row {
		r = row
	}
	if ccol >= width {
		ccol = width - 1
	}
	screen.ShowCursor(ccol, r)
}

// blockClear blanks the rows of the block the text does not use. tcell writes
// nothing for a cell that already holds a space, so this costs bytes once - but
// without it the block keeps the page content it covered (Martin, 04.12.).
func (s *State) blockClear(screen tcell.Screen, from, row, width int) {
	for r := from; r <= row; r++ {
		for col := 0; col < width; col++ {
			screen.SetContent(col, r, ' ', nil, tcell.StyleDefault)
		}
	}
}

// blockTop is the first row of the input block: the block stands at the bottom
// of the screen and the text grows downwards in it.
func (s *State) blockTop(row int) int {
	if s.Block <= 0 {
		return row
	}
	return row - s.Block + 1
}

// Rows says how many rows the input takes at this width: one for the plain
// line, more when the multi-line buffer wraps. The caller reserves them so the
// page does not draw underneath.
func (s *State) Rows(width int) int {
	if !s.Multi {
		return 1
	}
	lines, _, _ := s.multiLayout(width)
	return max(len(lines), 1)
}

// multiLayout wraps the multi-line buffer and says where the cursor lands.
func (s *State) multiLayout(width int) (lines []string, crow, ccol int) {
	prefixW := uiwidth.StringWidth(s.Prefix) + 1
	maxW := width - prefixW
	if maxW < 1 {
		maxW = 1
	}
	segments := strings.Split(string(s.Buf), "\n")
	// Which segment and offset the cursor sits at.
	seg, off := 0, 0
	seen := 0
	for i, segText := range segments {
		n := len([]rune(segText))
		if s.Cursor <= seen+n || i == len(segments)-1 {
			seg = i
			off = min(s.Cursor-seen, n)
			break
		}
		seen += n + 1
	}
	if off < 0 {
		off = 0
	}
	for i, segText := range segments {
		runes := []rune(segText)
		head := s.Prefix + " "
		if i > 0 && len(lines) > 0 {
			head = strings.Repeat(" ", prefixW)
		}
		start := 0
		for {
			j, cells := start, 0
			for j < len(runes) {
				w := uiwidth.RuneWidth(runes[j])
				if cells+w > maxW {
					break
				}
				cells += w
				j++
			}
			lines = append(lines, head+string(runes[start:j]))
			if i == seg && off >= start && off <= j {
				crow = len(lines) - 1
				ccol = uiwidth.StringWidth(head) + uiwidth.StringWidth(string(runes[start:off]))
			}
			head = strings.Repeat(" ", prefixW)
			if j >= len(runes) {
				break
			}
			start = j
		}
	}
	return lines, crow, ccol
}

func (s *State) insertRune(r rune) {
	if s.Cursor == len(s.Buf) {
		s.Buf = append(s.Buf, r)
	} else {
		s.Buf = append(s.Buf[:s.Cursor], append([]rune{r}, s.Buf[s.Cursor:]...)...)
	}
	s.Cursor++
}

func (s *State) handleHistoryUp() Result {
	if len(s.History) == 0 {
		return Result{Bell: true}
	}
	if s.HistoryIndex == -1 {
		s.HistoryScratch = append([]rune(nil), s.Buf...)
		s.HistoryIndex = len(s.History) - 1
		s.loadHistory()
		return Result{}
	}
	if s.HistoryIndex > 0 {
		s.HistoryIndex--
		s.loadHistory()
		return Result{}
	}
	return Result{Bell: true}
}

func (s *State) handleHistoryDown() Result {
	if len(s.History) == 0 {
		return Result{Bell: true}
	}
	if s.HistoryIndex == -1 {
		return Result{Bell: true}
	}
	if s.HistoryIndex < len(s.History)-1 {
		s.HistoryIndex++
		s.loadHistory()
		return Result{}
	}
	s.HistoryIndex = -1
	s.Buf = append(s.Buf[:0], s.HistoryScratch...)
	s.Cursor = len(s.Buf)
	s.resetCompletion()
	return Result{}
}

func (s *State) loadHistory() {
	if s.HistoryIndex < 0 || s.HistoryIndex >= len(s.History) {
		return
	}
	s.Buf = append(s.Buf[:0], []rune(s.History[s.HistoryIndex])...)
	s.Cursor = len(s.Buf)
	s.resetCompletion()
}

func (s *State) maxWidth(width int) int {
	maxWidth := width - uiwidth.StringWidth(s.Prefix) - 1
	if maxWidth < 1 {
		return 1
	}
	return maxWidth
}

func (s *State) ensureScroll(width int) {
	maxWidth := s.maxWidth(width)
	if s.ScrollOffset < 0 {
		s.ScrollOffset = 0
	}
	if s.ScrollOffset > len(s.Buf) {
		s.ScrollOffset = len(s.Buf)
	}

	for s.cursorCellOffset() >= maxWidth && s.ScrollOffset < len(s.Buf) {
		s.ScrollOffset++
	}
	for s.cursorCellOffset() < 0 && s.ScrollOffset > 0 {
		s.ScrollOffset--
	}
}

func (s *State) cursorCellOffset() int {
	if s.ScrollOffset > s.Cursor {
		return -1
	}
	width := 0
	for _, r := range s.Buf[s.ScrollOffset:s.Cursor] {
		width += uiwidth.RuneWidth(r)
	}
	return width
}

func (s *State) visibleSlice(maxWidth int) []rune {
	if maxWidth <= 0 || s.ScrollOffset >= len(s.Buf) {
		return nil
	}
	width := 0
	end := s.ScrollOffset
	for end < len(s.Buf) {
		w := uiwidth.RuneWidth(s.Buf[end])
		if width+w > maxWidth {
			break
		}
		width += w
		end++
	}
	return s.Buf[s.ScrollOffset:end]
}

// handleCompletion completes once, then walks the candidates with further Tab
// presses. The first Tab completes to the first prefix match, the second
// switches to the next candidate of the same prefix.
func (s *State) handleCompletion() Result {
	if s.CompleteFn == nil {
		return Result{Bell: true}
	}
	if s.Cursor != len(s.Buf) {
		return Result{Bell: true}
	}
	base := string(s.Buf)
	if s.completeBase != "" && len(s.completeList) > 0 {
		if base == s.completeBase || base == s.completeList[s.completeIndex] {
			if base != s.completeBase && s.completeMode == 0 {
				s.completeMode = 1
				return s.expandCompletion(base)
			}
			s.completeIndex++
			if s.completeIndex >= len(s.completeList) {
				s.completeIndex = 0
			}
			s.Buf = append(s.Buf[:0], []rune(s.completeList[s.completeIndex])...)
			s.Cursor = len(s.Buf)
			return Result{}
		}
	}
	list := s.filterCompletions(base)
	if len(list) == 0 {
		s.resetCompletion()
		return Result{Bell: true}
	}
	s.completeBase = base
	s.completeList = list
	s.completeIndex = 0
	s.Buf = append(s.Buf[:0], []rune(s.completeList[s.completeIndex])...)
	s.Cursor = len(s.Buf)
	return Result{}
}

func (s *State) resetCompletion() {
	s.completeBase = ""
	s.completeIndex = 0
	s.completeList = nil
	s.completeMode = 0
}

func (s *State) expandCompletion(current string) Result {
	base := s.completeBase
	if base == "" {
		base = string(s.Buf)
	}
	list := s.filterCompletions(base)
	if len(list) == 0 {
		s.resetCompletion()
		return Result{Bell: true}
	}
	s.completeList = list
	idx := -1
	for i, candidate := range list {
		if candidate == current {
			idx = i
			break
		}
	}
	if idx < 0 {
		idx = 0
	}
	s.completeIndex = (idx + 1) % len(list)
	s.Buf = append(s.Buf[:0], []rune(s.completeList[s.completeIndex])...)
	s.Cursor = len(s.Buf)
	return Result{}
}

// filterCompletions keeps the candidates that start with base; after the
// first Tab (completeMode 1) a candidate that merely contains base is offered
// too, so "save" also reaches "unsave".
func (s *State) filterCompletions(base string) []string {
	candidates := s.CompleteFn(base)
	if len(candidates) == 0 {
		return nil
	}
	lowerBase := strings.ToLower(base)
	prefixMatches := make([]string, 0, len(candidates))
	subMatches := make([]string, 0, len(candidates))
	for _, cand := range candidates {
		lower := strings.ToLower(cand)
		if strings.HasPrefix(lower, lowerBase) {
			prefixMatches = append(prefixMatches, cand)
			continue
		}
		if s.completeMode > 0 && strings.Contains(lower, lowerBase) {
			subMatches = append(subMatches, cand)
		}
	}
	if s.completeMode == 0 {
		return prefixMatches
	}
	return append(prefixMatches, subMatches...)
}
