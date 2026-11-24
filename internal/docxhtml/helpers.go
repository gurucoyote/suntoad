package docxhtml

import "strings"

// Reading a .docx needs a few small helpers that notker keeps beside its
// editing commands. They are copied rather than rewritten: the same bytes must
// mean the same thing in both tools.
//
// Source: ~/notker edit.go, rows.go, stylecmd.go (2026-11-24). notker stays the
// tool that changes documents; this package only reads them.

func escape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func insertNodeAt(list []*node, n *node, at int) []*node {
	if at >= len(list) {
		return append(list, n)
	}
	out := make([]*node, 0, len(list)+1)
	out = append(out, list[:at]...)
	out = append(out, n)
	out = append(out, list[at:]...)
	return out
}

var pPrOrder = []string{
	"w:pStyle", "w:keepNext", "w:keepLines", "w:pageBreakBefore", "w:framePr",
	"w:widowControl", "w:numPr", "w:suppressLineNumbers", "w:pBdr", "w:shd",
	"w:tabs", "w:suppressAutoHyphens", "w:kinsoku", "w:wordWrap",
	"w:overflowPunct", "w:topLinePunct", "w:autoSpaceDE", "w:autoSpaceDN",
	"w:bidi", "w:adjustRightInd", "w:snapToGrid", "w:spacing", "w:ind",
	"w:contextualSpacing", "w:mirrorIndents", "w:suppressOverlap", "w:jc",
	"w:textDirection", "w:textAlignment", "w:textboxTightWrap", "w:outlineLvl",
	"w:divId", "w:cnfStyle", "w:rPr", "w:sectPr", "w:pPrChange",
}
