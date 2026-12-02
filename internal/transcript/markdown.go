package transcript

import (
	"fmt"
	"strings"
)

// Markdown writes the session as Markdown the reader already understands:
// every prompt of the person is a level-2 heading (so the jump keys 2 and 3
// walk the turns), a tool call is a level-3 heading with its result as an
// indented code block, and reasoning is a block quote.
//
// Indented code, not fences: tool output is full of backticks, and one fence
// character inside the text would break the block.
func (s *Session) Markdown() string {
	var b strings.Builder
	if s.Title != "" {
		b.WriteString("# " + s.Title + "\n\n")
	}
	if meta := s.metaLine(); meta != "" {
		b.WriteString(meta + "\n\n")
	}
	for _, blk := range s.Blocks {
		switch blk.Kind {
		case KindUser:
			b.WriteString("## " + s.userHeading(blk) + "\n\n")
			b.WriteString(paragraphs(blk.Text))
		case KindAssistant:
			b.WriteString(paragraphs(blk.Text))
		case KindThinking:
			b.WriteString("Denken:\n\n")
			for _, line := range strings.Split(blk.Text, "\n") {
				b.WriteString("> " + strings.TrimRight(line, " \t") + "\n")
			}
			b.WriteString("\n")
		case KindToolCall:
			b.WriteString("### Werkzeug: " + blockTitle(blk) + "\n\n")
			if blk.Text != "" {
				b.WriteString("    " + firstLine(blk.Text) + "\n\n")
			}
			if blk.Result != "" {
				for _, line := range strings.Split(blk.Result, "\n") {
					b.WriteString("    " + strings.TrimRight(line, " \t") + "\n")
				}
				b.WriteString("\n")
			}
		}
	}
	return b.String()
}

// metaLine is the one line of facts above the conversation. It names only
// what exists, so a transcript without a branch does not pretend to have one.
func (s *Session) metaLine() string {
	var parts []string
	if s.Cwd != "" {
		parts = append(parts, s.Cwd)
	}
	if s.Branch != "" {
		parts = append(parts, "Zweig "+s.Branch)
	}
	if !s.Start.IsZero() && !s.Last.IsZero() {
		parts = append(parts, fmt.Sprintf("%s bis %s",
			s.Start.Format("02.01. 15:04"), s.Last.Format("02.01. 15:04")))
	}
	if s.ID != "" {
		parts = append(parts, "Sitzung "+shortID(s.ID))
	}
	parts = append(parts, fmt.Sprintf("%d Blöcke", len(s.Blocks)))
	return strings.Join(parts, " | ")
}

// userHeading names the prompt and says when it was written. The text follows
// right below, so the heading does not repeat it.
func (s *Session) userHeading(blk Block) string {
	label := "Du"
	if !blk.Time.IsZero() {
		label += ", " + blk.Time.Format("02.01. 15:04")
	}
	return label
}

// blockTitle is the heading of a tool call: the tool, its verdict, and the one
// line that says what it was about.
func blockTitle(blk Block) string {
	t := blk.Tool
	if t == "" {
		t = "Aufruf"
	}
	if blk.Failed {
		t += " (Fehler)"
	} else if blk.Result == "" {
		t += " (kein Ergebnis)"
	}
	return t
}

// paragraphs keeps the line structure of a text block and bounds the blank
// lines between them to one.
func paragraphs(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	var out []string
	blank := false
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			if !blank {
				out = append(out, "")
			}
			blank = true
			continue
		}
		blank = false
		out = append(out, strings.TrimRight(line, " \t"))
	}
	return strings.Join(out, "\n") + "\n\n"
}

func shortID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}
