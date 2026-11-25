package rtfhtml

// Blocks to HTML: the second half of the reader, so it can be tested without
// any markup at all.

import (
	"fmt"
	"html"
	"strings"
)

// Render writes the page. A list is nested inside the item it belongs to -
// <li>Punkt<ul>...</ul></li> - because that is the hierarchy a screenreader
// announces; sibling lists at the same level would read as one long list.
func Render(blocks []Block) string {
	var out strings.Builder
	for i := 0; i < len(blocks); i++ {
		b := blocks[i]
		switch b.Kind {
		case Heading:
			level := clamp(b.Level)
			// No font size inside a heading: the heading level already says how
			// large it is, and a span around the whole line hides the heading from
			// anything that looks for the text directly.
			fmt.Fprintf(&out, "<h%d%s>%s</h%d>\n", level, alignAttr(b.Align), renderRunsNoSize(b.Runs), level)
		case Paragraph:
			fmt.Fprintf(&out, "<p%s>%s</p>\n", alignAttr(b.Align), renderRuns(b.Runs))
		case ListItem:
			level := clamp(b.Level)
			html, next := renderList(blocks, i, level, b.List)
			out.WriteString(html)
			i = next - 1
		case Table:
			out.WriteString(renderTable(b))
		}
	}
	return out.String()
}

func clamp(level int) int {
	if level < 1 {
		return 1
	}
	if level > 6 {
		return 6
	}
	return level
}

// renderList writes one list at one level and returns how far it got. Items on
// a deeper level become a list inside the item before them.
func renderList(blocks []Block, i, level int, kind ListKind) (string, int) {
	var out strings.Builder
	tag := "ul"
	if kind == Numbered {
		tag = "ol"
	}
	if kind == Numbered {
		// A numbered list starts at one; RTF can start elsewhere, but the number
		// offset is not read yet and a wrong start is worse than none.
		out.WriteString(`<ol start="1">` + "\n")
	} else {
		out.WriteString("<ul>\n")
	}
	for i < len(blocks) {
		b := blocks[i]
		if b.Kind != ListItem {
			break
		}
		if b.Level < level {
			break
		}
		if b.Level > level || b.List != kind {
			break
		}
		i++
		out.WriteString("<li>" + renderRuns(b.Runs))
		// A deeper list right after this item belongs to it.
		if i < len(blocks) && blocks[i].Kind == ListItem && clamp(blocks[i].Level) > level {
			inner, next := renderList(blocks, i, clamp(blocks[i].Level), blocks[i].List)
			out.WriteString(inner)
			i = next
		}
		out.WriteString("</li>\n")
	}
	out.WriteString("</" + tag + ">\n")
	return out.String(), i
}

func alignAttr(align string) string {
	if align == "" {
		return ""
	}
	return ` style="text-align:` + align + `"`
}

// renderTable writes a table. Column widths come from the \cellx edges when the
// document has them: a screenreader then hears the number of columns instead of
// reading the cells as loose lines.
func renderTable(b Block) string {
	var out strings.Builder
	out.WriteString("<table>\n")
	if w := columnWidths(b); w != "" {
		out.WriteString(w)
	}
	start := 0
	if b.Head && len(b.Rows) > 0 {
		out.WriteString("<thead>\n")
		out.WriteString(renderRow(b.Rows[0], "th"))
		out.WriteString("</thead>\n")
		start = 1
	}
	if start < len(b.Rows) {
		out.WriteString("<tbody>\n")
		for _, row := range b.Rows[start:] {
			out.WriteString(renderRow(row, "td"))
		}
		out.WriteString("</tbody>\n")
	}
	out.WriteString("</table>\n")
	return out.String()
}

func renderRow(cells [][]Run, tag string) string {
	var out strings.Builder
	out.WriteString("<tr>")
	for _, cell := range cells {
		fmt.Fprintf(&out, "<%s>%s</%s>", tag, renderRuns(cell), tag)
	}
	out.WriteString("</tr>\n")
	return out.String()
}

// columnWidths turns the cell edges into percentages. Each edge is the right
// border of a column; the first column starts at zero.
func columnWidths(b Block) string {
	if len(b.Widths) < 2 || len(b.Rows) == 0 {
		return ""
	}
	total := float64(b.Widths[len(b.Widths)-1])
	if total <= 0 {
		return ""
	}
	var out strings.Builder
	out.WriteString("<colgroup>")
	prev := 0
	for _, edge := range b.Widths {
		share := float64(edge-prev) / total * 100
		fmt.Fprintf(&out, `<col style="width:%.0f%%">`, share)
		prev = edge
	}
	out.WriteString("</colgroup>\n")
	return out.String()
}

// renderRunsNoSize is renderRuns without the size span.
func renderRunsNoSize(runs []Run) string {
	trimmed := make([]Run, len(runs))
	for i, r := range runs {
		r.Size = 0
		trimmed[i] = r
	}
	return renderRuns(trimmed)
}

// renderRuns writes the text with its formatting. A newline inside a run is a
// line break the document asked for with \line.
func renderRuns(runs []Run) string {
	var out strings.Builder
	for _, r := range runs {
		text := escape(strings.ReplaceAll(r.Text, "\n", "\x00"))
		text = strings.ReplaceAll(text, "\x00", "<br>")
		if r.Link != "" {
			text = `<a href="` + html.EscapeString(r.Link) + `">` + text + "</a>"
		}
		if r.Bold {
			text = "<strong>" + text + "</strong>"
		}
		if r.Italic {
			text = "<em>" + text + "</em>"
		}
		if r.Underline {
			text = "<u>" + text + "</u>"
		}
		if r.Size > 0 {
			text = fmt.Sprintf(`<span style="font-size:%spt">%s</span>`, formatPoints(r.Size), text)
		}
		out.WriteString(text)
	}
	return out.String()
}

// formatPoints turns half points into points without a needless ".0".
func formatPoints(half int) string {
	if half%2 == 0 {
		return fmt.Sprintf("%d", half/2)
	}
	return fmt.Sprintf("%d.5", half/2)
}

// escape writes the text so the engine reads it as text, not as markup.
func escape(s string) string { return html.EscapeString(s) }
