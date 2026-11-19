package viewer

import (
	"regexp"
	"strings"
)

type Document struct {
	RawLines    [][]rune
	PostProcess bool
	lastWrap    int
	processed   [][]rune
}

func NewDocument(lines [][]rune, postProcess bool) *Document {
	return &Document{
		RawLines:    lines,
		PostProcess: postProcess,
		lastWrap:    -1,
	}
}

func (d *Document) Lines(wrapWidth int) [][]rune {
	if d == nil {
		return nil
	}
	if !d.PostProcess {
		return d.RawLines
	}
	if d.processed == nil || d.lastWrap != wrapWidth {
		d.processed = FormatLines(d.RawLines, wrapWidth)
		d.lastWrap = wrapWidth
	}
	return d.processed
}

var (
	linkInlineRe   = regexp.MustCompile(`\[[^\]]+\]\([^)]+\)`)
	linkURLRe      = regexp.MustCompile(`https?://[^\s\]\[\)\}\>\"']+`)
	linkOnlyInline = regexp.MustCompile(`^\[[^\]]+\]\([^)]+\)$`)
	linkOnlyURLRe  = regexp.MustCompile(`^https?://\S+$`)
)

func FormatLines(lines [][]rune, wrapWidth int) [][]rune {
	if wrapWidth <= 0 {
		return lines
	}
	var out [][]rune
	for _, line := range lines {
		text := string(line)
		for _, segment := range splitLinks(text) {
			if segment == "" {
				continue
			}
			if isLinkOnly(segment) {
				out = append(out, []rune(segment))
				continue
			}
			out = append(out, wrapLine(segment, wrapWidth)...)
		}
	}
	if len(out) == 0 {
		return [][]rune{[]rune("")}
	}
	return out
}

func splitLinks(line string) []string {
	var out []string
	rest := line
	for {
		start, end := findNextLink(rest)
		if start < 0 {
			out = append(out, strings.TrimSpace(rest))
			break
		}
		prefix := strings.TrimSpace(rest[:start])
		link := strings.TrimSpace(rest[start:end])
		if prefix != "" {
			out = append(out, prefix)
		}
		if link != "" {
			out = append(out, link)
		}
		rest = rest[end:]
	}
	return out
}

func findNextLink(s string) (int, int) {
	i1 := linkInlineRe.FindStringIndex(s)
	i2 := linkURLRe.FindStringIndex(s)
	if i1 == nil && i2 == nil {
		return -1, -1
	}
	if i1 == nil {
		return i2[0], i2[1]
	}
	if i2 == nil {
		return i1[0], i1[1]
	}
	if i1[0] <= i2[0] {
		return i1[0], i1[1]
	}
	return i2[0], i2[1]
}

func isLinkOnly(s string) bool {
	trim := strings.TrimSpace(s)
	if trim == "" {
		return false
	}
	return linkOnlyInline.MatchString(trim) || linkOnlyURLRe.MatchString(trim)
}

func wrapLine(line string, width int) [][]rune {
	if width <= 0 {
		return [][]rune{[]rune(line)}
	}
	words := strings.Fields(line)
	if len(words) == 0 {
		return [][]rune{[]rune("")}
	}
	var out [][]rune
	var current []rune
	currLen := 0
	for _, word := range words {
		wr := []rune(word)
		wlen := len(wr)
		if currLen == 0 {
			current = append(current, wr...)
			currLen = wlen
			continue
		}
		if currLen+1+wlen > width {
			out = append(out, current)
			current = append([]rune{}, wr...)
			currLen = wlen
			continue
		}
		current = append(current, ' ')
		current = append(current, wr...)
		currLen += 1 + wlen
	}
	if len(current) > 0 {
		out = append(out, current)
	}
	return out
}
