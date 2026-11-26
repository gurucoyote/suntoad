package browser

import (
	"bytes"
	"path/filepath"
	"strings"
)

// Source is a local text document as the file has it: the lines without their
// line ends, and the line end after each line, so writing it back gives the
// same bytes (suntoad-5ah.7). Only a plain text or Markdown file carries one; a
// PDF, DOCX or EPUB has no lines to edit.
type Source struct {
	// Path is the file on disk, as given.
	Path string
	// Lines are the source lines, without line ends. The visible line in the
	// browser is something else: it is wrapped at the terminal width.
	Lines []string
	// Ends[i] is the line end after Lines[i]: "\n", "\r\n" or "" for the last
	// line of a file that does not end with one.
	Ends []string
}

// SplitSource cuts data into lines and keeps every line end as it was found, so
// Source.Bytes returns the same bytes. Nothing is normalized: a file with mixed
// line ends stays mixed.
func SplitSource(path string, data []byte) *Source {
	src := &Source{Path: path}
	for len(data) > 0 {
		i := bytes.IndexByte(data, '\n')
		if i < 0 {
			src.Lines = append(src.Lines, string(data))
			src.Ends = append(src.Ends, "")
			break
		}
		line := data[:i]
		end := "\n"
		if len(line) > 0 && line[len(line)-1] == '\r' {
			line = line[:len(line)-1]
			end = "\r\n"
		}
		src.Lines = append(src.Lines, string(line))
		src.Ends = append(src.Ends, end)
		data = data[i+1:]
	}
	return src
}

// Bytes is the file's content again: every line with its own line end.
func (s *Source) Bytes() []byte {
	var b bytes.Buffer
	for i, line := range s.Lines {
		b.WriteString(line)
		if i < len(s.Ends) {
			b.WriteString(s.Ends[i])
		}
	}
	return b.Bytes()
}

// EditableName reports whether a file is a text document the editor may write:
// plain text and Markdown. Everything else stays read only, even when the
// browser can read it.
func EditableName(path string) bool {
	if i := strings.IndexAny(path, "#?"); i >= 0 {
		path = path[:i]
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".txt", ".text", ".md", ".markdown", ".mdown", ".mkd", ".rst":
		return true
	}
	return false
}

// View lays the source out for the screen at cols columns. It answers one entry
// per visible line, and for each the source line it belongs to, so the cursor
// can always be traced back to the line the editor would change. Wrapping
// happens here and only here: the source lines themselves are never touched.
func (s *Source) View(cols int) ([]Line, []int) {
	if cols < 20 {
		cols = 20
	}
	lines := make([]Line, 0, len(s.Lines))
	rows := make([]int, 0, len(s.Lines))
	for i, src := range s.Lines {
		for _, piece := range wrapSourceLine(src, cols) {
			lines = append(lines, Line{Text: piece, Field: -1})
			rows = append(rows, i)
		}
	}
	if len(lines) == 0 {
		lines = append(lines, Line{Text: "", Field: -1})
		rows = append(rows, 0)
	}
	return lines, rows
}

// wrapSourceLine breaks one source line into screen lines of at most cols
// runes. A break happens at a space when there is one; a tab shows as four
// spaces on screen but stays a tab in the source.
func wrapSourceLine(text string, cols int) []string {
	offsets := WrapOffsets(text, cols)
	display := strings.ReplaceAll(text, "\t", "    ")
	pieces := make([]string, 0, len(offsets))
	for i, start := range offsets {
		end := len([]rune(display))
		if i+1 < len(offsets) {
			end = offsets[i+1]
		}
		runes := []rune(display)[start:end]
		pieces = append(pieces, strings.TrimSuffix(string(runes), " "))
	}
	return pieces
}

// WrapOffsets reports where each screen piece of a wrapped line starts, counted
// in runes of the display text (tabs already expanded). It is the bridge back
// from a screen line to the source column, which the editor needs
// (suntoad-5ah.8).
func WrapOffsets(text string, cols int) []int {
	if cols < 20 {
		cols = 20
	}
	display := []rune(strings.ReplaceAll(text, "\t", "    "))
	if len(display) <= cols {
		return []int{0}
	}
	offsets := []int{0}
	for pos := 0; pos < len(display); {
		end := pos + cols
		if end >= len(display) {
			break
		}
		cut := end
		for i := end; i > pos; i-- {
			if display[i-1] == ' ' {
				cut = i
				break
			}
		}
		next := cut
		for next < len(display) && display[next] == ' ' {
			next++
		}
		offsets = append(offsets, next)
		pos = next
	}
	return offsets
}
