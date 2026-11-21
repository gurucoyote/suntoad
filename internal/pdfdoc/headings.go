package pdfdoc

// PDF/UA-1 rule 7.4.2-1 wants the heading tags of the structure tree to start
// at H1 and never skip a level. The engine writes the structure from the source
// page (a <h2> becomes an H2, /root/3rd/engine/pdfcanvas/tags.go), so a page
// that begins at h2 or jumps a level fails the rule - veraPDF named exactly
// that on a real page (2026-11-21, docs/messungen.md).
//
// Renumbering is an option, not the default: the PDF stays true to the page
// unless a caller asks for the outline. The work happens on the HTML source
// before layout, because that is the one place where it changes the structure
// and nothing else - the visible page keeps its size and its text.

import "strings"

// normalizeHeadingLevels renumbers h1..h6 in src so the first heading is h1 and
// every following one is at most one level deeper than the heading above it.
// Nothing else changes: attributes, case, text and everything inside script,
// style, textarea, title or a comment stay byte for byte.
func normalizeHeadingLevels(src string) string {
	var b strings.Builder
	b.Grow(len(src))

	// stack holds the normalized level of the open headings; a heading never
	// nests in another one, but the stack keeps the closing tag honest.
	type openHead struct {
		level int
		n     byte
	}
	var stack []openHead
	// depth is the normalized level of the heading before: orig levels that
	// are not deeper than it start a new list of levels at 1.
	var chain []openHead

	var i int
	for i < len(src) {
		c := src[i]
		if c != '<' {
			b.WriteByte(c)
			i++
			continue
		}
		// A comment runs to -->, whatever it contains.
		if strings.HasPrefix(src[i:], "<!--") {
			end := strings.Index(src[i+4:], "-->")
			if end < 0 {
				b.WriteString(src[i:])
				break
			}
			end += i + 4 + 3
			b.WriteString(src[i:end])
			i = end
			continue
		}
		// Raw text elements: markup inside them is text, not a tag.
		if name, ok := rawTextAt(src[i:]); ok {
			end := strings.Index(strings.ToLower(src[i:]), "</"+name)
			if end < 0 {
				b.WriteString(src[i:])
				break
			}
			end += i
			b.WriteString(src[i:end])
			i = end
			continue
		}
		// A tag: read to the closing > and leave quoted attributes alone.
		j := i + 1
		quote := byte(0)
		for j < len(src) {
			ch := src[j]
			if quote != 0 {
				if ch == quote {
					quote = 0
				}
			} else if ch == '"' || ch == '\'' {
				quote = ch
			} else if ch == '>' {
				break
			}
			j++
		}
		if j >= len(src) {
			b.WriteString(src[i:])
			break
		}
		tag := src[i : j+1]
		n, ok, closing := headingLevel(tag)
		if !ok {
			b.WriteString(tag)
			i = j + 1
			continue
		}
		if closing {
			// The closing tag takes the level of the open heading it ends.
			if len(stack) > 0 {
				top := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				b.WriteString(tag[:3] + string('0'+byte(top.level)) + tag[4:])
			} else {
				b.WriteString(tag)
			}
			i = j + 1
			continue
		}
		// Drop every level at or below this one: a new branch of the outline.
		for len(chain) > 0 && chain[len(chain)-1].level >= n {
			chain = chain[:len(chain)-1]
		}
		norm := 1
		if len(chain) > 0 {
			norm = chain[len(chain)-1].level + 1
		}
		if norm > 6 {
			norm = 6 // H6 is the deepest level PDF knows
		}
		chain = append(chain, openHead{level: norm})
		stack = append(stack, openHead{level: norm})
		b.WriteString(tag[:2] + string('0'+byte(norm)) + tag[3:])
		i = j + 1
	}
	return b.String()
}

// headingLevel reads a tag like <h2 ...>, </h2> or <H3/> and returns its level.
// The second result says whether it is a heading tag at all, the third whether
// it closes one.
func headingLevel(tag string) (level int, ok, closing bool) {
	s := tag
	if len(s) < 3 || s[0] != '<' {
		return 0, false, false
	}
	s = s[1:]
	if strings.HasPrefix(s, "/") {
		closing = true
		s = s[1:]
	}
	if len(s) < 2 || (s[0] != 'h' && s[0] != 'H') {
		return 0, false, false
	}
	d := s[1]
	if d < '1' || d > '6' {
		return 0, false, false
	}
	if len(s) > 2 {
		switch s[2] {
		case ' ', '\t', '\n', '\r', '>', '/':
		default:
			return 0, false, false
		}
	}
	return int(d - '0'), true, closing
}

// rawTextAt answers the name of a raw text element when the source starts with
// its opening tag.
func rawTextAt(src string) (string, bool) {
	lower := strings.ToLower(src)
	for _, name := range []string{"script", "style", "textarea", "title"} {
		if !strings.HasPrefix(lower, "<"+name) {
			continue
		}
		rest := lower[1+len(name):]
		if rest == "" {
			return "", false
		}
		switch rest[0] {
		case ' ', '\t', '\n', '\r', '>', '/':
			return name, true
		}
	}
	return "", false
}
